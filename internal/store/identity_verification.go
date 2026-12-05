package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
	"zoo-go/internal/security"
)

func (s *Store) SubmitIdentityVerification(userID string, req domain.SubmitIdentityVerificationRequest, now time.Time) (domain.IdentityVerification, error) {
	if _, err := s.userByID(userID); err != nil {
		return domain.IdentityVerification{}, err
	}
	req.RealName = strings.TrimSpace(req.RealName)
	if len([]rune(req.RealName)) < 2 || len([]rune(req.RealName)) > 40 {
		return domain.IdentityVerification{}, validation("请填写真实姓名")
	}
	idNumber, err := security.NormalizeIDNumber(req.IDNumber)
	if err != nil {
		return domain.IdentityVerification{}, validation("请填写有效的 18 位身份证件号码")
	}
	if !isAdultIDNumber(idNumber, now) {
		return domain.IdentityVerification{}, validation("需年满 18 周岁方可完成实名认证")
	}
	if !req.Consent || strings.TrimSpace(req.ConsentVersion) != agreement.IdentityConsentVersion {
		return domain.IdentityVerification{}, validation("请阅读并同意当前版本的实名核验授权说明")
	}
	var status string
	err = s.db.QueryRow(`
		SELECT status FROM identity_verifications WHERE user_id = ?
		ORDER BY submitted_at DESC, id DESC LIMIT 1
	`, userID).Scan(&status)
	if err == nil {
		switch status {
		case domain.IdentityPending:
			return domain.IdentityVerification{}, conflict("实名资料正在审核，请勿重复提交")
		case domain.IdentityVerified:
			return domain.IdentityVerification{}, conflict("该账号已完成实名认证")
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return domain.IdentityVerification{}, err
	}
	encryptedName, err := s.encryptPII(piiScopeIdentityName, req.RealName)
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	encryptedNumber, err := s.encryptPII(piiScopeIdentityID, idNumber)
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	nowText := timestamp(now)
	verificationID := newID("identity")
	_, err = s.db.Exec(`
		INSERT INTO identity_verifications(
			id, user_id, real_name_enc, id_number_enc, id_number_hash, id_number_mask,
			consent_version, consent_hash, status, provider, client_ip, user_agent,
			submitted_at, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'PENDING', 'MANUAL_REVIEW', ?, ?, ?, ?, ?)
	`, verificationID, userID, encryptedName, encryptedNumber, s.lookupPII(piiScopeIdentityID, idNumber),
		security.MaskIDNumber(idNumber), agreement.IdentityConsentVersion, agreement.IdentityConsentHash(),
		truncateText(req.ClientIP, 64), truncateText(req.UserAgent, 300), nowText, nowText, nowText)
	if err != nil {
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "id_number_hash") {
			return domain.IdentityVerification{}, conflict("该身份证件号码已被其他账号使用")
		}
		if strings.Contains(message, "pending") || strings.Contains(message, "unique") {
			return domain.IdentityVerification{}, conflict("实名资料正在审核，请勿重复提交")
		}
		return domain.IdentityVerification{}, err
	}
	return s.identityVerificationByID(verificationID, false)
}

func (s *Store) IdentityVerificationForUser(userID string) (domain.IdentityVerification, error) {
	var verificationID string
	err := s.db.QueryRow(`
		SELECT id FROM identity_verifications WHERE user_id = ?
		ORDER BY submitted_at DESC, id DESC LIMIT 1
	`, userID).Scan(&verificationID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.IdentityVerification{UserID: userID, Status: domain.IdentityUnverified}, nil
	}
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	return s.identityVerificationByID(verificationID, false)
}

func (s *Store) IdentityVerificationApplications(status string) ([]domain.IdentityVerification, error) {
	status = strings.ToUpper(strings.TrimSpace(status))
	if status == "" {
		status = domain.IdentityPending
	}
	if status != "ALL" && status != domain.IdentityPending && status != domain.IdentityVerified && status != domain.IdentityRejected {
		return nil, validation("实名认证状态无效")
	}
	query := `
		SELECT v.id FROM identity_verifications v
		JOIN users u ON u.id = v.user_id
	`
	args := []any{}
	if status != "ALL" {
		query += ` WHERE v.status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY v.submitted_at ASC, v.id ASC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	verifications := make([]domain.IdentityVerification, 0, len(ids))
	for _, id := range ids {
		verification, err := s.identityVerificationByID(id, true)
		if err != nil {
			return nil, err
		}
		verifications = append(verifications, verification)
	}
	return verifications, nil
}

func (s *Store) ApproveIdentityVerification(verificationID, reviewer string, now time.Time) error {
	reviewer = strings.TrimSpace(reviewer)
	if reviewer == "" {
		reviewer = "admin"
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var userID, status string
	err = tx.QueryRow(`
		SELECT user_id, status FROM identity_verifications WHERE id = ?
	`, verificationID).Scan(&userID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("实名认证申请不存在")
	}
	if err != nil {
		return err
	}
	if status != domain.IdentityPending {
		return conflict("该实名认证申请已处理")
	}
	nowText := timestamp(now)
	result, err := tx.Exec(`
		UPDATE identity_verifications SET status = 'VERIFIED', review_note = '', reviewed_by = ?,
		       reviewed_at = ?, verified_at = ?, updated_at = ?
		WHERE id = ? AND status = 'PENDING'
	`, reviewer, nowText, nowText, nowText, verificationID)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return conflict("该实名认证申请已处理")
	}
	if _, err := tx.Exec(`
		UPDATE users SET owner_verified = 1, updated_at = ? WHERE id = ?
	`, nowText, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RejectIdentityVerification(verificationID, reviewer, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	reviewer = strings.TrimSpace(reviewer)
	if reviewer == "" {
		reviewer = "admin"
	}
	if reason == "" || len([]rune(reason)) > 300 {
		return validation("请填写 300 字以内的驳回原因")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	err = tx.QueryRow(`SELECT status FROM identity_verifications WHERE id = ?`, verificationID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("实名认证申请不存在")
	}
	if err != nil {
		return err
	}
	if status != domain.IdentityPending {
		return conflict("该实名认证申请已处理")
	}
	nowText := timestamp(now)
	result, err := tx.Exec(`
		UPDATE identity_verifications SET status = 'REJECTED', review_note = ?, reviewed_by = ?,
		       reviewed_at = ?, updated_at = ?
		WHERE id = ? AND status = 'PENDING'
	`, reason, reviewer, nowText, nowText, verificationID)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return conflict("该实名认证申请已处理")
	}
	return tx.Commit()
}

func (s *Store) identityVerificationByID(verificationID string, revealFull bool) (domain.IdentityVerification, error) {
	var verification domain.IdentityVerification
	var realName, idNumber, submittedAt, reviewedAt, verifiedAt string
	err := s.db.QueryRow(`
		SELECT v.id, v.user_id, u.name, v.real_name_enc, v.id_number_enc, v.id_number_mask,
		       v.provider, v.biz_token, v.face_verify_url, v.status, v.review_note,
		       v.submitted_at, v.reviewed_at, v.verified_at
		FROM identity_verifications v JOIN users u ON u.id = v.user_id
		WHERE v.id = ?
	`, verificationID).Scan(
		&verification.ID, &verification.UserID, &verification.UserName, &realName, &idNumber,
		&verification.IDNumberMasked, &verification.Provider, &verification.BizToken, &verification.FaceVerifyURL,
		&verification.Status, &verification.ReviewNote, &submittedAt, &reviewedAt, &verifiedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.IdentityVerification{}, notFound("实名认证申请不存在")
	}
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	if verification.RealName, err = s.decryptPII(piiScopeIdentityName, realName); err != nil {
		return domain.IdentityVerification{}, err
	}
	decryptedNumber, err := s.decryptPII(piiScopeIdentityID, idNumber)
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	if revealFull {
		verification.IDNumber = decryptedNumber
	}
	verification.SubmittedAt = parseTimestamp(submittedAt)
	verification.ReviewedAt = nullableTimestamp(sql.NullString{String: reviewedAt, Valid: reviewedAt != ""})
	verification.VerifiedAt = nullableTimestamp(sql.NullString{String: verifiedAt, Valid: verifiedAt != ""})
	return verification, nil
}

func isAdultIDNumber(idNumber string, now time.Time) bool {
	if len(idNumber) != 18 {
		return false
	}
	birth, err := time.ParseInLocation("20060102", idNumber[6:14], now.Location())
	if err != nil {
		return false
	}
	adultDate := birth.AddDate(18, 0, 0)
	return !now.Before(adultDate)
}

// ValidateIdentityRequest validates real name, 18-digit adult ID card number, consent, and uniqueness
// before initiating a third-party FaceID session so invalid requests never waste billable API calls.
func (s *Store) ValidateIdentityRequest(userID string, req domain.SubmitIdentityVerificationRequest, now time.Time) (string, string, error) {
	if _, err := s.userByID(userID); err != nil {
		return "", "", err
	}
	realName := strings.TrimSpace(req.RealName)
	if len([]rune(realName)) < 2 || len([]rune(realName)) > 40 {
		return "", "", validation("请填写真实姓名")
	}
	idNumber, err := security.NormalizeIDNumber(req.IDNumber)
	if err != nil {
		return "", "", validation("请填写有效的 18 位身份证件号码")
	}
	if !isAdultIDNumber(idNumber, now) {
		return "", "", validation("需年满 18 周岁方可完成实名认证")
	}
	if !req.Consent || strings.TrimSpace(req.ConsentVersion) != agreement.IdentityConsentVersion {
		return "", "", validation("请阅读并同意当前版本的实名核验授权说明")
	}
	var status, provider string
	err = s.db.QueryRow(`
		SELECT status, provider FROM identity_verifications WHERE user_id = ?
		ORDER BY submitted_at DESC, id DESC LIMIT 1
	`, userID).Scan(&status, &provider)
	if err == nil {
		if status == domain.IdentityVerified {
			return "", "", conflict("该账号已完成实名认证")
		}
		if status == domain.IdentityPending && provider == "MANUAL_REVIEW" {
			return "", "", conflict("实名资料正在人工审核，请勿重复提交")
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	var existingOwner string
	err = s.db.QueryRow(`
		SELECT user_id FROM identity_verifications
		WHERE id_number_hash = ? AND status IN ('PENDING', 'VERIFIED') AND user_id <> ?
		LIMIT 1
	`, s.lookupPII(piiScopeIdentityID, idNumber), userID).Scan(&existingOwner)
	if err == nil && existingOwner != "" {
		return "", "", conflict("该身份证件号码已被其他账号使用")
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	return realName, idNumber, nil
}

// StartFaceIDVerification persists a pending third-party FaceID verification session (e.g. TENCENT_FACEID).
// If the user already has an unfinished FaceID session, it replaces that pending token cleanly.
func (s *Store) StartFaceIDVerification(userID string, req domain.SubmitIdentityVerificationRequest, provider, bizToken, verifyURL string, now time.Time) (domain.IdentityVerification, error) {
	realName, idNumber, err := s.ValidateIdentityRequest(userID, req, now)
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	if strings.TrimSpace(provider) == "" {
		provider = "TENCENT_FACEID"
	}
	bizToken = strings.TrimSpace(bizToken)
	if bizToken == "" {
		return domain.IdentityVerification{}, validation("缺少人脸核身会话标识")
	}
	encryptedName, err := s.encryptPII(piiScopeIdentityName, realName)
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	encryptedNumber, err := s.encryptPII(piiScopeIdentityID, idNumber)
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	nowText := timestamp(now)
	tx, err := s.db.Begin()
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// Mark any previous unfinished FaceID session for this user as REJECTED so unique pending index stays clean.
	if _, err := tx.Exec(`
		UPDATE identity_verifications
		SET status = 'REJECTED', review_note = '已重新发起人脸核身', reviewed_by = ?, reviewed_at = ?, updated_at = ?
		WHERE user_id = ? AND status = 'PENDING' AND provider = ?
	`, provider, nowText, nowText, userID, provider); err != nil {
		return domain.IdentityVerification{}, err
	}

	verificationID := newID("identity")
	if _, err := tx.Exec(`
		INSERT INTO identity_verifications(
			id, user_id, real_name_enc, id_number_enc, id_number_hash, id_number_mask,
			consent_version, consent_hash, status, provider, biz_token, face_verify_url,
			client_ip, user_agent, submitted_at, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'PENDING', ?, ?, ?, ?, ?, ?, ?, ?)
	`, verificationID, userID, encryptedName, encryptedNumber, s.lookupPII(piiScopeIdentityID, idNumber),
		security.MaskIDNumber(idNumber), agreement.IdentityConsentVersion, agreement.IdentityConsentHash(),
		provider, bizToken, strings.TrimSpace(verifyURL),
		truncateText(req.ClientIP, 64), truncateText(req.UserAgent, 300), nowText, nowText, nowText); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "id_number_hash") {
			return domain.IdentityVerification{}, conflict("该身份证件号码已被其他账号使用")
		}
		return domain.IdentityVerification{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.IdentityVerification{}, err
	}
	return s.identityVerificationByID(verificationID, false)
}

// CompleteFaceIDVerification finalizes a pending FaceID verification atomically based on provider verdict.
func (s *Store) CompleteFaceIDVerification(userID, bizToken string, passed bool, reason, rawResult string, now time.Time) (domain.IdentityVerification, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var verificationID, status, provider string
	err = tx.QueryRow(`
		SELECT id, status, provider FROM identity_verifications
		WHERE user_id = ? AND biz_token = ?
		ORDER BY submitted_at DESC LIMIT 1
	`, userID, strings.TrimSpace(bizToken)).Scan(&verificationID, &status, &provider)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.IdentityVerification{}, notFound("人脸核身记录不存在")
	}
	if err != nil {
		return domain.IdentityVerification{}, err
	}
	if status == domain.IdentityVerified {
		_ = tx.Rollback()
		return s.identityVerificationByID(verificationID, false)
	}
	if status != domain.IdentityPending {
		return domain.IdentityVerification{}, conflict("该实名核验会话已结束")
	}

	nowText := timestamp(now)
	if passed {
		if _, err := tx.Exec(`
			UPDATE identity_verifications
			SET status = 'VERIFIED', review_note = '', reviewed_by = ?, reviewed_at = ?,
			    verified_at = ?, provider_result_json = ?, updated_at = ?
			WHERE id = ? AND status = 'PENDING'
		`, provider, nowText, nowText, truncateText(rawResult, 4000), nowText, verificationID); err != nil {
			return domain.IdentityVerification{}, err
		}
		if _, err := tx.Exec(`UPDATE users SET owner_verified = 1, updated_at = ? WHERE id = ?`, nowText, userID); err != nil {
			return domain.IdentityVerification{}, err
		}
	} else {
		note := truncateRunes(strings.TrimSpace(reason), 300)
		if note == "" {
			note = "人脸核身未通过，请重试"
		}
		if _, err := tx.Exec(`
			UPDATE identity_verifications
			SET status = 'REJECTED', review_note = ?, reviewed_by = ?, reviewed_at = ?,
			    provider_result_json = ?, updated_at = ?
			WHERE id = ? AND status = 'PENDING'
		`, note, provider, nowText, truncateText(rawResult, 4000), nowText, verificationID); err != nil {
			return domain.IdentityVerification{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.IdentityVerification{}, err
	}
	return s.identityVerificationByID(verificationID, false)
}

package httpapi

import (
	"net/http"
	"strings"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
	"zoo-go/internal/faceid"
	"zoo-go/internal/store"
)

func (s *Server) identityVerification(w http.ResponseWriter, r *http.Request) {
	verification, err := s.store.IdentityVerificationForUser(currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	mpAppID := ""
	provider := "MANUAL_REVIEW"
	if s.faceID != nil {
		mpAppID = s.faceID.MiniProgramAppID()
		provider = s.faceID.Name()
	}
	s.writeData(w, map[string]any{
		"verification":       verification,
		"consentVersion":     agreement.IdentityConsentVersion,
		"consentContent":     agreement.IdentityConsentContent,
		"consentContentHash": agreement.IdentityConsentHash(),
		"faceIdEnabled":      s.faceID != nil,
		"faceIdProvider":     provider,
		"faceIdMpAppId":      mpAppID,
	})
}

func (s *Server) submitIdentityVerification(w http.ResponseWriter, r *http.Request) {
	var req domain.SubmitIdentityVerificationRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.ClientIP, req.UserAgent = requestMetadata(r)
	verification, err := s.store.SubmitIdentityVerification(currentUser(r).ID, req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeDataStatus(w, http.StatusCreated, verification)
}

func (s *Server) startFaceIDVerification(w http.ResponseWriter, r *http.Request) {
	if s.faceID == nil {
		writeError(w, &store.AppError{Status: http.StatusServiceUnavailable, Code: "FACEID_NOT_CONFIGURED", Message: "人脸核身服务暂未配置，请先使用人工实名审核通道"})
		return
	}
	var req domain.SubmitIdentityVerificationRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.ClientIP, req.UserAgent = requestMetadata(r)
	userID := currentUser(r).ID
	now := s.now()
	realName, idNumber, err := s.store.ValidateIdentityRequest(userID, req, now)
	if err != nil {
		writeError(w, err)
		return
	}
	started, err := s.faceID.StartDetectAuth(r.Context(), faceid.StartAuthRequest{
		UserID:   userID,
		RealName: realName,
		IDNumber: idNumber,
	})
	if err != nil {
		s.logger.Error("tencent faceid StartDetectAuth failed", "user_id", userID, "error", err)
		writeError(w, &store.AppError{Status: http.StatusBadGateway, Code: "FACEID_START_FAILED", Message: "拉起腾讯云慧眼人脸核身失败，请稍后重试"})
		return
	}
	verification, err := s.store.StartFaceIDVerification(userID, req, s.faceID.Name(), started.BizToken, started.VerifyURL, now)
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeDataStatus(w, http.StatusCreated, map[string]any{
		"verification": verification,
		"bizToken":     started.BizToken,
		"verifyUrl":    started.VerifyURL,
		"mpAppId":      s.faceID.MiniProgramAppID(),
		"provider":     s.faceID.Name(),
	})
}

func (s *Server) completeFaceIDVerification(w http.ResponseWriter, r *http.Request) {
	if s.faceID == nil {
		writeError(w, &store.AppError{Status: http.StatusServiceUnavailable, Code: "FACEID_NOT_CONFIGURED", Message: "人脸核身服务暂未配置"})
		return
	}
	var req domain.CompleteFaceIDRequest
	if err := decodeOptional(r, &req); err != nil {
		writeError(w, err)
		return
	}
	userID := currentUser(r).ID
	bizToken := strings.TrimSpace(req.BizToken)
	if bizToken == "" {
		latest, err := s.store.IdentityVerificationForUser(userID)
		if err != nil {
			writeError(w, err)
			return
		}
		bizToken = strings.TrimSpace(latest.BizToken)
	}
	if bizToken == "" {
		writeError(w, &store.AppError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "缺少人脸核身会话标识"})
		return
	}
	result, err := s.faceID.GetDetectResult(r.Context(), bizToken)
	if err != nil {
		s.logger.Error("tencent faceid GetDetectResult failed", "user_id", userID, "error", err)
		writeError(w, &store.AppError{Status: http.StatusBadGateway, Code: "FACEID_QUERY_FAILED", Message: "查询人脸核身结果失败，请稍后重试"})
		return
	}
	if result.Pending {
		latest, err := s.store.IdentityVerificationForUser(userID)
		if err != nil {
			writeError(w, err)
			return
		}
		s.writeData(w, map[string]any{
			"verification": latest,
			"pending":      true,
			"passed":       false,
			"reason":       result.Reason,
		})
		return
	}
	verification, err := s.store.CompleteFaceIDVerification(userID, bizToken, result.Passed, result.Reason, result.RawJSON, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, map[string]any{
		"verification": verification,
		"pending":      false,
		"passed":       result.Passed,
		"reason":       result.Reason,
		"similarity":   result.Similarity,
	})
}

func (s *Server) adminIdentityVerifications(w http.ResponseWriter, r *http.Request) {
	status := query(r, "status", domain.IdentityPending)
	verifications, err := s.store.IdentityVerificationApplications(status)
	if err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("IDENTITY_PII_VIEWED", "identity_verification", status, "后台查询实名核验列表")
	w.Header().Set("Cache-Control", "no-store")
	s.writeData(w, verifications)
}

func (s *Server) adminApproveIdentityVerification(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ApproveIdentityVerification(r.PathValue("id"), "admin", s.now()); err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("IDENTITY_VERIFICATION_APPROVED", "identity_verification", r.PathValue("id"), "人工核验通过")
	s.writeData(w, map[string]bool{"ok": true})
}

func (s *Server) adminRejectIdentityVerification(w http.ResponseWriter, r *http.Request) {
	var req domain.RejectIdentityVerificationRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.RejectIdentityVerification(r.PathValue("id"), "admin", req.Reason, s.now()); err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("IDENTITY_VERIFICATION_REJECTED", "identity_verification", r.PathValue("id"), req.Reason)
	s.writeData(w, map[string]bool{"ok": true})
}

func requestMetadata(r *http.Request) (string, string) {
	ip := strings.TrimSpace(r.Header.Get("X-Real-IP"))
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		ip = strings.TrimSpace(strings.Split(forwarded, ",")[0])
	}
	if ip == "" {
		ip = r.RemoteAddr
	}
	return ip, r.UserAgent()
}

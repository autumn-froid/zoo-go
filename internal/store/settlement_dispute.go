package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"zoo-go/internal/domain"
)

func settlementOutOrderNo(orderID string) string {
	return "zooS_" + orderID
}

// createFrozenSettlementTx creates the immutable escrow settlement ledger entry
// atomically when payment succeeds (funds frozen at WeChat Pay Partner channel).
func (s *Store) createFrozenSettlementTx(tx *sql.Tx, orderID string, now time.Time) error {
	var taskID, sitterID, feeRuleSnapshot string
	var baseAmount, ownerFee, sitterFee, ownerPay, platformRevenue, sitterPayout int64
	err := tx.QueryRow(`
		SELECT task_id, student_id, base_amount_fen, owner_fee_fen, sitter_fee_fen,
		       amount_fen, fee_fen, student_fen, fee_rule_snapshot
		FROM orders WHERE id = ?
	`, orderID).Scan(
		&taskID, &sitterID, &baseAmount, &ownerFee, &sitterFee,
		&ownerPay, &platformRevenue, &sitterPayout, &feeRuleSnapshot,
	)
	if err != nil {
		return err
	}
	if baseAmount == 0 && ownerPay > 0 {
		baseAmount = ownerPay
		sitterFee = platformRevenue
	}
	earlyBirdApplied := 0
	if strings.TrimSpace(feeRuleSnapshot) != "" {
		var pricing domain.PricingBreakdown
		if json.Unmarshal([]byte(feeRuleSnapshot), &pricing) == nil && pricing.EarlyBirdApplied {
			earlyBirdApplied = 1
		}
	}
	nowText := timestamp(now)
	_, err = tx.Exec(`
		INSERT OR IGNORE INTO settlement_records(
			id, order_id, task_id, sitter_id,
			owner_pay_fen, base_amount_fen, owner_fee_fen, sitter_fee_fen,
			sitter_payout_fen, platform_revenue_fen,
			status, channel, out_order_no, early_bird_applied, version, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'NOT_READY', 'WECHAT_PARTNER_PENDING', ?, ?, 1, ?, ?)
	`, newID("settle"), orderID, taskID, sitterID,
		ownerPay, baseAmount, ownerFee, sitterFee, sitterPayout, platformRevenue,
		settlementOutOrderNo(orderID), earlyBirdApplied, nowText, nowText)
	return err
}

// markSettlementEligibleTx unlocks a frozen settlement record after order completion,
// ONLY if there is no open dispute, and consumes early-bird quota atomically.
func (s *Store) markSettlementEligibleTx(tx *sql.Tx, orderID, sitterID string, now time.Time) error {
	var openDispute int
	if err := tx.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM disputes WHERE order_id = ? AND status IN ('OPEN', 'UNDER_REVIEW'))
	`, orderID).Scan(&openDispute); err != nil {
		return err
	}
	if openDispute == 1 {
		_, err := tx.Exec(`
			UPDATE settlement_records
			SET status = 'ON_HOLD', hold_reason = '存在未决争议，冻结结算', version = version + 1, updated_at = ?
			WHERE order_id = ? AND status IN ('NOT_READY', 'ELIGIBLE')
		`, timestamp(now), orderID)
		return err
	}
	var earlyBirdApplied int
	err := tx.QueryRow(`SELECT early_bird_applied FROM settlement_records WHERE order_id = ?`, orderID).Scan(&earlyBirdApplied)
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.createFrozenSettlementTx(tx, orderID, now); err != nil {
			return err
		}
		_ = tx.QueryRow(`SELECT early_bird_applied FROM settlement_records WHERE order_id = ?`, orderID).Scan(&earlyBirdApplied)
	} else if err != nil {
		return err
	}
	nowText := timestamp(now)
	res, err := tx.Exec(`
		UPDATE settlement_records
		SET status = 'ELIGIBLE', eligible_at = COALESCE(eligible_at, ?), hold_reason = '',
		    version = version + 1, updated_at = ?
		WHERE order_id = ? AND status = 'NOT_READY'
	`, nowText, nowText, orderID)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 1 && earlyBirdApplied == 1 {
		if _, err := tx.Exec(`
			UPDATE users SET early_bird_used = early_bird_used + 1, updated_at = ?
			WHERE id = ? AND early_bird = 1 AND early_bird_used < early_bird_quota
		`, nowText, sitterID); err != nil {
			return err
		}
	}
	return nil
}

// ClaimSettlement atomically transitions an ELIGIBLE or FAILED settlement into PROCESSING
// using optimistic concurrency (CAS on status & version) for HA multi-worker safety.
func (s *Store) ClaimSettlement(settlementID, channel string, now time.Time) (domain.SettlementRecord, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	record, err := scanSettlement(tx.QueryRow(`SELECT `+settlementColumns+` FROM settlement_records WHERE id = ?`, settlementID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SettlementRecord{}, notFound("结算单不存在")
	}
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	if record.Status == domain.SettlementSettled {
		return record, nil
	}
	if record.Status != domain.SettlementEligible && record.Status != domain.SettlementFailed {
		return domain.SettlementRecord{}, conflict("当前结算状态不可发起打款：" + record.Status)
	}
	var openDispute int
	if err := tx.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM disputes WHERE order_id = ? AND status IN ('OPEN', 'UNDER_REVIEW'))
	`, record.OrderID).Scan(&openDispute); err != nil {
		return domain.SettlementRecord{}, err
	}
	if openDispute == 1 {
		return domain.SettlementRecord{}, conflict("订单存在未处理争议，已冻结结算")
	}
	if strings.TrimSpace(channel) == "" {
		channel = record.Channel
	}
	nowText := timestamp(now)
	res, err := tx.Exec(`
		UPDATE settlement_records
		SET status = 'PROCESSING', channel = ?, last_error = '', version = version + 1, updated_at = ?
		WHERE id = ? AND status IN ('ELIGIBLE', 'FAILED') AND version = ?
	`, channel, nowText, settlementID, record.Version)
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return domain.SettlementRecord{}, conflict("结算单状态已被其他操作更新，请刷新重试")
	}
	updated, err := scanSettlement(tx.QueryRow(`SELECT `+settlementColumns+` FROM settlement_records WHERE id = ?`, settlementID))
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.SettlementRecord{}, err
	}
	return updated, nil
}

// CompleteSettlement marks a PROCESSING settlement as SETTLED (irreversible terminal state)
// and advances both orders and tasks to SETTLED in a single atomic transaction.
func (s *Store) CompleteSettlement(settlementID, channel, channelOrderID string, now time.Time) (domain.SettlementRecord, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	record, err := scanSettlement(tx.QueryRow(`SELECT `+settlementColumns+` FROM settlement_records WHERE id = ?`, settlementID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SettlementRecord{}, notFound("结算单不存在")
	}
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	if record.Status == domain.SettlementSettled {
		return record, tx.Commit()
	}
	if record.Status != domain.SettlementProcessing && record.Status != domain.SettlementEligible {
		return domain.SettlementRecord{}, conflict("结算单状态无法标记为已结算：" + record.Status)
	}
	var openDispute int
	if err := tx.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM disputes WHERE order_id = ? AND status IN ('OPEN', 'UNDER_REVIEW'))
	`, record.OrderID).Scan(&openDispute); err != nil {
		return domain.SettlementRecord{}, err
	}
	if openDispute == 1 {
		return domain.SettlementRecord{}, conflict("订单存在未决争议，禁止完成结算")
	}
	nowText := timestamp(now)
	if strings.TrimSpace(channel) == "" {
		channel = record.Channel
	}
	res, err := tx.Exec(`
		UPDATE settlement_records
		SET status = 'SETTLED', channel = ?, channel_order_id = ?, last_error = '',
		    settled_at = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND status IN ('PROCESSING', 'ELIGIBLE') AND version = ?
	`, channel, strings.TrimSpace(channelOrderID), nowText, nowText, settlementID, record.Version)
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return domain.SettlementRecord{}, conflict("结算单状态并发冲突，请重试")
	}
	if _, err := tx.Exec(`UPDATE orders SET status = 'SETTLED', version = version + 1 WHERE id = ? AND status = 'COMPLETED'`, record.OrderID); err != nil {
		return domain.SettlementRecord{}, err
	}
	if _, err := tx.Exec(`UPDATE tasks SET status = 'SETTLED', version = version + 1 WHERE id = ? AND status = 'COMPLETED'`, record.TaskID); err != nil {
		return domain.SettlementRecord{}, err
	}
	updated, err := scanSettlement(tx.QueryRow(`SELECT `+settlementColumns+` FROM settlement_records WHERE id = ?`, settlementID))
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.SettlementRecord{}, err
	}
	return updated, nil
}

func (s *Store) FailSettlement(settlementID, reason string, now time.Time) error {
	_, err := s.db.Exec(`
		UPDATE settlement_records
		SET status = 'FAILED', last_error = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND status = 'PROCESSING'
	`, truncateRunes(strings.TrimSpace(reason), 500), timestamp(now), settlementID)
	return err
}

func (s *Store) ListSettlements(status string, limit int) ([]domain.SettlementRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status == "ALL" {
		status = ""
	}
	query := `SELECT ` + settlementColumns + ` FROM settlement_records`
	args := []any{}
	if status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.SettlementRecord{}
	for rows.Next() {
		rec, err := scanSettlement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) SettlementByOrder(orderID string) (*domain.SettlementRecord, error) {
	rec, err := scanSettlement(s.db.QueryRow(`SELECT `+settlementColumns+` FROM settlement_records WHERE order_id = ?`, orderID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

const settlementColumns = `
	id, order_id, task_id, sitter_id,
	owner_pay_fen, base_amount_fen, owner_fee_fen, sitter_fee_fen,
	sitter_payout_fen, platform_revenue_fen,
	status, channel, out_order_no, channel_order_id, hold_reason, last_error,
	version, eligible_at, settled_at, created_at, updated_at
`

func scanSettlement(scanner taskScanner) (domain.SettlementRecord, error) {
	var rec domain.SettlementRecord
	var eligibleAt, settledAt sql.NullString
	var createdAt, updatedAt string
	err := scanner.Scan(
		&rec.ID, &rec.OrderID, &rec.TaskID, &rec.SitterID,
		&rec.OwnerPayFen, &rec.BaseAmountFen, &rec.OwnerFeeFen, &rec.SitterFeeFen,
		&rec.SitterPayoutFen, &rec.PlatformRevenueFen,
		&rec.Status, &rec.Channel, &rec.OutOrderNo, &rec.ChannelOrderID, &rec.HoldReason, &rec.LastError,
		&rec.Version, &eligibleAt, &settledAt, &createdAt, &updatedAt,
	)
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	rec.EligibleAt = nullableTimestamp(eligibleAt)
	rec.SettledAt = nullableTimestamp(settledAt)
	rec.CreatedAt = parseTimestamp(createdAt)
	rec.UpdatedAt = parseTimestamp(updatedAt)
	return rec, nil
}

// OpenDispute freezes settlement atomically and transitions order & task to DISPUTED.
func (s *Store) OpenDispute(orderID, actorID string, req domain.OpenDisputeRequest, now time.Time) (domain.Dispute, error) {
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "SERVICE_ISSUE"
	}
	description := strings.TrimSpace(req.Description)
	if description == "" || len([]rune(description)) > 500 {
		return domain.Dispute{}, validation("请填写 1–500 字的异常/争议说明")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return domain.Dispute{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var taskID, ownerID, sitterID, orderStatus string
	err = tx.QueryRow(`SELECT task_id, owner_id, student_id, status FROM orders WHERE id = ?`, orderID).Scan(
		&taskID, &ownerID, &sitterID, &orderStatus,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Dispute{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.Dispute{}, err
	}
	openedRole := ""
	switch actorID {
	case ownerID:
		openedRole = "OWNER"
	case sitterID:
		openedRole = "SITTER"
	default:
		return domain.Dispute{}, forbidden("无权对该订单发起争议")
	}
	switch orderStatus {
	case domain.OrderPaid, domain.OrderInService, domain.OrderPendingConfirm, domain.OrderCompleted:
	case domain.OrderSettled:
		return domain.Dispute{}, conflict("订单已完成资金结算，请联系人工客服处理")
	case domain.OrderDisputed:
		return domain.Dispute{}, conflict("该订单已有处理中的争议工单")
	default:
		return domain.Dispute{}, conflict("当前订单状态不能发起争议")
	}

	var settleStatus string
	err = tx.QueryRow(`SELECT status FROM settlement_records WHERE order_id = ?`, orderID).Scan(&settleStatus)
	if err == nil && (settleStatus == domain.SettlementSettled || settleStatus == domain.SettlementProcessing) {
		return domain.Dispute{}, conflict("订单结算已进入出款阶段，请联系人工客服介入")
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.Dispute{}, err
	}

	photos := nonEmptyStrings(req.EvidencePhotos)
	validPhotos := make([]string, 0, len(photos))
	for _, photo := range photos {
		canonical, err := s.ensureUploadOwnerWith(tx, photo, actorID)
		if err != nil {
			return domain.Dispute{}, err
		}
		validPhotos = append(validPhotos, canonical)
	}

	nowText := timestamp(now)
	disputeID := newID("disp")
	if _, err := tx.Exec(`
		INSERT INTO disputes(id, order_id, task_id, opened_by, opened_role, category, description, evidence_photos_json, status, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'OPEN', ?)
	`, disputeID, orderID, taskID, actorID, openedRole, category, description, marshalJSON(validPhotos), nowText); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return domain.Dispute{}, conflict("该订单已有处理中的争议工单")
		}
		return domain.Dispute{}, err
	}
	if _, err := tx.Exec(`UPDATE orders SET status = 'DISPUTED', version = version + 1 WHERE id = ?`, orderID); err != nil {
		return domain.Dispute{}, err
	}
	if _, err := tx.Exec(`UPDATE tasks SET status = 'DISPUTED', version = version + 1 WHERE id = ?`, taskID); err != nil {
		return domain.Dispute{}, err
	}
	if _, err := tx.Exec(`
		UPDATE settlement_records
		SET status = 'ON_HOLD', hold_reason = ?, version = version + 1, updated_at = ?
		WHERE order_id = ? AND status IN ('NOT_READY', 'ELIGIBLE', 'FAILED')
	`, "争议冻结："+category, nowText, orderID); err != nil {
		return domain.Dispute{}, err
	}
	dispute, err := scanDispute(tx.QueryRow(`SELECT `+disputeColumns+` FROM disputes WHERE id = ?`, disputeID))
	if err != nil {
		return domain.Dispute{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Dispute{}, err
	}
	return dispute, nil
}

// ResolveDispute resolves an open dispute atomically:
// - RELEASE: unfreezes settlement to ELIGIBLE and restores order to COMPLETED.
// - REFUND: cancels settlement and creates a REQUESTED refund record for WeChat refund execution.
func (s *Store) ResolveDispute(disputeID, reviewer string, req domain.ResolveDisputeRequest, now time.Time) (domain.Dispute, error) {
	action := strings.ToUpper(strings.TrimSpace(req.Action))
	if action != "RELEASE" && action != "REFUND" {
		return domain.Dispute{}, validation("仲裁动作必须为 RELEASE 或 REFUND")
	}
	resolution := strings.TrimSpace(req.Resolution)
	if resolution == "" || len([]rune(resolution)) > 300 {
		return domain.Dispute{}, validation("请填写 1–300 字的处理结论")
	}
	if strings.TrimSpace(reviewer) == "" {
		reviewer = "admin"
	}

	tx, err := s.db.Begin()
	if err != nil {
		return domain.Dispute{}, err
	}
	defer func() { _ = tx.Rollback() }()

	dispute, err := scanDispute(tx.QueryRow(`SELECT `+disputeColumns+` FROM disputes WHERE id = ?`, disputeID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Dispute{}, notFound("争议工单不存在")
	}
	if err != nil {
		return domain.Dispute{}, err
	}
	if dispute.Status != domain.DisputeOpen && dispute.Status != domain.DisputeUnderReview {
		return domain.Dispute{}, conflict("该争议工单已处理")
	}

	nowText := timestamp(now)
	finalStatus := domain.DisputeResolvedRelease
	if action == "REFUND" {
		finalStatus = domain.DisputeResolvedRefund
	}
	res, err := tx.Exec(`
		UPDATE disputes SET status = ?, resolution = ?, resolved_by = ?, resolved_at = ?
		WHERE id = ? AND status IN ('OPEN', 'UNDER_REVIEW')
	`, finalStatus, resolution, reviewer, nowText, disputeID)
	if err != nil {
		return domain.Dispute{}, err
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return domain.Dispute{}, conflict("争议工单状态已变化")
	}

	if action == "RELEASE" {
		var sitterID string
		if err := tx.QueryRow(`SELECT student_id FROM orders WHERE id = ?`, dispute.OrderID).Scan(&sitterID); err != nil {
			return domain.Dispute{}, err
		}
		if _, err := tx.Exec(`
			UPDATE orders SET status = 'COMPLETED', confirmed_at = COALESCE(confirmed_at, ?), version = version + 1
			WHERE id = ?
		`, nowText, dispute.OrderID); err != nil {
			return domain.Dispute{}, err
		}
		if _, err := tx.Exec(`UPDATE tasks SET status = 'COMPLETED', version = version + 1 WHERE id = ?`, dispute.TaskID); err != nil {
			return domain.Dispute{}, err
		}
		if err := releaseStudentSlotsTx(tx, dispute.OrderID); err != nil {
			return domain.Dispute{}, err
		}
		if _, err := tx.Exec(`
			UPDATE settlement_records
			SET status = 'ELIGIBLE', eligible_at = COALESCE(eligible_at, ?), hold_reason = '', version = version + 1, updated_at = ?
			WHERE order_id = ? AND status IN ('ON_HOLD', 'NOT_READY')
		`, nowText, nowText, dispute.OrderID); err != nil {
			return domain.Dispute{}, err
		}
	} else {
		// REFUND path: close settlement permanently and queue refund.
		if _, err := tx.Exec(`
			UPDATE settlement_records
			SET status = 'CANCELLED', hold_reason = ?, version = version + 1, updated_at = ?
			WHERE order_id = ? AND status IN ('ON_HOLD', 'NOT_READY', 'ELIGIBLE', 'FAILED')
		`, "争议裁决退款："+resolution, nowText, dispute.OrderID); err != nil {
			return domain.Dispute{}, err
		}
		var ownerID, paymentID string
		var amountFen int64
		err := tx.QueryRow(`
			SELECT o.owner_id, COALESCE(p.id, ''), o.amount_fen
			FROM orders o LEFT JOIN payments p ON p.order_id = o.id
			WHERE o.id = ?
		`, dispute.OrderID).Scan(&ownerID, &paymentID, &amountFen)
		if err != nil {
			return domain.Dispute{}, err
		}
		if _, err := tx.Exec(`UPDATE orders SET status = 'PAID', version = version + 1 WHERE id = ?`, dispute.OrderID); err != nil {
			return domain.Dispute{}, err
		}
		if _, err := tx.Exec(`UPDATE tasks SET status = 'BOOKED', version = version + 1 WHERE id = ?`, dispute.TaskID); err != nil {
			return domain.Dispute{}, err
		}
		if paymentID != "" && amountFen > 0 {
			existing, err := activeRefundByOrderTx(tx, dispute.OrderID)
			if err != nil {
				return domain.Dispute{}, err
			}
			if existing == nil {
				refundID := newID("refund")
				if _, err := tx.Exec(`
					INSERT INTO refunds(
						id, order_id, payment_id, out_refund_no, amount_fen, total_fen, reason,
						status, requested_by, created_at, updated_at
					) VALUES(?, ?, ?, ?, ?, ?, ?, 'REQUESTED', ?, ?, ?)
				`, refundID, dispute.OrderID, paymentID, "zooR_"+refundID, amountFen, amountFen,
					truncateRunes("争议裁决退款："+resolution, 80), ownerID, nowText, nowText); err != nil {
					return domain.Dispute{}, err
				}
			}
		}
	}

	updated, err := scanDispute(tx.QueryRow(`SELECT `+disputeColumns+` FROM disputes WHERE id = ?`, disputeID))
	if err != nil {
		return domain.Dispute{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Dispute{}, err
	}
	return updated, nil
}

func (s *Store) ListDisputes(status string, limit int) ([]domain.Dispute, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status == "ALL" {
		status = ""
	}
	query := `SELECT ` + disputeColumns + ` FROM disputes`
	args := []any{}
	if status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Dispute{}
	for rows.Next() {
		item, err := scanDispute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) latestDisputeByOrder(orderID string) (*domain.Dispute, error) {
	item, err := scanDispute(s.db.QueryRow(`SELECT `+disputeColumns+` FROM disputes WHERE order_id = ? ORDER BY created_at DESC LIMIT 1`, orderID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

const disputeColumns = `
	id, order_id, task_id, opened_by, opened_role, category, description,
	evidence_photos_json, status, resolution, resolved_by, created_at, resolved_at
`

func scanDispute(scanner taskScanner) (domain.Dispute, error) {
	var d domain.Dispute
	var photosJSON, createdAt string
	var resolvedAt sql.NullString
	err := scanner.Scan(
		&d.ID, &d.OrderID, &d.TaskID, &d.OpenedBy, &d.OpenedRole, &d.Category, &d.Description,
		&photosJSON, &d.Status, &d.Resolution, &d.ResolvedBy, &createdAt, &resolvedAt,
	)
	if err != nil {
		return domain.Dispute{}, err
	}
	d.EvidencePhotos = decodeStrings(photosJSON)
	d.CreatedAt = parseTimestamp(createdAt)
	d.ResolvedAt = nullableTimestamp(resolvedAt)
	return d, nil
}

// ReviewsForUser returns public reviews received by a sitter or owner.
func (s *Store) ReviewsForUser(userID, role string, limit int) ([]domain.Review, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	role = strings.ToUpper(strings.TrimSpace(role))
	if role == "" {
		role = "OWNER"
	}
	rows, err := s.db.Query(`
		SELECT id, order_id, task_id, reviewer_id, reviewee_id, role, stars, dimensions_json, comment, created_at
		FROM reviews
		WHERE reviewee_id = ? AND role = ?
		ORDER BY created_at DESC LIMIT ?
	`, userID, role, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reviews := []domain.Review{}
	for rows.Next() {
		var r domain.Review
		var dimsJSON, createdAt string
		if err := rows.Scan(&r.ID, &r.OrderID, &r.TaskID, &r.ReviewerID, &r.RevieweeID, &r.Role, &r.Stars, &dimsJSON, &r.Comment, &createdAt); err != nil {
			return nil, err
		}
		if strings.TrimSpace(dimsJSON) != "" && dimsJSON != "{}" {
			_ = json.Unmarshal([]byte(dimsJSON), &r.Dimensions)
		}
		r.CreatedAt = parseTimestamp(createdAt)
		reviews = append(reviews, r)
	}
	return reviews, rows.Err()
}

// SendOrderMessage appends an in-app chat message scoped to an order (owner <-> sitter only).
func (s *Store) SendOrderMessage(orderID, senderID string, req domain.SendOrderMessageRequest, now time.Time) (domain.OrderMessage, error) {
	content := strings.TrimSpace(req.Content)
	image := strings.TrimSpace(req.Image)
	if content == "" && image == "" {
		return domain.OrderMessage{}, validation("消息内容和图片不能同时为空")
	}
	if len([]rune(content)) > 500 {
		return domain.OrderMessage{}, validation("消息不能超过 500 字")
	}
	var taskID, ownerID, sitterID string
	err := s.db.QueryRow(`SELECT task_id, owner_id, student_id FROM orders WHERE id = ?`, orderID).Scan(&taskID, &ownerID, &sitterID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrderMessage{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.OrderMessage{}, err
	}
	senderRole := ""
	switch senderID {
	case ownerID:
		senderRole = "OWNER"
	case sitterID:
		senderRole = "SITTER"
	default:
		return domain.OrderMessage{}, forbidden("无权在该订单发送消息")
	}
	if image != "" {
		canonical, err := s.ensureUploadOwner(image, senderID)
		if err != nil {
			return domain.OrderMessage{}, err
		}
		image = canonical
	}
	sender, err := s.userByID(senderID)
	if err != nil {
		return domain.OrderMessage{}, err
	}
	msgID := newID("msg")
	if _, err := s.db.Exec(`
		INSERT INTO order_messages(id, order_id, task_id, sender_id, sender_role, content, image, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)
	`, msgID, orderID, taskID, senderID, senderRole, content, image, timestamp(now)); err != nil {
		return domain.OrderMessage{}, err
	}
	return domain.OrderMessage{
		ID: msgID, OrderID: orderID, TaskID: taskID,
		SenderID: senderID, SenderName: sender.Name, SenderRole: senderRole,
		Content: content, Image: image, CreatedAt: now,
	}, nil
}

func (s *Store) OrderMessages(orderID, viewerID string, limit int) ([]domain.OrderMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var ownerID, sitterID string
	err := s.db.QueryRow(`SELECT owner_id, student_id FROM orders WHERE id = ?`, orderID).Scan(&ownerID, &sitterID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("订单不存在")
	}
	if err != nil {
		return nil, err
	}
	if viewerID != ownerID && viewerID != sitterID {
		return nil, forbidden("无权查看该订单消息")
	}
	rows, err := s.db.Query(`
		SELECT m.id, m.order_id, m.task_id, m.sender_id, u.name, m.sender_role, m.content, m.image, m.created_at
		FROM order_messages m JOIN users u ON u.id = m.sender_id
		WHERE m.order_id = ?
		ORDER BY m.created_at ASC, m.id ASC
		LIMIT ?
	`, orderID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.OrderMessage{}
	for rows.Next() {
		var m domain.OrderMessage
		var createdAt string
		if err := rows.Scan(&m.ID, &m.OrderID, &m.TaskID, &m.SenderID, &m.SenderName, &m.SenderRole, &m.Content, &m.Image, &createdAt); err != nil {
			return nil, err
		}
		m.CreatedAt = parseTimestamp(createdAt)
		out = append(out, m)
	}
	return out, rows.Err()
}

// ExpireBiddingTasks transitions overdue BIDDING tasks and their active bids to EXPIRED.
func (s *Store) ExpireBiddingTasks(now time.Time) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	nowText := timestamp(now)
	rows, err := tx.Query(`
		SELECT id FROM tasks WHERE status = 'BIDDING' AND bid_deadline_at <= ?
	`, nowText)
	if err != nil {
		return 0, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	expired := 0
	for _, taskID := range ids {
		res, err := tx.Exec(`
			UPDATE tasks SET status = 'EXPIRED', version = version + 1
			WHERE id = ? AND status = 'BIDDING' AND bid_deadline_at <= ?
		`, taskID, nowText)
		if err != nil {
			return expired, err
		}
		affected, _ := res.RowsAffected()
		if affected == 1 {
			expired++
			if _, err := tx.Exec(`
				UPDATE bids SET status = 'EXPIRED', updated_at = ?
				WHERE task_id = ? AND status = 'ACTIVE'
			`, nowText, taskID); err != nil {
				return expired, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return expired, nil
}

// AutoConfirmOrders automatically confirms PENDING_CONFIRM orders older than autoConfirmAfter
// when no open dispute exists, releasing student_slots and unlocking settlement to ELIGIBLE.
func (s *Store) AutoConfirmOrders(now time.Time, autoConfirmAfter time.Duration) (int, error) {
	if autoConfirmAfter <= 0 {
		autoConfirmAfter = 24 * time.Hour
	}
	cutoff := timestamp(now.Add(-autoConfirmAfter))
	rows, err := s.db.Query(`
		SELECT id, task_id, student_id
		FROM orders
		WHERE status = 'PENDING_CONFIRM' AND completed_at IS NOT NULL AND completed_at <= ?
		  AND NOT EXISTS (SELECT 1 FROM disputes d WHERE d.order_id = orders.id AND d.status IN ('OPEN', 'UNDER_REVIEW'))
		ORDER BY completed_at ASC
	`, cutoff)
	if err != nil {
		return 0, err
	}
	type candidate struct {
		orderID  string
		taskID   string
		sitterID string
	}
	candidates := []candidate{}
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.orderID, &c.taskID, &c.sitterID); err != nil {
			rows.Close()
			return 0, err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}

	confirmed := 0
	for _, c := range candidates {
		tx, err := s.db.Begin()
		if err != nil {
			return confirmed, err
		}
		if err := s.finalizeOrderCompletionTx(tx, c.orderID, c.taskID, c.sitterID, now); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := tx.Commit(); err != nil {
			continue
		}
		confirmed++
	}
	return confirmed, nil
}

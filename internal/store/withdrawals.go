package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"zoo-go/internal/domain"
)

func (s *Store) SetWithdrawalPolicy(cooling time.Duration, minFen, maxDailyFen int64, weeklyLimit int) {
	if cooling < 0 {
		cooling = 0
	}
	if minFen <= 0 {
		minFen = defaultWithdrawalMinFen
	}
	if maxDailyFen <= 0 {
		maxDailyFen = defaultWithdrawalMaxDailyFen
	}
	if weeklyLimit <= 0 {
		weeklyLimit = defaultWithdrawalWeeklyLimit
	}
	s.withdrawalCooling = cooling
	s.withdrawalMinFen = minFen
	s.withdrawalMaxDailyFen = maxDailyFen
	s.withdrawalWeeklyLimit = weeklyLimit
}

func (s *Store) effectiveWithdrawalLimits() (cooling time.Duration, minFen, maxDailyFen int64, weeklyLimit int) {
	cooling = s.withdrawalCooling
	minFen = s.withdrawalMinFen
	if minFen <= 0 {
		minFen = defaultWithdrawalMinFen
	}
	maxDailyFen = s.withdrawalMaxDailyFen
	if maxDailyFen <= 0 {
		maxDailyFen = defaultWithdrawalMaxDailyFen
	}
	weeklyLimit = s.withdrawalWeeklyLimit
	if weeklyLimit <= 0 {
		weeklyLimit = defaultWithdrawalWeeklyLimit
	}
	return cooling, minFen, maxDailyFen, weeklyLimit
}

func (s *Store) withdrawalPolicyForSitter(sitterID string, now time.Time) (domain.WithdrawalPolicy, error) {
	cooling, minFen, maxDailyFen, weeklyLimit := s.effectiveWithdrawalLimits()
	weekAgo := timestamp(now.AddDate(0, 0, -7))
	var weeklyUsed int
	if err := s.db.QueryRow(`
		SELECT COUNT(*) FROM withdrawal_requests
		WHERE sitter_id = ? AND status IN ('PENDING', 'PAID') AND created_at >= ?
	`, sitterID, weekAgo).Scan(&weeklyUsed); err != nil {
		return domain.WithdrawalPolicy{}, err
	}
	coolingHours := int(cooling.Hours())
	return domain.WithdrawalPolicy{
		CoolingHours:    coolingHours,
		MinAmountFen:    minFen,
		MaxDailyFen:     maxDailyFen,
		WeeklyFreeLimit: weeklyLimit,
		WeeklyUsed:      weeklyUsed,
		ArrivalText:     "T+1 工作日到账微信零钱（0 手续费）",
		ScheduleText:    fmt.Sprintf("验收后 %d 小时冷静期自动解冻 · 每周二统一批结，满 ¥%d 也可随时申请提现（每周限 %d 次）", max(coolingHours, 24), minFen/100, weeklyLimit),
	}, nil
}

// RequestWithdrawal atomically claims all cooled-off ELIGIBLE settlements for a sitter
// into a single PENDING withdrawal request targeting WeChat Change payout.
func (s *Store) RequestWithdrawal(sitterID string, req domain.CreateWithdrawalRequest, now time.Time) (domain.WithdrawalRecord, error) {
	user, err := s.userByID(sitterID)
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	if !user.OwnerVerified {
		return domain.WithdrawalRecord{}, forbidden("请先完成实名认证后再申请提现")
	}
	cooling, minFen, maxDailyFen, weeklyLimit := s.effectiveWithdrawalLimits()

	tx, err := s.db.Begin()
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	weekAgo := timestamp(now.AddDate(0, 0, -7))
	var weeklyUsed int
	if err := tx.QueryRow(`
		SELECT COUNT(*) FROM withdrawal_requests
		WHERE sitter_id = ? AND status IN ('PENDING', 'PAID') AND created_at >= ?
	`, sitterID, weekAgo).Scan(&weeklyUsed); err != nil {
		return domain.WithdrawalRecord{}, err
	}
	if weeklyUsed >= weeklyLimit {
		return domain.WithdrawalRecord{}, conflict(fmt.Sprintf("近 7 天免费提现次数已达上限（%d 次），请下周再试", weeklyLimit))
	}

	dayStart := timestamp(now.Add(-24 * time.Hour))
	var dailyWithdrawn int64
	if err := tx.QueryRow(`
		SELECT COALESCE(SUM(amount_fen), 0) FROM withdrawal_requests
		WHERE sitter_id = ? AND status IN ('PENDING', 'PAID') AND created_at >= ?
	`, sitterID, dayStart).Scan(&dailyWithdrawn); err != nil {
		return domain.WithdrawalRecord{}, err
	}

	cutoff := timestamp(now.Add(-cooling))
	rows, err := tx.Query(`
		SELECT sr.id, sr.order_id, sr.sitter_payout_fen
		FROM settlement_records sr
		WHERE sr.sitter_id = ?
		  AND sr.status = 'ELIGIBLE'
		  AND sr.withdrawal_id = ''
		  AND sr.eligible_at IS NOT NULL
		  AND sr.eligible_at <= ?
		  AND NOT EXISTS (
			  SELECT 1 FROM disputes d
			  WHERE d.order_id = sr.order_id AND d.status IN ('OPEN', 'UNDER_REVIEW')
		  )
		ORDER BY sr.eligible_at ASC, sr.id ASC
	`, sitterID, cutoff)
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	type claimable struct {
		id        string
		orderID   string
		payoutFen int64
	}
	items := []claimable{}
	for rows.Next() {
		var c claimable
		if err := rows.Scan(&c.id, &c.orderID, &c.payoutFen); err != nil {
			rows.Close()
			return domain.WithdrawalRecord{}, err
		}
		items = append(items, c)
	}
	if err := rows.Close(); err != nil {
		return domain.WithdrawalRecord{}, err
	}

	var totalFen int64
	selectedIDs := make([]string, 0, len(items))
	for _, item := range items {
		if dailyWithdrawn+totalFen+item.payoutFen > maxDailyFen && len(selectedIDs) > 0 {
			break
		}
		totalFen += item.payoutFen
		selectedIDs = append(selectedIDs, item.id)
	}
	if totalFen <= 0 {
		if cooling > 0 {
			return domain.WithdrawalRecord{}, conflict(fmt.Sprintf("暂无已过 %d 小时冷静期的可提现余额", int(cooling.Hours())))
		}
		return domain.WithdrawalRecord{}, conflict("当前暂无可提现余额")
	}
	if totalFen < minFen {
		return domain.WithdrawalRecord{}, validation(fmt.Sprintf("可提现余额需满 ¥%d 方可提现（当前可提 ¥%.2f）", minFen/100, float64(totalFen)/100))
	}
	if dailyWithdrawn+totalFen > maxDailyFen {
		return domain.WithdrawalRecord{}, conflict(fmt.Sprintf("超出单日提现上限 ¥%d", maxDailyFen/100))
	}

	withdrawalID := newID("wd")
	nowText := timestamp(now)
	note := truncateRunes(strings.TrimSpace(req.Note), 200)
	if _, err := tx.Exec(`
		INSERT INTO withdrawal_requests(
			id, sitter_id, amount_fen, fee_fen, net_amount_fen,
			channel, status, settlement_ids_json, note, created_at, updated_at
		) VALUES(?, ?, ?, 0, ?, 'WECHAT_CHANGE', 'PENDING', ?, ?, ?, ?)
	`, withdrawalID, sitterID, totalFen, totalFen, marshalJSON(selectedIDs), note, nowText, nowText); err != nil {
		return domain.WithdrawalRecord{}, err
	}
	for _, settlementID := range selectedIDs {
		res, err := tx.Exec(`
			UPDATE settlement_records
			SET status = 'PROCESSING', withdrawal_id = ?, channel = 'WECHAT_CHANGE',
			    version = version + 1, updated_at = ?
			WHERE id = ? AND status = 'ELIGIBLE' AND withdrawal_id = ''
		`, withdrawalID, nowText, settlementID)
		if err != nil {
			return domain.WithdrawalRecord{}, err
		}
		affected, _ := res.RowsAffected()
		if affected != 1 {
			return domain.WithdrawalRecord{}, conflict("结算状态已变更，请刷新后重试")
		}
	}
	record, err := scanWithdrawal(tx.QueryRow(`SELECT `+withdrawalColumns+` FROM withdrawal_requests WHERE id = ?`, withdrawalID))
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.WithdrawalRecord{}, err
	}
	return record, nil
}

// ProcessWithdrawal approves (marks PAID & settles linked orders/tasks) or rejects (unlocks back to ELIGIBLE).
func (s *Store) ProcessWithdrawal(withdrawalID, reviewer string, req domain.ProcessWithdrawalRequest, now time.Time) (domain.WithdrawalRecord, error) {
	action := strings.ToUpper(strings.TrimSpace(req.Action))
	if action != "APPROVE" && action != "REJECT" {
		return domain.WithdrawalRecord{}, validation("审核动作必须为 APPROVE 或 REJECT")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	record, err := scanWithdrawal(tx.QueryRow(`SELECT `+withdrawalColumns+` FROM withdrawal_requests WHERE id = ?`, withdrawalID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WithdrawalRecord{}, notFound("提现申请不存在")
	}
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	if record.Status != domain.WithdrawalPending {
		return domain.WithdrawalRecord{}, conflict("该提现申请已处理：" + record.Status)
	}

	nowText := timestamp(now)
	note := truncateRunes(strings.TrimSpace(req.Note), 200)
	if action == "APPROVE" {
		channelOrderID := strings.TrimSpace(req.ChannelOrderID)
		if channelOrderID == "" {
			channelOrderID = "wx_change_" + withdrawalID
		}
		if _, err := tx.Exec(`
			UPDATE withdrawal_requests
			SET status = 'PAID', channel_order_id = ?, note = CASE WHEN ? <> '' THEN ? ELSE note END,
			    processed_at = ?, updated_at = ?
			WHERE id = ? AND status = 'PENDING'
		`, channelOrderID, note, note, nowText, nowText, withdrawalID); err != nil {
			return domain.WithdrawalRecord{}, err
		}
		for _, settlementID := range record.SettlementIDs {
			var orderID, taskID string
			if err := tx.QueryRow(`SELECT order_id, task_id FROM settlement_records WHERE id = ?`, settlementID).Scan(&orderID, &taskID); err != nil {
				return domain.WithdrawalRecord{}, err
			}
			if _, err := tx.Exec(`
				UPDATE settlement_records
				SET status = 'SETTLED', channel_order_id = ?, settled_at = ?, version = version + 1, updated_at = ?
				WHERE id = ? AND withdrawal_id = ?
			`, channelOrderID, nowText, nowText, settlementID, withdrawalID); err != nil {
				return domain.WithdrawalRecord{}, err
			}
			if _, err := tx.Exec(`UPDATE orders SET status = 'SETTLED', version = version + 1 WHERE id = ? AND status = 'COMPLETED'`, orderID); err != nil {
				return domain.WithdrawalRecord{}, err
			}
			if _, err := tx.Exec(`UPDATE tasks SET status = 'SETTLED', version = version + 1 WHERE id = ? AND status = 'COMPLETED'`, taskID); err != nil {
				return domain.WithdrawalRecord{}, err
			}
		}
	} else {
		if note == "" {
			note = "审核未通过，金额已退回可提现余额"
		}
		if _, err := tx.Exec(`
			UPDATE withdrawal_requests
			SET status = 'REJECTED', note = ?, processed_at = ?, updated_at = ?
			WHERE id = ? AND status = 'PENDING'
		`, note, nowText, nowText, withdrawalID); err != nil {
			return domain.WithdrawalRecord{}, err
		}
		if _, err := tx.Exec(`
			UPDATE settlement_records
			SET status = 'ELIGIBLE', withdrawal_id = '', version = version + 1, updated_at = ?
			WHERE withdrawal_id = ? AND status = 'PROCESSING'
		`, nowText, withdrawalID); err != nil {
			return domain.WithdrawalRecord{}, err
		}
	}

	updated, err := scanWithdrawal(tx.QueryRow(`SELECT `+withdrawalColumns+` FROM withdrawal_requests WHERE id = ?`, withdrawalID))
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.WithdrawalRecord{}, err
	}
	return updated, nil
}

func (s *Store) ListSitterWithdrawals(sitterID string, limit int) ([]domain.WithdrawalRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT `+withdrawalColumns+`
		FROM withdrawal_requests
		WHERE sitter_id = ?
		ORDER BY created_at DESC LIMIT ?
	`, sitterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.WithdrawalRecord{}
	for rows.Next() {
		rec, err := scanWithdrawal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) ListWithdrawals(status string, limit int) ([]domain.WithdrawalRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status == "ALL" {
		status = ""
	}
	query := `SELECT ` + withdrawalColumns + ` FROM withdrawal_requests`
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
	out := []domain.WithdrawalRecord{}
	for rows.Next() {
		rec, err := scanWithdrawal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

const withdrawalColumns = `
	id, sitter_id, amount_fen, fee_fen, net_amount_fen,
	channel, status, settlement_ids_json, channel_order_id, note,
	created_at, processed_at
`

func scanWithdrawal(scanner taskScanner) (domain.WithdrawalRecord, error) {
	var rec domain.WithdrawalRecord
	var idsJSON, createdAt string
	var processedAt sql.NullString
	err := scanner.Scan(
		&rec.ID, &rec.SitterID, &rec.AmountFen, &rec.FeeFen, &rec.NetAmountFen,
		&rec.Channel, &rec.Status, &idsJSON, &rec.ChannelOrderID, &rec.Note,
		&createdAt, &processedAt,
	)
	if err != nil {
		return domain.WithdrawalRecord{}, err
	}
	rec.SettlementIDs = decodeStrings(idsJSON)
	rec.CreatedAt = parseTimestamp(createdAt)
	rec.ProcessedAt = nullableTimestamp(processedAt)
	return rec, nil
}

package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"zoo-go/internal/domain"
)

const SmokeOutTradeNoPrefix = "zoo_smoke_"

func (s *Store) CreatePaymentSmokeOrder(userID string, amountFen int64, now time.Time) (domain.PaymentSmokeOrder, domain.PaymentAttempt, error) {
	if amountFen <= 0 {
		amountFen = 1
	}
	if amountFen > 100 {
		return domain.PaymentSmokeOrder{}, domain.PaymentAttempt{}, validation("联调测试金额仅支持 0.01–1.00 元")
	}
	var openID string
	err := s.db.QueryRow(`SELECT open_id FROM users WHERE id = ?`, userID).Scan(&openID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentSmokeOrder{}, domain.PaymentAttempt{}, notFound("用户不存在")
	}
	if err != nil {
		return domain.PaymentSmokeOrder{}, domain.PaymentAttempt{}, err
	}
	if strings.TrimSpace(openID) == "" || strings.HasPrefix(openID, "dev:") {
		return domain.PaymentSmokeOrder{}, domain.PaymentAttempt{}, conflict("当前登录为本地开发假账号（dev:），请先配置 WECHAT_APP_SECRET 并用真机微信登录后再发起支付")
	}
	id := newID("smoke")
	outTradeNo := SmokeOutTradeNoPrefix + strings.TrimPrefix(id, "smoke_")
	nowText := timestamp(now)
	if _, err := s.db.Exec(`
		INSERT INTO payment_smoke_orders(id, user_id, out_trade_no, amount_fen, status, created_at, updated_at)
		VALUES(?, ?, ?, ?, 'PREPARING', ?, ?)
	`, id, userID, outTradeNo, amountFen, nowText, nowText); err != nil {
		return domain.PaymentSmokeOrder{}, domain.PaymentAttempt{}, err
	}
	order := domain.PaymentSmokeOrder{
		ID:         id,
		UserID:     userID,
		OutTradeNo: outTradeNo,
		AmountFen:  amountFen,
		Status:     domain.PaymentPreparing,
		CreatedAt:  now,
	}
	attempt := domain.PaymentAttempt{
		ID:          id,
		OrderID:     id,
		OutTradeNo:  outTradeNo,
		Description: "微信支付JSAPI联调测试(0.01元)",
		PayerOpenID: openID,
		AmountFen:   amountFen,
		ExpireAt:    now.Add(10 * time.Minute),
	}
	return order, attempt, nil
}

func (s *Store) MarkPaymentSmokePrepared(smokeID, prepayID string, now time.Time) error {
	_, err := s.db.Exec(`
		UPDATE payment_smoke_orders
		SET status = 'PREPARED', prepay_id = ?, updated_at = ?
		WHERE id = ? AND status = 'PREPARING'
	`, prepayID, timestamp(now), smokeID)
	return err
}

func (s *Store) MarkPaymentSmokeFailed(smokeID string, now time.Time) error {
	_, err := s.db.Exec(`
		UPDATE payment_smoke_orders
		SET status = 'FAILED', updated_at = ?
		WHERE id = ? AND status = 'PREPARING'
	`, timestamp(now), smokeID)
	return err
}

func (s *Store) ApplyPaymentSmokeNotice(notice domain.PaymentNotice, fromWebhook bool, now time.Time) (domain.PaymentSmokeOrder, error) {
	if notice.TradeState != "SUCCESS" {
		return domain.PaymentSmokeOrder{}, conflict("支付尚未成功")
	}
	if strings.TrimSpace(notice.TransactionID) == "" {
		return domain.PaymentSmokeOrder{}, validation("支付交易号不能为空")
	}
	var amountFen int64
	var userID string
	err := s.db.QueryRow(`SELECT user_id, amount_fen FROM payment_smoke_orders WHERE out_trade_no = ?`, notice.OutTradeNo).Scan(&userID, &amountFen)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentSmokeOrder{}, notFound("联调支付单不存在")
	}
	if err != nil {
		return domain.PaymentSmokeOrder{}, err
	}
	if amountFen != notice.AmountFen {
		return domain.PaymentSmokeOrder{}, validation("联调支付金额与订单不一致")
	}
	paidAt := notice.SuccessAt
	if paidAt.IsZero() {
		paidAt = now
	}
	nowText := timestamp(now)
	paidText := timestamp(paidAt)
	if fromWebhook {
		if _, err := s.db.Exec(`
			UPDATE payment_smoke_orders
			SET status = 'PAID', wechat_transaction_id = ?, paid_at = COALESCE(paid_at, ?),
			    notify_verified = 1, notified_at = COALESCE(notified_at, ?), updated_at = ?
			WHERE out_trade_no = ?
		`, notice.TransactionID, paidText, nowText, nowText, notice.OutTradeNo); err != nil {
			return domain.PaymentSmokeOrder{}, err
		}
	} else {
		if _, err := s.db.Exec(`
			UPDATE payment_smoke_orders
			SET status = 'PAID', wechat_transaction_id = ?, paid_at = COALESCE(paid_at, ?), updated_at = ?
			WHERE out_trade_no = ?
		`, notice.TransactionID, paidText, nowText, notice.OutTradeNo); err != nil {
			return domain.PaymentSmokeOrder{}, err
		}
	}
	return s.PaymentSmokeOrderByOutTradeNo(userID, notice.OutTradeNo)
}

func (s *Store) PaymentSmokeOrderByOutTradeNo(userID, outTradeNo string) (domain.PaymentSmokeOrder, error) {
	var rec domain.PaymentSmokeOrder
	var notifyVerified int
	var createdAt string
	var paidAt, notifiedAt sql.NullString
	err := s.db.QueryRow(`
		SELECT id, user_id, out_trade_no, amount_fen, status, prepay_id,
		       wechat_transaction_id, notify_verified, created_at, paid_at, notified_at
		FROM payment_smoke_orders
		WHERE out_trade_no = ? AND user_id = ?
	`, strings.TrimSpace(outTradeNo), userID).Scan(
		&rec.ID, &rec.UserID, &rec.OutTradeNo, &rec.AmountFen, &rec.Status, &rec.PrepayID,
		&rec.WeChatTransactionID, &notifyVerified, &createdAt, &paidAt, &notifiedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentSmokeOrder{}, notFound("联调支付单不存在")
	}
	if err != nil {
		return domain.PaymentSmokeOrder{}, err
	}
	rec.NotifyVerified = notifyVerified == 1
	rec.CreatedAt = parseTimestamp(createdAt)
	rec.PaidAt = nullableTimestamp(paidAt)
	rec.NotifiedAt = nullableTimestamp(notifiedAt)
	return rec, nil
}

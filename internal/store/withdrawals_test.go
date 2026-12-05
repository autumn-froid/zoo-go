package store

import (
	"fmt"
	"testing"
	"time"

	"zoo-go/internal/domain"
)

func completePaidOrderForWithdrawal(t *testing.T, st *Store, ownerID, sitterID, petID string, priceFen int64, seq int, now time.Time) domain.TaskView {
	t.Helper()
	task := publishTestTask(t, st, ownerID, petID)
	bid, err := st.SubmitBid(task.ID, testBidRequest(sitterID, priceFen), now)
	if err != nil {
		t.Fatalf("SubmitBid(%d) error = %v", seq, err)
	}
	awarded, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: ownerID, BidID: bid.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask(%d) error = %v", seq, err)
	}
	attempt, err := st.PreparePayment(awarded.OrderID, ownerID, now)
	if err != nil {
		t.Fatalf("PreparePayment(%d) error = %v", seq, err)
	}
	if _, _, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo:    attempt.OutTradeNo,
		TransactionID: fmt.Sprintf("wx-wd-%d", seq),
		TradeState:    "SUCCESS",
		AmountFen:     attempt.AmountFen,
		SuccessAt:     now,
	}, now); err != nil {
		t.Fatalf("ApplyPaymentNotice(%d) error = %v", seq, err)
	}
	if _, err := st.CheckInWithMeta(awarded.OrderID, sitterID, domain.CheckInRequest{
		Latitude: 39.9999, Longitude: 116.3270, DayIndex: 1,
	}, now); err != nil {
		t.Fatalf("CheckIn(%d) error = %v", seq, err)
	}
	p1 := fmt.Sprintf("wd_%d_1.jpg", seq)
	p2 := fmt.Sprintf("wd_%d_2.jpg", seq)
	for _, f := range []string{p1, p2} {
		if err := st.RecordUpload(sitterID, f, f, "image/jpeg", 128, now); err != nil {
			t.Fatalf("RecordUpload(%s) error = %v", f, err)
		}
	}
	if _, err := st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID: sitterID,
		Photos:    []string{"/uploads/" + p1, "/uploads/" + p2},
	}, now); err != nil {
		t.Fatalf("Complete(%d) error = %v", seq, err)
	}
	confirmed, err := st.Confirm(awarded.OrderID, ownerID, now)
	if err != nil {
		t.Fatalf("Confirm(%d) error = %v", seq, err)
	}
	return confirmed
}

func TestWithdrawalCoolingThresholdRejectApproveAndWeeklyLimit(t *testing.T) {
	st := newTestStore(t)
	st.SetWithdrawalPolicy(24*time.Hour, 5000, 500000, 2)

	now := time.Now()
	owner := createWeChatTestUser(t, st, "提现测试主人")
	sitter := createLocatedAdultSitter(t, st, "提现测试宠护师")
	pet := createTestPet(t, st, owner.ID)

	// 1. Order 1: ¥40 base -> sitter payout ¥34 (3400 fen, below ¥50 min).
	completePaidOrderForWithdrawal(t, st, owner.ID, sitter.ID, pet.ID, 4000, 1, now)

	// Immediately after Confirm: funds are in CoolingFen (T+1 24h), NOT AvailableFen!
	e0, err := st.StudentEarningsAt(sitter.ID, now.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("StudentEarningsAt(cooling) error = %v", err)
	}
	if e0.CoolingFen != 3400 || e0.AvailableFen != 0 {
		t.Fatalf("during cooling: CoolingFen=%d AvailableFen=%d, want 3400/0", e0.CoolingFen, e0.AvailableFen)
	}
	_, err = st.RequestWithdrawal(sitter.ID, domain.CreateWithdrawalRequest{}, now.Add(2*time.Hour))
	requireAppErrorStatus(t, err, 409)

	// 2. After 24h cooling, ¥34 moves to AvailableFen, but below ¥50 minimum -> 400 validation error.
	afterCool := now.Add(25 * time.Hour)
	e1, err := st.StudentEarningsAt(sitter.ID, afterCool)
	if err != nil {
		t.Fatalf("StudentEarningsAt(afterCool) error = %v", err)
	}
	if e1.CoolingFen != 0 || e1.AvailableFen != 3400 {
		t.Fatalf("after cooling: CoolingFen=%d AvailableFen=%d, want 0/3400", e1.CoolingFen, e1.AvailableFen)
	}
	_, err = st.RequestWithdrawal(sitter.ID, domain.CreateWithdrawalRequest{}, afterCool)
	requireAppErrorStatus(t, err, 400)

	// 3. Order 2: ¥60 base -> sitter payout (repeat tier 2: 10% fee) = ¥54 (5400 fen).
	// Total after 24h cooling = 3400 + 5400 = 8800 fen (>= ¥50).
	completePaidOrderForWithdrawal(t, st, owner.ID, sitter.ID, pet.ID, 6000, 2, now)
	wd1, err := st.RequestWithdrawal(sitter.ID, domain.CreateWithdrawalRequest{Note: "首次提现"}, afterCool)
	if err != nil {
		t.Fatalf("RequestWithdrawal(1) error = %v", err)
	}
	if wd1.AmountFen != 8800 || wd1.Status != domain.WithdrawalPending || len(wd1.SettlementIDs) != 2 {
		t.Fatalf("unexpected withdrawal 1: %+v", wd1)
	}
	e2, err := st.StudentEarningsAt(sitter.ID, afterCool)
	if err != nil {
		t.Fatalf("StudentEarningsAt(withdrawing) error = %v", err)
	}
	if e2.AvailableFen != 0 || e2.WithdrawingFen != 8800 || e2.Policy.WeeklyUsed != 1 {
		t.Fatalf("while withdrawing: %+v", e2)
	}

	// 4. Rejecting wd1 restores funds back to AvailableFen and frees weekly quota!
	rejected, err := st.ProcessWithdrawal(wd1.ID, "admin", domain.ProcessWithdrawalRequest{
		Action: "REJECT", Note: "通道维护请重试",
	}, afterCool.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("ProcessWithdrawal(REJECT) error = %v", err)
	}
	if rejected.Status != domain.WithdrawalRejected {
		t.Fatalf("rejected status = %s", rejected.Status)
	}
	e3, err := st.StudentEarningsAt(sitter.ID, afterCool.Add(15*time.Minute))
	if err != nil {
		t.Fatalf("StudentEarningsAt(afterReject) error = %v", err)
	}
	if e3.AvailableFen != 8800 || e3.WithdrawingFen != 0 || e3.Policy.WeeklyUsed != 0 {
		t.Fatalf("after reject: %+v", e3)
	}

	// 5. Re-apply and APPROVE -> marks orders/tasks/settlements SETTLED and moves to WithdrawnFen.
	wd2, err := st.RequestWithdrawal(sitter.ID, domain.CreateWithdrawalRequest{}, afterCool.Add(20*time.Minute))
	if err != nil {
		t.Fatalf("RequestWithdrawal(2) error = %v", err)
	}
	paid, err := st.ProcessWithdrawal(wd2.ID, "admin", domain.ProcessWithdrawalRequest{
		Action: "APPROVE", ChannelOrderID: "wx_batch_001",
	}, afterCool.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("ProcessWithdrawal(APPROVE) error = %v", err)
	}
	if paid.Status != domain.WithdrawalPaid || paid.ChannelOrderID != "wx_batch_001" {
		t.Fatalf("unexpected paid withdrawal: %+v", paid)
	}
	e4, err := st.StudentEarningsAt(sitter.ID, afterCool.Add(35*time.Minute))
	if err != nil {
		t.Fatalf("StudentEarningsAt(afterApprove) error = %v", err)
	}
	if e4.WithdrawnFen != 8800 || e4.AvailableFen != 0 || e4.WithdrawingFen != 0 || e4.Policy.WeeklyUsed != 1 {
		t.Fatalf("after approve: %+v", e4)
	}

	// 6. Weekly limit check: 2nd approved withdrawal succeeds, 3rd within 7 days is blocked!
	completePaidOrderForWithdrawal(t, st, owner.ID, sitter.ID, pet.ID, 6000, 3, now.Add(1*time.Minute))
	wd3, err := st.RequestWithdrawal(sitter.ID, domain.CreateWithdrawalRequest{}, afterCool.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("RequestWithdrawal(3) error = %v", err)
	}
	if _, err := st.ProcessWithdrawal(wd3.ID, "admin", domain.ProcessWithdrawalRequest{Action: "APPROVE"}, afterCool.Add(70*time.Minute)); err != nil {
		t.Fatalf("ProcessWithdrawal(3) error = %v", err)
	}
	completePaidOrderForWithdrawal(t, st, owner.ID, sitter.ID, pet.ID, 6000, 4, now.Add(2*time.Minute))
	_, err = st.RequestWithdrawal(sitter.ID, domain.CreateWithdrawalRequest{}, afterCool.Add(2*time.Hour))
	requireAppErrorStatus(t, err, 409)
}

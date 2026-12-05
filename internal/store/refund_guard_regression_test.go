package store

import (
	"errors"
	"testing"
	"time"

	"zoo-go/internal/domain"
)

// RFG-prefixed regression tests for Issue 3: every task mutation in the refund
// lifecycle must be scoped to the refunded order. A superseded PAID_LATE order
// can coexist with a newer live PAID order on the same task (ux_orders_active_task
// excludes REFUNDING), so an unguarded UPDATE ... WHERE id = ? would hijack the
// live booking when the old order's refund is processed.

type RFGFixture struct {
	st      *Store
	owner   domain.Profile
	student domain.Profile
	task    domain.TaskView
	bidID   string
}

func RFGNewFixture(t *testing.T) *RFGFixture {
	t.Helper()
	st := newTestStore(t)
	owner := createWeChatTestUser(t, st, "RFG主人")
	student := createVerifiedStudent(t, st, "RFG学生")
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)
	bid, err := st.SubmitBid(task.ID, testBidRequest(student.ID, 4500), time.Now())
	if err != nil {
		t.Fatalf("RFG: SubmitBid() error = %v", err)
	}
	return &RFGFixture{st: st, owner: owner, student: student, task: task, bidID: bid.MyBid.ID}
}

func (f *RFGFixture) RFGAwardAt(t *testing.T, now time.Time) domain.TaskView {
	t.Helper()
	view, err := f.st.AwardTask(f.task.ID, domain.AwardRequest{OwnerID: f.owner.ID, BidID: f.bidID}, now)
	if err != nil {
		t.Fatalf("RFG: AwardTask() error = %v", err)
	}
	return view
}

func (f *RFGFixture) RFGPrepare(t *testing.T, orderID string, now time.Time) domain.PaymentAttempt {
	t.Helper()
	attempt, err := f.st.PreparePayment(orderID, f.owner.ID, now)
	if err != nil {
		t.Fatalf("RFG: PreparePayment(%s) error = %v", orderID, err)
	}
	return attempt
}

func (f *RFGFixture) RFGNotifySuccess(t *testing.T, orderID, transactionID string, now time.Time) domain.TaskView {
	t.Helper()
	attempt := f.RFGPrepare(t, orderID, now)
	view, late, err := f.st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: transactionID,
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: now,
	}, now)
	if err != nil {
		t.Fatalf("RFG: ApplyPaymentNotice(%s) error = %v", orderID, err)
	}
	if late {
		t.Fatalf("RFG: ApplyPaymentNotice(%s) late = true, want on-time payment", orderID)
	}
	return view
}

func RFGTaskRow(t *testing.T, st *Store, taskID string) (status, orderID string) {
	t.Helper()
	if err := st.db.QueryRow(`SELECT status, order_id FROM tasks WHERE id = ?`, taskID).Scan(&status, &orderID); err != nil {
		t.Fatalf("RFG: read task %s: %v", taskID, err)
	}
	return status, orderID
}

func RFGOrderSlotCount(t *testing.T, st *Store, orderID string) int {
	t.Helper()
	var count int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM student_slots WHERE order_id = ?`, orderID).Scan(&count); err != nil {
		t.Fatalf("RFG: count student slots for order %s: %v", orderID, err)
	}
	return count
}

func RFGOrderView(t *testing.T, st *Store, ownerID, orderID string) *domain.Order {
	t.Helper()
	view, err := st.Order(orderID, ownerID, "owner")
	if err != nil {
		t.Fatalf("RFG: Order(%s) error = %v", orderID, err)
	}
	if view.Order == nil {
		t.Fatalf("RFG: Order(%s) view has no order", orderID)
	}
	return view.Order
}

func RFGRefundView(t *testing.T, st *Store, refundID string) domain.Refund {
	t.Helper()
	refund, _, err := st.RefundPaymentInfo(refundID)
	if err != nil {
		t.Fatalf("RFG: RefundPaymentInfo(%s) error = %v", refundID, err)
	}
	return refund
}

func RFGTaskView(t *testing.T, st *Store, ownerID, taskID string) domain.TaskView {
	t.Helper()
	view, err := st.Task(taskID, ownerID, "owner")
	if err != nil {
		t.Fatalf("RFG: Task(%s) error = %v", taskID, err)
	}
	return view
}

// RFGNewRequestedNormalRefund builds a paid+booked task with a REQUESTED refund
// that has not been started yet.
func RFGNewRequestedNormalRefund(t *testing.T) (*RFGFixture, domain.Refund, time.Time) {
	t.Helper()
	f := RFGNewFixture(t)
	now := time.Now()
	awarded := f.RFGAwardAt(t, now)
	f.RFGNotifySuccess(t, awarded.OrderID, "rfg-wx-normal-payment", now)
	refund, err := f.st.RequestRefund(awarded.OrderID, domain.RefundRequest{OwnerID: f.owner.ID, Reason: "RFG 临时取消"}, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("RFG: RequestRefund() error = %v", err)
	}
	if refund.Status != domain.RefundRequested {
		t.Fatalf("RFG: requested refund status = %s, want REQUESTED", refund.Status)
	}
	return f, refund, now
}

func RFGStartNormalRefund(t *testing.T, f *RFGFixture, refund domain.Refund, now time.Time) {
	t.Helper()
	started, _, err := f.st.StartRefund(refund.ID, "rfg-admin", now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("RFG: StartRefund(%s) error = %v", refund.ID, err)
	}
	if started.Status != domain.RefundProcessing {
		t.Fatalf("RFG: started refund status = %s, want PROCESSING", started.Status)
	}
}

type RFGSupersededLate struct {
	f           *RFGFixture
	oldOrderID  string
	liveOrderID string
	refund      domain.Refund
	lateAt      time.Time
}

// RFGNewSupersededLate builds the verified live-bug state: order O1 expired
// unpaid (slots released), the task was re-awarded to O2 and paid normally
// (task BOOKED, order_id = O2, O2 slots reserved), and only afterwards does the
// stale WeChat callback for O1 arrive, marking O1 REFUNDING + PAID_LATE with a
// REQUESTED refund while the live O2 booking stays untouched.
func RFGNewSupersededLate(t *testing.T) *RFGSupersededLate {
	t.Helper()
	f := RFGNewFixture(t)
	now := time.Now()
	first := f.RFGAwardAt(t, now)
	oldAttempt := f.RFGPrepare(t, first.OrderID, now)
	expireAt := first.PayDeadlineAt.Add(time.Second)
	expired, err := f.st.ExpirePendingPayment(first.OrderID, expireAt)
	if err != nil {
		t.Fatalf("RFG: ExpirePendingPayment() error = %v", err)
	}
	if !expired {
		t.Fatal("RFG: ExpirePendingPayment() = false, want true")
	}
	second := f.RFGAwardAt(t, expireAt)
	lateAt := expireAt.Add(time.Second)
	oldView, late, err := f.st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: oldAttempt.OutTradeNo, TransactionID: "rfg-wx-superseded-old",
		TradeState: "SUCCESS", AmountFen: oldAttempt.AmountFen, SuccessAt: lateAt,
	}, lateAt)
	if err != nil {
		t.Fatalf("RFG: ApplyPaymentNotice(superseded old order) error = %v", err)
	}
	if !late || oldView.Refund == nil || oldView.Refund.Status != domain.RefundRequested {
		t.Fatalf("RFG: superseded late payment state = late=%v refund=%+v", late, oldView.Refund)
	}
	oldRefund := *oldView.Refund
	f.RFGNotifySuccess(t, second.OrderID, "rfg-wx-live-order", lateAt.Add(time.Second))
	if got := RFGOrderView(t, f.st, f.owner.ID, second.OrderID); got.Status != domain.OrderPaid {
		t.Fatalf("RFG: live order status = %s, want PAID", got.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != second.OrderID {
		t.Fatalf("RFG: live task = status=%s order=%s, want BOOKED/%s", status, orderID, second.OrderID)
	}
	return &RFGSupersededLate{f: f, oldOrderID: first.OrderID, liveOrderID: second.OrderID, refund: oldRefund, lateAt: lateAt}
}

func (s *RFGSupersededLate) RFGAssertLiveBooking(t *testing.T) {
	t.Helper()
	if status, orderID := RFGTaskRow(t, s.f.st, s.f.task.ID); status != domain.TaskBooked || orderID != s.liveOrderID {
		t.Fatalf("RFG: live task hijacked: status=%s order=%s, want BOOKED/%s", status, orderID, s.liveOrderID)
	}
	live := RFGTaskView(t, s.f.st, s.f.owner.ID, s.f.task.ID)
	if live.Status != domain.TaskBooked || live.OrderID != s.liveOrderID {
		t.Fatalf("RFG: live task view = status=%s order=%s, want BOOKED/%s", live.Status, live.OrderID, s.liveOrderID)
	}
	if live.Order == nil || live.Order.Status != domain.OrderPaid || live.Order.PaymentStatus != domain.PaymentPaid {
		t.Fatalf("RFG: live order view = %+v, want PAID/PAID", live.Order)
	}
	if got := RFGOrderView(t, s.f.st, s.f.owner.ID, s.liveOrderID); got.Status != domain.OrderPaid {
		t.Fatalf("RFG: live order status = %s, want PAID", got.Status)
	}
	if got := RFGOrderSlotCount(t, s.f.st, s.liveOrderID); got == 0 {
		t.Fatal("RFG: live order lost its student slots")
	}
}

func TestRFGSupersededPaidLateRefundSuccessDoesNotHijackLiveOrder(t *testing.T) {
	state := RFGNewSupersededLate(t)
	liveSlotsBefore := RFGOrderSlotCount(t, state.f.st, state.liveOrderID)

	started, outTradeNo, err := state.f.st.StartRefund(state.refund.ID, "rfg-admin", state.lateAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("RFG: StartRefund(superseded PAID_LATE) error = %v, want nil (guarded task update is a no-op)", err)
	}
	if started.Status != domain.RefundProcessing {
		t.Fatalf("RFG: started superseded refund status = %s, want PROCESSING", started.Status)
	}
	if outTradeNo == "" {
		t.Fatal("RFG: StartRefund() returned empty out_trade_no")
	}
	state.RFGAssertLiveBooking(t)
	if got := RFGRefundView(t, state.f.st, state.refund.ID).Status; got != domain.RefundProcessing {
		t.Fatalf("RFG: superseded refund status = %s, want PROCESSING", got)
	}

	refund, err := state.f.st.ApplyRefundResult(state.refund.ID, "rfg-wx-refund-superseded",
		domain.RefundSucceeded, state.refund.AmountFen, state.lateAt, state.lateAt.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("RFG: ApplyRefundResult(superseded SUCCESS) error = %v", err)
	}
	if refund.Status != domain.RefundSucceeded {
		t.Fatalf("RFG: superseded refund status = %s, want SUCCESS", refund.Status)
	}
	if got := RFGOrderView(t, state.f.st, state.f.owner.ID, state.oldOrderID); got.Status != domain.OrderRefunded {
		t.Fatalf("RFG: superseded order status = %s, want REFUNDED", got.Status)
	}
	if got := RFGRefundView(t, state.f.st, state.refund.ID).Status; got != domain.RefundSucceeded {
		t.Fatalf("RFG: persisted superseded refund status = %s, want SUCCESS", got)
	}
	state.RFGAssertLiveBooking(t)
	if got := RFGOrderSlotCount(t, state.f.st, state.liveOrderID); got != liveSlotsBefore {
		t.Fatalf("RFG: live slots = %d after refunding superseded order, want %d", got, liveSlotsBefore)
	}
	if got := RFGOrderSlotCount(t, state.f.st, state.oldOrderID); got != 0 {
		t.Fatalf("RFG: superseded order slots = %d, want 0 (released at expiry)", got)
	}
}

func TestRFGSupersededPaidLateRefundFailureLeavesLiveOrderUntouched(t *testing.T) {
	t.Run("closed notification", func(t *testing.T) {
		state := RFGNewSupersededLate(t)
		if _, _, err := state.f.st.StartRefund(state.refund.ID, "rfg-admin", state.lateAt.Add(time.Minute)); err != nil {
			t.Fatalf("RFG: StartRefund(superseded PAID_LATE) error = %v", err)
		}
		refund, err := state.f.st.ApplyRefundResult(state.refund.ID, "rfg-wx-refund-superseded-closed",
			"CLOSED", state.refund.AmountFen, time.Time{}, state.lateAt.Add(2*time.Minute))
		if err != nil {
			t.Fatalf("RFG: ApplyRefundResult(superseded CLOSED) error = %v, want nil", err)
		}
		if refund.Status != domain.RefundFailed {
			t.Fatalf("RFG: superseded refund status = %s, want FAILED", refund.Status)
		}
		state.RFGAssertLiveBooking(t)
	})

	t.Run("fail refund", func(t *testing.T) {
		state := RFGNewSupersededLate(t)
		if _, _, err := state.f.st.StartRefund(state.refund.ID, "rfg-admin", state.lateAt.Add(time.Minute)); err != nil {
			t.Fatalf("RFG: StartRefund(superseded PAID_LATE) error = %v", err)
		}
		if err := state.f.st.FailRefund(state.refund.ID, "RFG 退款失败", state.lateAt.Add(2*time.Minute)); err != nil {
			t.Fatalf("RFG: FailRefund(superseded PAID_LATE) error = %v, want nil", err)
		}
		if got := RFGRefundView(t, state.f.st, state.refund.ID).Status; got != domain.RefundFailed {
			t.Fatalf("RFG: superseded refund status = %s, want FAILED", got)
		}
		state.RFGAssertLiveBooking(t)
	})
}

func TestRFGCurrentOrderPaidLateRefundCancelsTask(t *testing.T) {
	f := RFGNewFixture(t)
	now := time.Now()
	awarded := f.RFGAwardAt(t, now)
	attempt := f.RFGPrepare(t, awarded.OrderID, now)
	lateAt := awarded.PayDeadlineAt.Add(time.Minute)
	view, late, err := f.st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "rfg-wx-current-order-late",
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: lateAt,
	}, lateAt)
	if err != nil {
		t.Fatalf("RFG: ApplyPaymentNotice(current-order late) error = %v", err)
	}
	if !late || view.Refund == nil || view.Refund.Status != domain.RefundRequested {
		t.Fatalf("RFG: current-order late payment state = late=%v view=%+v", late, view)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskRefunding || orderID != awarded.OrderID {
		t.Fatalf("RFG: task after late payment = status=%s order=%s, want REFUNDING/%s", status, orderID, awarded.OrderID)
	}
	slotsBefore := RFGOrderSlotCount(t, f.st, awarded.OrderID)
	if slotsBefore == 0 {
		t.Fatal("RFG: late payment setup unexpectedly released the student slots")
	}

	started, _, err := f.st.StartRefund(view.Refund.ID, "rfg-admin", lateAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("RFG: StartRefund(current-order PAID_LATE) error = %v, want nil", err)
	}
	if started.Status != domain.RefundProcessing {
		t.Fatalf("RFG: started current-order late refund status = %s, want PROCESSING", started.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskRefunding || orderID != awarded.OrderID {
		t.Fatalf("RFG: task after StartRefund = status=%s order=%s, want REFUNDING/%s", status, orderID, awarded.OrderID)
	}

	refund, err := f.st.ApplyRefundResult(view.Refund.ID, "rfg-wx-refund-current-order-late",
		domain.RefundSucceeded, view.Refund.AmountFen, lateAt, lateAt.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("RFG: ApplyRefundResult(current-order PAID_LATE SUCCESS) error = %v", err)
	}
	if refund.Status != domain.RefundSucceeded {
		t.Fatalf("RFG: current-order late refund status = %s, want SUCCESS", refund.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskCancelled || orderID != awarded.OrderID {
		t.Fatalf("RFG: task after refund success = status=%s order=%s, want CANCELLED/%s", status, orderID, awarded.OrderID)
	}
	if got := RFGOrderView(t, f.st, f.owner.ID, awarded.OrderID); got.Status != domain.OrderRefunded {
		t.Fatalf("RFG: order status = %s, want REFUNDED", got.Status)
	}
	if got := RFGOrderSlotCount(t, f.st, awarded.OrderID); got != 0 {
		t.Fatalf("RFG: student slots = %d after refund success, want 0", got)
	}
}

func TestRFGNormalRefundLifecycle(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		f, refund, now := RFGNewRequestedNormalRefund(t)
		slotsBefore := RFGOrderSlotCount(t, f.st, refund.OrderID)
		if slotsBefore == 0 {
			t.Fatal("RFG: paid order should hold student slots")
		}
		RFGStartNormalRefund(t, f, refund, now)
		if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskRefunding || orderID != refund.OrderID {
			t.Fatalf("RFG: task after StartRefund = status=%s order=%s, want REFUNDING/%s", status, orderID, refund.OrderID)
		}
		if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderRefunding {
			t.Fatalf("RFG: order after StartRefund = %s, want REFUNDING", got.Status)
		}
		succeeded, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-normal-success",
			domain.RefundSucceeded, refund.AmountFen, now, now.Add(3*time.Minute))
		if err != nil {
			t.Fatalf("RFG: ApplyRefundResult(SUCCESS) error = %v", err)
		}
		if succeeded.Status != domain.RefundSucceeded {
			t.Fatalf("RFG: refund status = %s, want SUCCESS", succeeded.Status)
		}
		if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskCancelled || orderID != refund.OrderID {
			t.Fatalf("RFG: task after refund success = status=%s order=%s, want CANCELLED/%s", status, orderID, refund.OrderID)
		}
		if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderRefunded {
			t.Fatalf("RFG: order after refund success = %s, want REFUNDED", got.Status)
		}
		if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != 0 {
			t.Fatalf("RFG: student slots after refund success = %d, want 0", got)
		}
	})

	t.Run("failure restores booking", func(t *testing.T) {
		f, refund, now := RFGNewRequestedNormalRefund(t)
		slotsBefore := RFGOrderSlotCount(t, f.st, refund.OrderID)
		RFGStartNormalRefund(t, f, refund, now)
		if err := f.st.FailRefund(refund.ID, "RFG 退款失败", now.Add(3*time.Minute)); err != nil {
			t.Fatalf("RFG: FailRefund() error = %v", err)
		}
		if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != refund.OrderID {
			t.Fatalf("RFG: task after failed refund = status=%s order=%s, want BOOKED/%s", status, orderID, refund.OrderID)
		}
		if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderPaid {
			t.Fatalf("RFG: order after failed refund = %s, want PAID", got.Status)
		}
		if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundFailed {
			t.Fatalf("RFG: refund status after failure = %s, want FAILED", got)
		}
		if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != slotsBefore {
			t.Fatalf("RFG: student slots after failed refund = %d, want %d", got, slotsBefore)
		}
	})

	t.Run("success after failed notification", func(t *testing.T) {
		f, refund, now := RFGNewRequestedNormalRefund(t)
		RFGStartNormalRefund(t, f, refund, now)
		if _, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-normal-closed",
			"CLOSED", refund.AmountFen, time.Time{}, now.Add(3*time.Minute)); err != nil {
			t.Fatalf("RFG: ApplyRefundResult(CLOSED) error = %v", err)
		}
		if status, _ := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked {
			t.Fatalf("RFG: task after failed notification = %s, want BOOKED", status)
		}
		succeeded, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-normal-success",
			domain.RefundSucceeded, refund.AmountFen, now, now.Add(4*time.Minute))
		if err != nil {
			t.Fatalf("RFG: ApplyRefundResult(SUCCESS after FAILED) error = %v", err)
		}
		if succeeded.Status != domain.RefundSucceeded {
			t.Fatalf("RFG: refund status = %s, want SUCCESS", succeeded.Status)
		}
		if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskCancelled || orderID != refund.OrderID {
			t.Fatalf("RFG: task after late success = status=%s order=%s, want CANCELLED/%s", status, orderID, refund.OrderID)
		}
		if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderRefunded {
			t.Fatalf("RFG: order after late success = %s, want REFUNDED", got.Status)
		}
		if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != 0 {
			t.Fatalf("RFG: student slots after late success = %d, want 0", got)
		}
	})
}

func TestRFGDuplicateRefundNotificationsAreIdempotent(t *testing.T) {
	t.Run("duplicate success", func(t *testing.T) {
		f, refund, now := RFGNewRequestedNormalRefund(t)
		RFGStartNormalRefund(t, f, refund, now)
		first, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-dup-success",
			domain.RefundSucceeded, refund.AmountFen, now, now.Add(3*time.Minute))
		if err != nil {
			t.Fatalf("RFG: first ApplyRefundResult(SUCCESS) error = %v", err)
		}
		second, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-dup-success",
			domain.RefundSucceeded, refund.AmountFen, now, now.Add(4*time.Minute))
		if err != nil {
			t.Fatalf("RFG: duplicate ApplyRefundResult(SUCCESS) error = %v, want nil", err)
		}
		if first.Status != domain.RefundSucceeded || second.Status != domain.RefundSucceeded {
			t.Fatalf("RFG: duplicate success statuses = %s/%s, want SUCCESS/SUCCESS", first.Status, second.Status)
		}
		if first.ID != second.ID {
			t.Fatalf("RFG: duplicate success refund ids = %s/%s", first.ID, second.ID)
		}
		if status, _ := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskCancelled {
			t.Fatalf("RFG: task after duplicate success = %s, want CANCELLED", status)
		}
	})

	t.Run("duplicate closed", func(t *testing.T) {
		f, refund, now := RFGNewRequestedNormalRefund(t)
		RFGStartNormalRefund(t, f, refund, now)
		if _, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-dup-closed",
			"CLOSED", refund.AmountFen, time.Time{}, now.Add(3*time.Minute)); err != nil {
			t.Fatalf("RFG: first ApplyRefundResult(CLOSED) error = %v", err)
		}
		if _, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-dup-closed",
			"CLOSED", refund.AmountFen, time.Time{}, now.Add(4*time.Minute)); err != nil {
			t.Fatalf("RFG: duplicate ApplyRefundResult(CLOSED) error = %v, want nil", err)
		}
		if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != refund.OrderID {
			t.Fatalf("RFG: task after duplicate CLOSED = status=%s order=%s, want BOOKED/%s", status, orderID, refund.OrderID)
		}
		if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderPaid {
			t.Fatalf("RFG: order after duplicate CLOSED = %s, want PAID", got.Status)
		}
		if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundFailed {
			t.Fatalf("RFG: refund status after duplicate CLOSED = %s, want FAILED", got)
		}
	})

	t.Run("duplicate fail refund", func(t *testing.T) {
		f, refund, now := RFGNewRequestedNormalRefund(t)
		RFGStartNormalRefund(t, f, refund, now)
		if err := f.st.FailRefund(refund.ID, "RFG 退款失败", now.Add(3*time.Minute)); err != nil {
			t.Fatalf("RFG: first FailRefund() error = %v", err)
		}
		if err := f.st.FailRefund(refund.ID, "RFG 退款失败", now.Add(4*time.Minute)); err != nil {
			t.Fatalf("RFG: duplicate FailRefund() error = %v, want nil", err)
		}
		if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != refund.OrderID {
			t.Fatalf("RFG: task after duplicate FailRefund = status=%s order=%s, want BOOKED/%s", status, orderID, refund.OrderID)
		}
		if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderPaid {
			t.Fatalf("RFG: order after duplicate FailRefund = %s, want PAID", got.Status)
		}
	})
}

func TestRFGStartRefundNonLateStateMismatchConflictsAndRollsBack(t *testing.T) {
	f, refund, now := RFGNewRequestedNormalRefund(t)
	// Non-late refunds must only mutate the task still bound to the refunded
	// order. Simulate the rebound state directly: tasks.order_id has no FK and is
	// only rebound by store flows that require PENDING_PAYMENT, which cannot
	// coexist with a PAID order through the public API.
	if _, err := f.st.db.Exec(`UPDATE tasks SET order_id = 'rfg-stale-order-ref' WHERE id = ?`, f.task.ID); err != nil {
		t.Fatalf("RFG: stage stale task binding: %v", err)
	}
	_, _, err := f.st.StartRefund(refund.ID, "rfg-admin", now.Add(2*time.Minute))
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "STATE_CONFLICT" {
		t.Fatalf("RFG: StartRefund(mismatched task order) error = %v, want STATE_CONFLICT", err)
	}
	if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundRequested {
		t.Fatalf("RFG: refund status after conflict = %s, want REQUESTED (rolled back)", got)
	}
	if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderPaid {
		t.Fatalf("RFG: order status after conflict = %s, want PAID (rolled back)", got.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != "rfg-stale-order-ref" {
		t.Fatalf("RFG: task after conflict = status=%s order=%s, want BOOKED/rfg-stale-order-ref (rolled back)", status, orderID)
	}
}

// RFG tests for the FailRefund terminal-state guard: once a refund is terminal
// (SUCCESS / REJECTED) a later failure report (e.g. ApproveRefund calling
// FailRefund after CreateRefund 4xx) must conflict and must not revert the
// order/task back to PAID/BOOKED.

func RFGAssertFailRefundConflict(t *testing.T, err error) {
	t.Helper()
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "STATE_CONFLICT" {
		t.Fatalf("RFG: FailRefund() error = %v, want STATE_CONFLICT", err)
	}
	if appErr.Message != "退款已完成，无法标记失败" {
		t.Fatalf("RFG: FailRefund() message = %q, want %q", appErr.Message, "退款已完成，无法标记失败")
	}
}

func TestRFGFailRefundAfterSuccessIsRejected(t *testing.T) {
	f, refund, now := RFGNewRequestedNormalRefund(t)
	RFGStartNormalRefund(t, f, refund, now)
	if _, err := f.st.ApplyRefundResult(refund.ID, "rfg-wx-refund-terminal-success",
		domain.RefundSucceeded, refund.AmountFen, now, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("RFG: ApplyRefundResult(SUCCESS) error = %v", err)
	}
	if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != 0 {
		t.Fatalf("RFG: student slots after refund success = %d, want 0", got)
	}

	RFGAssertFailRefundConflict(t, f.st.FailRefund(refund.ID, "RFG 迟到的退款失败", now.Add(4*time.Minute)))

	if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundSucceeded {
		t.Fatalf("RFG: refund status after rejected FailRefund = %s, want SUCCESS", got)
	}
	if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderRefunded {
		t.Fatalf("RFG: order status after rejected FailRefund = %s, want REFUNDED", got.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskCancelled || orderID != refund.OrderID {
		t.Fatalf("RFG: task after rejected FailRefund = status=%s order=%s, want CANCELLED/%s", status, orderID, refund.OrderID)
	}
	if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != 0 {
		t.Fatalf("RFG: student slots after rejected FailRefund = %d, want 0 (never re-reserved)", got)
	}
}

func TestRFGFailRefundAfterRejectIsRejected(t *testing.T) {
	f, refund, now := RFGNewRequestedNormalRefund(t)
	slotsBefore := RFGOrderSlotCount(t, f.st, refund.OrderID)
	if err := f.st.RejectRefund(refund.ID, "rfg-admin", now.Add(time.Minute)); err != nil {
		t.Fatalf("RFG: RejectRefund() error = %v", err)
	}
	if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundRejected {
		t.Fatalf("RFG: refund status after reject = %s, want REJECTED", got)
	}

	RFGAssertFailRefundConflict(t, f.st.FailRefund(refund.ID, "RFG 退款失败", now.Add(2*time.Minute)))

	if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundRejected {
		t.Fatalf("RFG: refund status after rejected FailRefund = %s, want REJECTED", got)
	}
	if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderPaid {
		t.Fatalf("RFG: order status after rejected FailRefund = %s, want PAID (unchanged)", got.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != refund.OrderID {
		t.Fatalf("RFG: task after rejected FailRefund = status=%s order=%s, want BOOKED/%s (unchanged)", status, orderID, refund.OrderID)
	}
	if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != slotsBefore {
		t.Fatalf("RFG: student slots after rejected FailRefund = %d, want %d (unchanged)", got, slotsBefore)
	}
}

func TestRFGFailRefundDuplicateIsIdempotent(t *testing.T) {
	f, refund, now := RFGNewRequestedNormalRefund(t)
	RFGStartNormalRefund(t, f, refund, now)
	if err := f.st.FailRefund(refund.ID, "RFG 退款失败", now.Add(3*time.Minute)); err != nil {
		t.Fatalf("RFG: first FailRefund() error = %v", err)
	}
	if err := f.st.FailRefund(refund.ID, "RFG 退款失败", now.Add(4*time.Minute)); err != nil {
		t.Fatalf("RFG: duplicate FailRefund() error = %v, want nil", err)
	}
	if got := RFGRefundView(t, f.st, refund.ID).Status; got != domain.RefundFailed {
		t.Fatalf("RFG: refund status after duplicate FailRefund = %s, want FAILED", got)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskBooked || orderID != refund.OrderID {
		t.Fatalf("RFG: task after duplicate FailRefund = status=%s order=%s, want BOOKED/%s", status, orderID, refund.OrderID)
	}
	if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderPaid {
		t.Fatalf("RFG: order status after duplicate FailRefund = %s, want PAID", got.Status)
	}
}

func TestRFGStartRefundNonLateHappyPath(t *testing.T) {
	f, refund, now := RFGNewRequestedNormalRefund(t)
	slotsBefore := RFGOrderSlotCount(t, f.st, refund.OrderID)
	started, outTradeNo, err := f.st.StartRefund(refund.ID, "rfg-admin", now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("RFG: StartRefund(non-late) error = %v", err)
	}
	if started.Status != domain.RefundProcessing {
		t.Fatalf("RFG: started refund status = %s, want PROCESSING", started.Status)
	}
	if outTradeNo == "" {
		t.Fatal("RFG: StartRefund() returned empty out_trade_no")
	}
	if got := RFGOrderView(t, f.st, f.owner.ID, refund.OrderID); got.Status != domain.OrderRefunding {
		t.Fatalf("RFG: order status after StartRefund = %s, want REFUNDING", got.Status)
	}
	if status, orderID := RFGTaskRow(t, f.st, f.task.ID); status != domain.TaskRefunding || orderID != refund.OrderID {
		t.Fatalf("RFG: task after StartRefund = status=%s order=%s, want REFUNDING/%s", status, orderID, refund.OrderID)
	}
	if got := RFGOrderSlotCount(t, f.st, refund.OrderID); got != slotsBefore {
		t.Fatalf("RFG: student slots after StartRefund = %d, want %d (released only on success)", got, slotsBefore)
	}
}

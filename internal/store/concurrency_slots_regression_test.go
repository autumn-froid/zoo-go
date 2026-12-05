package store

// Regression tests for the two confirmed concurrency/order-state defects:
//
//  1. nested s.db access while a *sql.Tx holds the single pooled connection
//     (permanent deadlock on idempotent retries / moderation races);
//  2. student_slots rebuild + SubmitBid pre-check treating superseded REFUNDING
//     (PAID_LATE) orders as live, which crashed startup and false-blocked bids.
//
// All identifiers are prefixed with CSG to avoid collisions with sibling test
// files in the same package. Every retry call is timeout-guarded so a regression
// fails the suite instead of hanging it.

import (
	"bytes"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/moderation"
)

// csgAwait runs fn in a goroutine and fails the test (rather than hanging it)
// when fn does not return within the 5s guard. A hung call is the signature of
// nested s.db access while a transaction still owns the only pool connection.
func csgAwait[T any](t *testing.T, label string, fn func() (T, error)) (T, error) {
	t.Helper()
	type csgAwaitResult struct {
		value T
		err   error
	}
	done := make(chan csgAwaitResult, 1)
	go func() {
		value, err := fn()
		done <- csgAwaitResult{value: value, err: err}
	}()
	select {
	case result := <-done:
		return result.value, result.err
	case <-time.After(5 * time.Second):
		var zero T
		t.Fatalf("%s did not return within 5s: nested s.db access inside an open transaction deadlocked the single-connection pool", label)
		return zero, nil
	}
}

// csgStoreAt opens a store at a fixed path and registers best-effort cleanup.
// Tests may close it explicitly and reopen the same path.
func csgStoreAt(t *testing.T, path string) *Store {
	t.Helper()
	st, err := New(path)
	if err != nil {
		t.Fatalf("New(%q) error = %v", path, err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func csgClose(t *testing.T, st *Store) {
	t.Helper()
	if err := st.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

// csgSlotCounts returns order_id -> reserved student_slots row count.
func csgSlotCounts(t *testing.T, st *Store, studentID string) map[string]int {
	t.Helper()
	rows, err := st.db.Query(`
		SELECT order_id, COUNT(*) FROM student_slots WHERE student_id = ? GROUP BY order_id
	`, studentID)
	if err != nil {
		t.Fatalf("query student_slots: %v", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var orderID string
		var count int
		if err := rows.Scan(&orderID, &count); err != nil {
			t.Fatalf("scan student_slots: %v", err)
		}
		counts[orderID] = count
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate student_slots: %v", err)
	}
	return counts
}

func csgRequireSlotCounts(t *testing.T, st *Store, studentID string, want map[string]int) {
	t.Helper()
	got := csgSlotCounts(t, st, studentID)
	if len(got) != len(want) {
		t.Fatalf("student_slots reservations = %v, want %v", got, want)
	}
	for orderID, count := range want {
		if got[orderID] != count {
			t.Fatalf("student_slots reservations = %v, want %v", got, want)
		}
	}
}

func csgRequireConflict(t *testing.T, err error) {
	t.Helper()
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "STATE_CONFLICT" {
		t.Fatalf("error = %v, want STATE_CONFLICT AppError", err)
	}
}

// csgCreatePaidOrder drives a fresh owner/student/task to PAID + BOOKED and
// returns the student id and order id.
func csgCreatePaidOrder(t *testing.T, st *Store) (studentID, orderID string) {
	t.Helper()
	owner := createWeChatTestUser(t, st, "主人CSGpaid")
	student := createVerifiedStudent(t, st, "学生CSGpaid")
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bidView, err := st.SubmitBid(task.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid() error = %v", err)
	}
	awarded, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidView.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	attempt, err := st.PreparePayment(awarded.OrderID, owner.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	paid, late, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-csg-paid-" + awarded.OrderID,
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: now,
	}, now)
	if err != nil {
		t.Fatalf("ApplyPaymentNotice() error = %v", err)
	}
	if late || paid.Status != domain.TaskBooked || paid.Order == nil || paid.Order.Status != domain.OrderPaid {
		t.Fatalf("paid order state = %+v, late=%v", paid, late)
	}
	return student.ID, awarded.OrderID
}

// csgBuildSupersededLatePaid reproduces the restart-crash state:
// award O1 -> expire O1 -> re-award O2 -> late payment callback for O1.
// O1 ends REFUNDING/PAID_LATE while tasks.order_id points at O2, and O2 ends
// UNPAID (or PAID + task BOOKED when payNewOrder is true).
func csgBuildSupersededLatePaid(t *testing.T, st *Store, payNewOrder bool) (studentID, oldOrderID, newOrderID string) {
	t.Helper()
	owner := createWeChatTestUser(t, st, "主人CSGlate")
	student := createVerifiedStudent(t, st, "学生CSGlate")
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bidView, err := st.SubmitBid(task.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid() error = %v", err)
	}
	first, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidView.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("first AwardTask() error = %v", err)
	}
	attempt, err := st.PreparePayment(first.OrderID, owner.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	expireAt := first.PayDeadlineAt.Add(time.Second)
	expired, err := st.ExpirePendingPayment(first.OrderID, expireAt)
	if err != nil || !expired {
		t.Fatalf("ExpirePendingPayment() expired=%v err=%v", expired, err)
	}
	second, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidView.MyBid.ID}, expireAt)
	if err != nil {
		t.Fatalf("second AwardTask() error = %v", err)
	}
	lateAt := expireAt.Add(time.Minute)
	view, late, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-csg-late-" + first.OrderID,
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: lateAt,
	}, lateAt)
	if err != nil {
		t.Fatalf("ApplyPaymentNotice(old) error = %v", err)
	}
	if !late || view.Order == nil || view.Order.Status != domain.OrderRefunding {
		t.Fatalf("old order late payment state = %+v, late=%v", view, late)
	}
	if payNewOrder {
		secondAttempt, err := st.PreparePayment(second.OrderID, owner.ID, expireAt.Add(2*time.Minute))
		if err != nil {
			t.Fatalf("PreparePayment(new) error = %v", err)
		}
		paid, late, err := st.ApplyPaymentNotice(domain.PaymentNotice{
			OutTradeNo: secondAttempt.OutTradeNo, TransactionID: "wx-csg-new-" + second.OrderID,
			TradeState: "SUCCESS", AmountFen: secondAttempt.AmountFen, SuccessAt: expireAt.Add(2 * time.Minute),
		}, expireAt.Add(2*time.Minute))
		if err != nil || late || paid.Status != domain.TaskBooked {
			t.Fatalf("new order payment state = %+v, late=%v err=%v", paid, late, err)
		}
	}
	return student.ID, first.OrderID, second.OrderID
}

// csgBuildCurrentLatePaidOrder reproduces a current (task.order_id == order)
// PAID_LATE REFUNDING order: award -> pay attempt -> late callback.
func csgBuildCurrentLatePaidOrder(t *testing.T, st *Store) (studentID, orderID string) {
	t.Helper()
	owner := createWeChatTestUser(t, st, "主人CSGcurrent")
	student := createVerifiedStudent(t, st, "学生CSGcurrent")
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bidView, err := st.SubmitBid(task.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid() error = %v", err)
	}
	awarded, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidView.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	attempt, err := st.PreparePayment(awarded.OrderID, owner.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	lateAt := awarded.PayDeadlineAt.Add(time.Minute)
	view, late, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-csg-current-" + awarded.OrderID,
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: lateAt,
	}, lateAt)
	if err != nil {
		t.Fatalf("ApplyPaymentNotice(current late) error = %v", err)
	}
	if !late || view.Status != domain.TaskRefunding || view.Order == nil || view.Order.Status != domain.OrderRefunding {
		t.Fatalf("current late payment state = %+v, late=%v", view, late)
	}
	return student.ID, awarded.OrderID
}

// (a) superseded PAID_LATE REFUNDING O1 + live PAID O2 on the same student slot:
// reopening the store must not fail and only O2 may hold student_slots.
func TestCSGReopenSupersededRefundingWithPaidLiveOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csg-superseded-paid.db")
	st := csgStoreAt(t, path)
	studentID, oldOrderID, newOrderID := csgBuildSupersededLatePaid(t, st, true)

	if counts := csgSlotCounts(t, st, studentID); counts[newOrderID] == 0 {
		t.Fatalf("before reopen new order has no slots: %v", counts)
	}
	var oldStatus string
	if err := st.db.QueryRow(`SELECT status FROM orders WHERE id = ?`, oldOrderID).Scan(&oldStatus); err != nil {
		t.Fatalf("load old order: %v", err)
	}
	if oldStatus != domain.OrderRefunding {
		t.Fatalf("old order status = %s, want REFUNDING", oldStatus)
	}
	csgClose(t, st)

	reopened := csgStoreAt(t, path)
	csgRequireSlotCounts(t, reopened, studentID, map[string]int{newOrderID: 2})
}

// (b) same superseded PAID_LATE state but the re-awarded O2 is still UNPAID
// (the exact end state of TestLatePaymentForOldOrderDoesNotConflictWithNewAward):
// reopening must succeed and only O2 may hold student_slots.
func TestCSGReopenSupersededRefundingWithUnpaidLiveOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csg-superseded-unpaid.db")
	st := csgStoreAt(t, path)
	studentID, oldOrderID, newOrderID := csgBuildSupersededLatePaid(t, st, false)

	csgClose(t, st)

	reopened := csgStoreAt(t, path)
	csgRequireSlotCounts(t, reopened, studentID, map[string]int{newOrderID: 2})
	var oldStatus string
	if err := reopened.db.QueryRow(`SELECT status FROM orders WHERE id = ?`, oldOrderID).Scan(&oldStatus); err != nil {
		t.Fatalf("load old order: %v", err)
	}
	if oldStatus != domain.OrderRefunding {
		t.Fatalf("old order status = %s, want REFUNDING", oldStatus)
	}
}

// (c) a REFUNDING order that is still the task's current order (task.order_id ==
// order) must keep its student_slots reservation across a rebuild.
func TestCSGReopenCurrentRefundingKeepsSlot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csg-current-refunding.db")
	st := csgStoreAt(t, path)
	studentID, orderID := csgBuildCurrentLatePaidOrder(t, st)

	csgClose(t, st)

	reopened := csgStoreAt(t, path)
	csgRequireSlotCounts(t, reopened, studentID, map[string]int{orderID: 2})
}

// (d1) SubmitBid must ignore a superseded REFUNDING order that no longer belongs
// to the task (pre-fix this falsely returned a same-slot conflict).
func TestCSGSubmitBidIgnoresSupersededRefundingOrder(t *testing.T) {
	st := newTestStore(t)
	owner := createWeChatTestUser(t, st, "主人CSGbid")
	student := createVerifiedStudent(t, st, "学生CSGbid")
	pet := createTestPet(t, st, owner.ID)
	oldTask := publishTestTask(t, st, owner.ID, pet.ID)
	newTask := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bidView, err := st.SubmitBid(oldTask.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid(old task) error = %v", err)
	}
	first, err := st.AwardTask(oldTask.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidView.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	attempt, err := st.PreparePayment(first.OrderID, owner.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	expireAt := first.PayDeadlineAt.Add(time.Second)
	expired, err := st.ExpirePendingPayment(first.OrderID, expireAt)
	if err != nil || !expired {
		t.Fatalf("ExpirePendingPayment() expired=%v err=%v", expired, err)
	}
	lateAt := expireAt.Add(time.Minute)
	if _, late, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-csg-false-block-" + first.OrderID,
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: lateAt,
	}, lateAt); err != nil || !late {
		t.Fatalf("late payment for superseded order: late=%v err=%v", late, err)
	}
	var taskOrderID, oldStatus string
	if err := st.db.QueryRow(`SELECT order_id FROM tasks WHERE id = ?`, oldTask.ID).Scan(&taskOrderID); err != nil {
		t.Fatalf("load old task: %v", err)
	}
	if err := st.db.QueryRow(`SELECT status FROM orders WHERE id = ?`, first.OrderID).Scan(&oldStatus); err != nil {
		t.Fatalf("load superseded order: %v", err)
	}
	if taskOrderID != "" || oldStatus != domain.OrderRefunding {
		t.Fatalf("superseded state = task.order_id %q order.status %q", taskOrderID, oldStatus)
	}

	if _, err := st.SubmitBid(newTask.ID, testBidRequest(student.ID, 4500), expireAt.Add(2*time.Minute)); err != nil {
		t.Fatalf("SubmitBid() false-blocked by superseded REFUNDING order: %v", err)
	}
}

// (d2) a genuinely current REFUNDING order (task.order_id == order) covering the
// same slot must still block bidding.
func TestCSGSubmitBidBlocksCurrentRefundingOrder(t *testing.T) {
	st := newTestStore(t)
	owner := createWeChatTestUser(t, st, "主人CSGblock")
	student := createVerifiedStudent(t, st, "学生CSGblock")
	pet := createTestPet(t, st, owner.ID)
	oldTask := publishTestTask(t, st, owner.ID, pet.ID)
	newTask := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bidView, err := st.SubmitBid(oldTask.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid(old task) error = %v", err)
	}
	awarded, err := st.AwardTask(oldTask.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidView.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	attempt, err := st.PreparePayment(awarded.OrderID, owner.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	lateAt := awarded.PayDeadlineAt.Add(time.Minute)
	if _, late, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-csg-block-" + awarded.OrderID,
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: lateAt,
	}, lateAt); err != nil || !late {
		t.Fatalf("current late payment: late=%v err=%v", late, err)
	}
	var taskOrderID string
	if err := st.db.QueryRow(`SELECT order_id FROM tasks WHERE id = ?`, oldTask.ID).Scan(&taskOrderID); err != nil {
		t.Fatalf("load old task: %v", err)
	}
	if taskOrderID != awarded.OrderID {
		t.Fatalf("task.order_id = %q, want current REFUNDING order %q", taskOrderID, awarded.OrderID)
	}

	_, err = st.SubmitBid(newTask.ID, testBidRequest(student.ID, 4500), lateAt.Add(time.Minute))
	csgRequireConflict(t, err)
}

// (e) duplicate live-order reservations injected with raw SQL must not abort
// startup: the rebuild cleans up the skipped order's rows, logs the live-vs-live
// invariant violation at ERROR level and keeps the API available.
func TestCSGLiveLiveReservationConflictRebuildLogsErrorAndContinues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csg-duplicate-live.db")
	st := csgStoreAt(t, path)
	owner := createWeChatTestUser(t, st, "主人CSGdup")
	student := createVerifiedStudent(t, st, "学生CSGdup")
	pet := createTestPet(t, st, owner.ID)
	taskA := publishTestTask(t, st, owner.ID, pet.ID)
	taskB := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bidA, err := st.SubmitBid(taskA.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid(A) error = %v", err)
	}
	first, err := st.AwardTask(taskA.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidA.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask(A) error = %v", err)
	}
	if _, err := st.PreparePayment(first.OrderID, owner.ID, now); err != nil {
		t.Fatalf("PreparePayment(A) error = %v", err)
	}
	expireAt := first.PayDeadlineAt.Add(time.Second)
	if expired, err := st.ExpirePendingPayment(first.OrderID, expireAt); err != nil || !expired {
		t.Fatalf("ExpirePendingPayment() expired=%v err=%v", expired, err)
	}
	bidB, err := st.SubmitBid(taskB.ID, testBidRequest(student.ID, 4500), expireAt)
	if err != nil {
		t.Fatalf("SubmitBid(B) error = %v", err)
	}
	second, err := st.AwardTask(taskB.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidB.MyBid.ID}, expireAt)
	if err != nil {
		t.Fatalf("AwardTask(B) error = %v", err)
	}
	// Inject the duplicate: resurrect the expired order as a live order. The
	// unique active-task index only covers per-task actives, so two live orders
	// for the same student/slot can exist in corrupt data. Both orders are the
	// current order of their task, so this is the live/live invariant violation.
	if _, err := st.db.Exec(`UPDATE orders SET status = 'UNPAID' WHERE id = ?`, first.OrderID); err != nil {
		t.Fatalf("inject duplicate live order: %v", err)
	}

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previousLogger)

	csgClose(t, st)
	reopened := csgStoreAt(t, path)

	captured := logs.String()
	if !strings.Contains(captured, "level=ERROR") {
		t.Fatalf("reopen did not log the live/live conflict at ERROR level, logs = %q", captured)
	}
	if !strings.Contains(captured, "live/live slot conflict") {
		t.Fatalf("reopen did not classify live/live conflict, logs = %q", captured)
	}
	if !strings.Contains(captured, second.OrderID) {
		t.Fatalf("error does not identify skipped order %s, logs = %q", second.OrderID, captured)
	}
	var skippedRows int
	if err := reopened.db.QueryRow(`SELECT COUNT(*) FROM student_slots WHERE order_id = ?`, second.OrderID).Scan(&skippedRows); err != nil {
		t.Fatalf("count skipped order slots: %v", err)
	}
	if skippedRows != 0 {
		t.Fatalf("skipped order left %d student_slots rows, want 0", skippedRows)
	}
	// The older live order wins deterministically (created_at ordering).
	csgRequireSlotCounts(t, reopened, student.ID, map[string]int{first.OrderID: 2})
}

// (e) one-sided partial overlap: order B's reservation covers
// [01:00, 01:30, 02:00] while a live order A already holds only 02:00, so B's
// first two inserts succeed and the last one conflicts. The skipped order must
// not leave those partial rows behind.
func TestCSGPartialOverlapRebuildCleansUpSkippedOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csg-partial-overlap.db")
	st := csgStoreAt(t, path)
	owner := createWeChatTestUser(t, st, "主人CSGoverlap")
	student := createVerifiedStudent(t, st, "学生CSGoverlap")
	pet := createTestPet(t, st, owner.ID)
	taskHeld := publishTestTask(t, st, owner.ID, pet.ID)
	taskPartial := publishTestTask(t, st, owner.ID, pet.ID)
	// Rebase both tasks on the same future day: the held live order reserves only
	// 02:00, the partial order's range covers 01:00, 01:30 and 02:00.
	day := time.Now().AddDate(0, 0, 2)
	midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	execRaw := func(query string, args ...any) {
		t.Helper()
		if _, err := st.db.Exec(query, args...); err != nil {
			t.Fatalf("raw exec %q: %v", query, err)
		}
	}
	execRaw(`UPDATE tasks SET start_at = ?, time_window = ? WHERE id = ?`,
		timestamp(midnight.Add(2*time.Hour)), "02:00-02:30", taskHeld.ID)
	execRaw(`UPDATE tasks SET start_at = ?, time_window = ? WHERE id = ?`,
		timestamp(midnight.Add(time.Hour)), "01:00-02:30", taskPartial.ID)
	now := time.Now()
	bid, err := st.SubmitBid(taskHeld.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid(held) error = %v", err)
	}
	held, err := st.AwardTask(taskHeld.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bid.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask(held) error = %v", err)
	}
	// Inject the partial-overlap order as taskPartial's current REFUNDING order:
	// live-first ordering inserts the held order (CASE 0) before it (CASE 1), so
	// its 01:00/01:30 inserts succeed before it hits the held 02:00 slot.
	partialOrderID := "order_csg_partial_" + taskPartial.ID
	execRaw(`
		INSERT INTO orders(id, task_id, bid_id, owner_id, student_id, amount_fen, fee_fen, student_fen,
		                   status, created_at)
		VALUES(?, ?, 'bid_csg_partial', ?, ?, 4500, 450, 4050, 'REFUNDING', ?)
	`, partialOrderID, taskPartial.ID, owner.ID, student.ID, timestamp(now.Add(time.Minute)))
	execRaw(`UPDATE tasks SET status = 'REFUNDING', order_id = ? WHERE id = ?`, partialOrderID, taskPartial.ID)

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previousLogger)

	csgClose(t, st)
	reopened := csgStoreAt(t, path)

	captured := logs.String()
	if !strings.Contains(captured, "level=ERROR") || !strings.Contains(captured, partialOrderID) {
		t.Fatalf("reopen did not log the live/live conflict with order id, logs = %q", captured)
	}
	if !strings.Contains(captured, "slot_at=") || !strings.Contains(captured, "slot_order_id=") {
		t.Fatalf("conflict log lacks slot context, logs = %q", captured)
	}
	var partialRows int
	if err := reopened.db.QueryRow(`SELECT COUNT(*) FROM student_slots WHERE order_id = ?`, partialOrderID).Scan(&partialRows); err != nil {
		t.Fatalf("count partial order slots: %v", err)
	}
	if partialRows != 0 {
		t.Fatalf("partially-overlapping skipped order left %d student_slots rows, want 0", partialRows)
	}
	// The held order's reservation is intact and untouched.
	csgRequireSlotCounts(t, reopened, student.ID, map[string]int{held.OrderID: 1})
}

// (e) a live-status order that is no longer its task's current order
// (task_order_id != order_id) conflicts with a genuine live order: classified as
// stale/superseded, warned, cleaned up and skipped (startup stays available).
func TestCSGStaleReservationConflictRebuildLogsWarnAndSkips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csg-stale-conflict.db")
	st := csgStoreAt(t, path)
	owner := createWeChatTestUser(t, st, "主人CSGstale")
	student := createVerifiedStudent(t, st, "学生CSGstale")
	pet := createTestPet(t, st, owner.ID)
	taskHeld := publishTestTask(t, st, owner.ID, pet.ID)
	taskStale := publishTestTask(t, st, owner.ID, pet.ID)
	now := time.Now()
	bid, err := st.SubmitBid(taskHeld.ID, testBidRequest(student.ID, 4500), now)
	if err != nil {
		t.Fatalf("SubmitBid(held) error = %v", err)
	}
	held, err := st.AwardTask(taskHeld.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bid.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask(held) error = %v", err)
	}
	// Inject a live-status order that taskStale no longer points at (the task is
	// still BIDDING with order_id = ''), created after the held order so it
	// conflicts on the very first slot.
	staleOrderID := "order_csg_staleconflict_" + taskStale.ID
	if _, err := st.db.Exec(`
		INSERT INTO orders(id, task_id, bid_id, owner_id, student_id, amount_fen, fee_fen, student_fen,
		                   status, created_at)
		VALUES(?, ?, 'bid_csg_staleconflict', ?, ?, 4500, 450, 4050, 'UNPAID', ?)
	`, staleOrderID, taskStale.ID, owner.ID, student.ID, timestamp(now.Add(time.Minute))); err != nil {
		t.Fatalf("inject stale order: %v", err)
	}

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previousLogger)

	csgClose(t, st)
	reopened := csgStoreAt(t, path)

	captured := logs.String()
	if !strings.Contains(captured, "level=WARN") || !strings.Contains(captured, "superseded conflicting reservation") {
		t.Fatalf("reopen did not warn about the superseded conflict, logs = %q", captured)
	}
	if strings.Contains(captured, "level=ERROR") {
		t.Fatalf("stale conflict was misclassified as live/live, logs = %q", captured)
	}
	var staleRows int
	if err := reopened.db.QueryRow(`SELECT COUNT(*) FROM student_slots WHERE order_id = ?`, staleOrderID).Scan(&staleRows); err != nil {
		t.Fatalf("count stale order slots: %v", err)
	}
	if staleRows != 0 {
		t.Fatalf("skipped stale order left %d student_slots rows, want 0", staleRows)
	}
	csgRequireSlotCounts(t, reopened, student.ID, map[string]int{held.OrderID: 2})
}

// csgOrderTaskState loads (tasks.order_id, tasks.status) for the task owning
// orderID.
func csgOrderTaskState(t *testing.T, st *Store, orderID string) (taskID, taskOrderID, taskStatus string) {
	t.Helper()
	if err := st.db.QueryRow(`SELECT task_id FROM orders WHERE id = ?`, orderID).Scan(&taskID); err != nil {
		t.Fatalf("load order %s: %v", orderID, err)
	}
	if err := st.db.QueryRow(`SELECT order_id, status FROM tasks WHERE id = ?`, taskID).Scan(&taskOrderID, &taskStatus); err != nil {
		t.Fatalf("load task %s: %v", taskID, err)
	}
	return taskID, taskOrderID, taskStatus
}

// csgOrderStatus loads an order status.
func csgOrderStatus(t *testing.T, st *Store, orderID string) string {
	t.Helper()
	var status string
	if err := st.db.QueryRow(`SELECT status FROM orders WHERE id = ?`, orderID).Scan(&status); err != nil {
		t.Fatalf("load order %s status: %v", orderID, err)
	}
	return status
}

// csgExecRaw runs a raw SQL statement against the test store.
func csgExecRaw(t *testing.T, st *Store, query string, args ...any) {
	t.Helper()
	if _, err := st.db.Exec(query, args...); err != nil {
		t.Fatalf("raw exec %q: %v", query, err)
	}
}

// (Finding 2) a normal-path CheckIn must fail with STATE_CONFLICT and leave no
// partial state when tasks.order_id no longer points at the checked-in order.
func TestCSGCheckInConflictWhenTaskRebound(t *testing.T) {
	st := newTestStore(t)
	studentID, orderID := csgCreatePaidOrder(t, st)
	taskID, _, _ := csgOrderTaskState(t, st, orderID)
	const reboundOrderID = "order_csg_rebound"
	csgExecRaw(t, st, `UPDATE tasks SET order_id = ? WHERE id = ?`, reboundOrderID, taskID)

	_, err := st.CheckIn(orderID, studentID, time.Now())
	csgRequireConflict(t, err)
	// The orders UPDATE is rolled back together with the failed task UPDATE.
	if got := csgOrderStatus(t, st, orderID); got != domain.OrderPaid {
		t.Fatalf("order status after conflicting CheckIn = %s, want PAID", got)
	}
	_, gotOrderID, gotTaskStatus := csgOrderTaskState(t, st, orderID)
	if gotOrderID != reboundOrderID || gotTaskStatus != domain.TaskBooked {
		t.Fatalf("task state after conflicting CheckIn = order_id %q status %q", gotOrderID, gotTaskStatus)
	}
}

// (Finding 2) Complete and Confirm normal paths must apply the same
// both-or-neither RowsAffected guard when tasks.order_id no longer points at the
// order, leaving neither mutation committed.
func TestCSGCompleteConfirmConflictWhenTaskRebound(t *testing.T) {
	st := newTestStore(t)
	studentID, orderID := csgCreatePaidOrder(t, st)
	taskID, _, _ := csgOrderTaskState(t, st, orderID)
	var ownerID string
	if err := st.db.QueryRow(`SELECT owner_id FROM orders WHERE id = ?`, orderID).Scan(&ownerID); err != nil {
		t.Fatalf("load owner: %v", err)
	}
	const reboundOrderID = "order_csg_rebound"
	csgExecRaw(t, st, `UPDATE tasks SET order_id = ? WHERE id = ?`, reboundOrderID, taskID)
	now := time.Now()

	// Complete: order IN_SERVICE, task BOOKED, task rebound to another order.
	csgExecRaw(t, st, `UPDATE orders SET status = 'IN_SERVICE', check_in_at = ? WHERE id = ?`, timestamp(now), orderID)
	for _, name := range []string{"csg-guard-one.jpg", "csg-guard-two.jpg"} {
		if err := st.RecordUpload(studentID, name, name, "image/jpeg", 128, now); err != nil {
			t.Fatalf("RecordUpload(%s) error = %v", name, err)
		}
	}
	_, err := st.Complete(orderID, domain.CompleteRequest{
		StudentID: studentID, Photos: []string{"/uploads/csg-guard-one.jpg", "/uploads/csg-guard-two.jpg"},
	}, now)
	csgRequireConflict(t, err)
	if got := csgOrderStatus(t, st, orderID); got != domain.OrderInService {
		t.Fatalf("order status after conflicting Complete = %s, want IN_SERVICE", got)
	}
	_, gotOrderID, gotTaskStatus := csgOrderTaskState(t, st, orderID)
	if gotOrderID != reboundOrderID || gotTaskStatus != domain.TaskBooked {
		t.Fatalf("task state after conflicting Complete = order_id %q status %q", gotOrderID, gotTaskStatus)
	}

	// Confirm: order PENDING_CONFIRM, task BOOKED, task rebound to another order.
	csgExecRaw(t, st, `UPDATE orders SET status = 'PENDING_CONFIRM' WHERE id = ?`, orderID)
	_, err = st.Confirm(orderID, ownerID, now)
	csgRequireConflict(t, err)
	if got := csgOrderStatus(t, st, orderID); got != domain.OrderPendingConfirm {
		t.Fatalf("order status after conflicting Confirm = %s, want PENDING_CONFIRM", got)
	}
	_, gotOrderID, gotTaskStatus = csgOrderTaskState(t, st, orderID)
	if gotOrderID != reboundOrderID || gotTaskStatus != domain.TaskBooked {
		t.Fatalf("task state after conflicting Confirm = order_id %q status %q", gotOrderID, gotTaskStatus)
	}
}

// (f) CheckIn retry on an IN_SERVICE order must return the idempotent view
// instead of deadlocking.
func TestCSGCheckInRetryDoesNotDeadlock(t *testing.T) {
	st := newTestStore(t)
	studentID, orderID := csgCreatePaidOrder(t, st)
	now := time.Now()
	if _, err := st.CheckIn(orderID, studentID, now); err != nil {
		t.Fatalf("first CheckIn() error = %v", err)
	}
	view, err := csgAwait(t, "CheckIn retry", func() (domain.TaskView, error) {
		return st.CheckIn(orderID, studentID, now.Add(time.Second))
	})
	if err != nil {
		t.Fatalf("second CheckIn() error = %v", err)
	}
	if view.Status != domain.TaskInService || view.Order == nil || view.Order.Status != domain.OrderInService {
		t.Fatalf("idempotent CheckIn view = %+v", view)
	}
	if inUse := st.db.Stats().InUse; inUse != 0 {
		t.Fatalf("db.Stats().InUse = %d after CheckIn retry, want 0", inUse)
	}
}

// (f) Complete retry on a PENDING_CONFIRM order must return the idempotent view
// instead of deadlocking.
func TestCSGCompleteRetryDoesNotDeadlock(t *testing.T) {
	st := newTestStore(t)
	studentID, orderID := csgCreatePaidOrder(t, st)
	now := time.Now()
	if _, err := st.CheckIn(orderID, studentID, now); err != nil {
		t.Fatalf("CheckIn() error = %v", err)
	}
	for _, name := range []string{"csg-one.jpg", "csg-two.jpg"} {
		if err := st.RecordUpload(studentID, name, name, "image/jpeg", 128, now); err != nil {
			t.Fatalf("RecordUpload(%s) error = %v", name, err)
		}
	}
	photos := []string{"/uploads/csg-one.jpg", "/uploads/csg-two.jpg"}
	if _, err := st.Complete(orderID, domain.CompleteRequest{StudentID: studentID, Photos: photos}, now); err != nil {
		t.Fatalf("first Complete() error = %v", err)
	}
	view, err := csgAwait(t, "Complete retry", func() (domain.TaskView, error) {
		return st.Complete(orderID, domain.CompleteRequest{StudentID: studentID, Photos: photos}, now.Add(time.Second))
	})
	if err != nil {
		t.Fatalf("second Complete() error = %v", err)
	}
	if view.Status != domain.TaskPendingConfirm || view.Order == nil || view.Order.Status != domain.OrderPendingConfirm {
		t.Fatalf("idempotent Complete view = %+v", view)
	}
	if inUse := st.db.Stats().InUse; inUse != 0 {
		t.Fatalf("db.Stats().InUse = %d after Complete retry, want 0", inUse)
	}
}

// (f) Confirm retry on a COMPLETED order must return the idempotent view instead
// of deadlocking.
func TestCSGConfirmRetryDoesNotDeadlock(t *testing.T) {
	st := newTestStore(t)
	studentID, orderID := csgCreatePaidOrder(t, st)
	now := time.Now()
	if _, err := st.CheckIn(orderID, studentID, now); err != nil {
		t.Fatalf("CheckIn() error = %v", err)
	}
	for _, name := range []string{"csg-one.jpg", "csg-two.jpg"} {
		if err := st.RecordUpload(studentID, name, name, "image/jpeg", 128, now); err != nil {
			t.Fatalf("RecordUpload(%s) error = %v", name, err)
		}
	}
	if _, err := st.Complete(orderID, domain.CompleteRequest{
		StudentID: studentID, Photos: []string{"/uploads/csg-one.jpg", "/uploads/csg-two.jpg"},
	}, now); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	// The owner of the order is needed for Confirm; load it for completeness.
	var ownerID string
	if err := st.db.QueryRow(`SELECT owner_id FROM orders WHERE id = ?`, orderID).Scan(&ownerID); err != nil {
		t.Fatalf("load order owner: %v", err)
	}
	if _, err := st.Confirm(orderID, ownerID, now); err != nil {
		t.Fatalf("first Confirm() error = %v", err)
	}
	view, err := csgAwait(t, "Confirm retry", func() (domain.TaskView, error) {
		return st.Confirm(orderID, ownerID, now.Add(time.Second))
	})
	if err != nil {
		t.Fatalf("second Confirm() error = %v", err)
	}
	if view.Status != domain.TaskCompleted || view.Order == nil || view.Order.Status != domain.OrderCompleted {
		t.Fatalf("idempotent Confirm view = %+v", view)
	}
	if inUse := st.db.Stats().InUse; inUse != 0 {
		t.Fatalf("db.Stats().InUse = %d after Confirm retry, want 0", inUse)
	}
}

type csgReviewOutcome struct {
	post        domain.CommunityPost
	needsImages bool
}

// (f) ApplyMachineTextReview on a non-PENDING post must return the post instead
// of deadlocking on communityPostByID.
func TestCSGApplyMachineTextReviewRetryDoesNotDeadlock(t *testing.T) {
	st := newTestStore(t)
	owner := createTestUser(t, st, "机审回归CSG")
	post := createMachineReviewPost(t, st, owner, "机审内容CSG")
	now := time.Now()
	rejected, _, err := st.ApplyMachineTextReview(post.ID, MachineRisky, []string{"违规内容"}, now)
	if err != nil {
		t.Fatalf("first ApplyMachineTextReview() error = %v", err)
	}
	if rejected.ModerationStatus != domain.PostRejected {
		t.Fatalf("post status = %s, want REJECTED", rejected.ModerationStatus)
	}
	outcome, err := csgAwait(t, "ApplyMachineTextReview retry", func() (csgReviewOutcome, error) {
		updated, needsImages, err := st.ApplyMachineTextReview(post.ID, MachinePass, nil, now.Add(time.Second))
		return csgReviewOutcome{post: updated, needsImages: needsImages}, err
	})
	if err != nil {
		t.Fatalf("second ApplyMachineTextReview() error = %v", err)
	}
	if outcome.post.ModerationStatus != domain.PostRejected || outcome.needsImages {
		t.Fatalf("idempotent ApplyMachineTextReview result = %+v", outcome)
	}
	if inUse := st.db.Stats().InUse; inUse != 0 {
		t.Fatalf("db.Stats().InUse = %d after ApplyMachineTextReview retry, want 0", inUse)
	}
}

// (f) MarkMachineReviewing on an APPROVED post must return the post instead of
// deadlocking on communityPostByID.
func TestCSGMarkMachineReviewingNonPendingDoesNotDeadlock(t *testing.T) {
	st := newTestStore(t)
	policy := moderation.DefaultPolicy()
	policy.AutoApproveText = true
	st.SetModerationPolicy(policy)
	owner := createTestUser(t, st, "机审回归CSG2")
	post := createMachineReviewPost(t, st, owner, "干净内容CSG")
	now := time.Now()
	approved, _, err := st.ApplyMachineTextReview(post.ID, MachinePass, nil, now)
	if err != nil {
		t.Fatalf("ApplyMachineTextReview() error = %v", err)
	}
	if approved.ModerationStatus != domain.PostApproved {
		t.Fatalf("post status = %s, want APPROVED", approved.ModerationStatus)
	}
	updated, err := csgAwait(t, "MarkMachineReviewing on approved post", func() (domain.CommunityPost, error) {
		return st.MarkMachineReviewing(post.ID, []MachineImageSubmission{
			{TraceID: "csg-trace-" + post.ID, Path: "/uploads/csg-review.jpg"},
		}, now, now.Add(30*time.Minute))
	})
	if err != nil {
		t.Fatalf("MarkMachineReviewing() error = %v", err)
	}
	if updated.ModerationStatus != domain.PostApproved {
		t.Fatalf("post status after MarkMachineReviewing = %s, want APPROVED", updated.ModerationStatus)
	}
	if inUse := st.db.Stats().InUse; inUse != 0 {
		t.Fatalf("db.Stats().InUse = %d after MarkMachineReviewing, want 0", inUse)
	}
}

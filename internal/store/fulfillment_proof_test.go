package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"zoo-go/internal/domain"
)

func TestStrictFulfillmentAntiCheatingProofChain(t *testing.T) {
	st := newTestStore(t)
	st.SetFulfillmentPolicy(true, 20*time.Minute)

	now := time.Now()
	owner := createWeChatTestUser(t, st, "严格履约主人")
	sitter := createLocatedAdultSitter(t, st, "严格履约宠护师")
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)

	bid, err := st.SubmitBid(task.ID, testBidRequest(sitter.ID, 6000), now)
	if err != nil {
		t.Fatalf("SubmitBid() error = %v", err)
	}
	awarded, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bid.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	attempt, err := st.PreparePayment(awarded.OrderID, owner.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	if _, _, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-strict-1",
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: now,
	}, now); err != nil {
		t.Fatalf("ApplyPaymentNotice() error = %v", err)
	}

	// Upload sitter proof images (arrive, process x2, leave).
	for _, f := range []string{"arrive.jpg", "proc1.jpg", "proc2.jpg", "leave.jpg"} {
		if err := st.RecordUpload(sitter.ID, f, f, "image/jpeg", 256, now); err != nil {
			t.Fatalf("RecordUpload(%s) error = %v", f, err)
		}
	}

	// 1. CheckIn without GPS must fail in strict mode.
	_, err = st.CheckInWithMeta(awarded.OrderID, sitter.ID, domain.CheckInRequest{
		ArrivePhoto: "/uploads/arrive.jpg",
	}, now)
	requireAppErrorStatus(t, err, 400)

	// 2. CheckIn > 500m away must fail with 403.
	_, err = st.CheckInWithMeta(awarded.OrderID, sitter.ID, domain.CheckInRequest{
		Latitude:    40.0200, // >2km north
		Longitude:   116.3269,
		ArrivePhoto: "/uploads/arrive.jpg",
	}, now)
	requireAppErrorStatus(t, err, 403)

	// 3. CheckIn within 500m without arrive photo must fail with 400.
	_, err = st.CheckInWithMeta(awarded.OrderID, sitter.ID, domain.CheckInRequest{
		Latitude:  39.9999,
		Longitude: 116.3270,
	}, now)
	requireAppErrorStatus(t, err, 400)

	// 4. Valid CheckIn within 500m + arrive photo succeeds.
	arrivedAt := now.Add(2 * time.Minute)
	checkedIn, err := st.CheckInWithMeta(awarded.OrderID, sitter.ID, domain.CheckInRequest{
		Latitude:    39.9999,
		Longitude:   116.3270,
		ArrivePhoto: "/uploads/arrive.jpg",
		DayIndex:    1,
	}, arrivedAt)
	if err != nil {
		t.Fatalf("CheckInWithMeta() valid error = %v", err)
	}
	if checkedIn.Fulfillment == nil {
		t.Fatalf("expected FulfillmentProof after check-in")
	}
	if checkedIn.Fulfillment.ArrivePhoto != "/uploads/arrive.jpg" {
		t.Fatalf("ArrivePhoto = %q, want /uploads/arrive.jpg", checkedIn.Fulfillment.ArrivePhoto)
	}
	if checkedIn.Fulfillment.MinDurationSeconds != 1200 {
		t.Fatalf("MinDurationSeconds = %d, want 1200 (20m)", checkedIn.Fulfillment.MinDurationSeconds)
	}
	if !checkedIn.Fulfillment.StrictVerified {
		t.Fatalf("expected StrictVerified = true")
	}

	// 5. Real-time checklist persistence during IN_SERVICE.
	afterChecklist, err := st.UpdateVisitChecklist(awarded.OrderID, sitter.ID, domain.UpdateChecklistRequest{
		DayIndex:      1,
		ChecklistDone: []string{"添粮换水", "铲屎清洁"},
	}, arrivedAt.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("UpdateVisitChecklist() error = %v", err)
	}
	if afterChecklist.Fulfillment == nil || len(afterChecklist.Fulfillment.ChecklistDone) != 2 {
		t.Fatalf("ChecklistDone = %+v, want 2 items", afterChecklist.Fulfillment)
	}

	// 6. Complete at 19m59s must be rejected (below 20m floor).
	_, err = st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID:      sitter.ID,
		Photos:         []string{"/uploads/proc1.jpg", "/uploads/proc2.jpg"},
		LeavePhoto:     "/uploads/leave.jpg",
		LeaveLatitude:  39.9999,
		LeaveLongitude: 116.3270,
	}, arrivedAt.Add(19*time.Minute+59*time.Second))
	requireAppErrorStatus(t, err, 400)
	var appErr *AppError
	if !errors.As(err, &appErr) || !strings.Contains(appErr.Message, "20 分钟") {
		t.Fatalf("unexpected short-stay error: %v", err)
	}

	// 7. Complete at 20m01s without leave GPS must fail.
	leaveAt := arrivedAt.Add(20*time.Minute + 1*time.Second)
	_, err = st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID:  sitter.ID,
		Photos:     []string{"/uploads/proc1.jpg", "/uploads/proc2.jpg"},
		LeavePhoto: "/uploads/leave.jpg",
	}, leaveAt)
	requireAppErrorStatus(t, err, 400)

	// 8. Complete at 20m01s with leave GPS > 500m must fail with 403.
	_, err = st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID:      sitter.ID,
		Photos:         []string{"/uploads/proc1.jpg", "/uploads/proc2.jpg"},
		LeavePhoto:     "/uploads/leave.jpg",
		LeaveLatitude:  40.0200,
		LeaveLongitude: 116.3270,
	}, leaveAt)
	requireAppErrorStatus(t, err, 403)

	// 9. Complete at 20m01s with valid leave GPS but missing leave photo must fail.
	_, err = st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID:      sitter.ID,
		Photos:         []string{"/uploads/proc1.jpg", "/uploads/proc2.jpg"},
		LeaveLatitude:  39.9999,
		LeaveLongitude: 116.3270,
	}, leaveAt)
	requireAppErrorStatus(t, err, 400)

	// 10. Complete at 20m01s with valid leave GPS + leave photo + 2 process photos succeeds.
	completed, err := st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID:      sitter.ID,
		Photos:         []string{"/uploads/proc1.jpg", "/uploads/proc2.jpg"},
		LeavePhoto:     "/uploads/leave.jpg",
		LeaveLatitude:  39.9999,
		LeaveLongitude: 116.3270,
		ChecklistDone:  []string{"添粮换水", "铲屎清洁", "拍照反馈"},
	}, leaveAt)
	if err != nil {
		t.Fatalf("Complete() valid error = %v", err)
	}
	if completed.Status != domain.TaskPendingConfirm {
		t.Fatalf("Status = %s, want PENDING_CONFIRM", completed.Status)
	}
	// Owner views full fulfillment proof report.
	ownerView, err := st.Order(awarded.OrderID, owner.ID, "owner")
	if err != nil {
		t.Fatalf("owner Order() error = %v", err)
	}
	if ownerView.Fulfillment == nil {
		t.Fatalf("expected ownerView.Fulfillment")
	}
	p := ownerView.Fulfillment
	if p.ArrivedAt == nil || p.LeftAt == nil {
		t.Fatalf("expected ArrivedAt and LeftAt: %+v", p)
	}
	if p.ArrivePhoto != "/uploads/arrive.jpg" || p.LeavePhoto != "/uploads/leave.jpg" {
		t.Fatalf("unexpected arrive/leave photos: %+v", p)
	}
	if p.DurationSeconds != 1201 {
		t.Fatalf("DurationSeconds = %d, want 1201", p.DurationSeconds)
	}
	if len(p.ProcessPhotos) != 2 {
		t.Fatalf("ProcessPhotos = %+v, want 2", p.ProcessPhotos)
	}
	if len(p.ChecklistDone) != 3 {
		t.Fatalf("ChecklistDone = %+v, want 3", p.ChecklistDone)
	}
	if !p.StrictVerified {
		t.Fatalf("StrictVerified = false, want true")
	}

	// 11. Walking duration rule: max(20m, 80% * walkDurationMin).
	if got := st.minServiceDurationSeconds(domain.ServiceCategoryWalking, 30); got != 1440 {
		t.Fatalf("walking 30m minDurationSeconds = %d, want 1440 (24m)", got)
	}
	if got := st.minServiceDurationSeconds(domain.ServiceCategoryFeeding, 0); got != 1200 {
		t.Fatalf("feeding minDurationSeconds = %d, want 1200 (20m)", got)
	}
}

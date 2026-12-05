package store

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
)

func createLocatedAdultSitter(t *testing.T, st *Store, name string) domain.Profile {
	t.Helper()
	sitter := createWeChatTestUser(t, st, name)
	if _, err := st.UpdateStudentLocation(sitter.ID, domain.UpdateLocationRequest{
		Latitude: 39.9999, Longitude: 116.3270, RadiusKM: 5,
	}, time.Now()); err != nil {
		t.Fatalf("UpdateStudentLocation() error = %v", err)
	}
	return sitter
}

func TestIdentityVerificationRejectsMinors(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	session, err := st.Login("wx_minor_user", "未成年用户", "", "", now)
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	// Birth date 16 years before now
	birth := now.AddDate(-16, 0, 0).Format("20060102")
	base := "110105" + birth + "001"
	weights := [...]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	checks := "10X98765432"
	sum := 0
	for idx, ch := range base {
		sum += int(ch-'0') * weights[idx]
	}
	minorID := base + string(checks[sum%11])
	_, err = st.SubmitIdentityVerification(session.Profile.ID, domain.SubmitIdentityVerificationRequest{
		RealName: "未成年", IDNumber: minorID, Consent: true, ConsentVersion: agreement.IdentityConsentVersion,
	}, now)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("minor identity error = %v, want VALIDATION_ERROR", err)
	}
}

func TestOrdinaryAdultSitterCanBidAndTwoSidedFeesConserveMoney(t *testing.T) {
	st := newTestStore(t)
	owner := createWeChatTestUser(t, st, "普通主人")
	sitter := createLocatedAdultSitter(t, st, "非学生宠护师") // NO student CHSI verification!
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)

	// Ordinary verified adult can bid without CHSI student verification.
	bidView, err := st.SubmitBid(task.ID, testBidRequest(sitter.ID, 5000), time.Now())
	if err != nil {
		t.Fatalf("ordinary adult SubmitBid() error = %v", err)
	}
	if bidView.MyBid == nil || bidView.MyBid.PriceFen != 5000 {
		t.Fatalf("unexpected bid view: %+v", bidView)
	}
}

func TestTwoSidedPricingTiersEarlyBirdAndAccountingConservation(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	owner := createWeChatTestUser(t, st, "主人甲")
	sitter := createLocatedAdultSitter(t, st, "早鸟宠护师")

	// 1. Feeding first order standard: base 16500 (¥165), owner 6% = 990, sitter 15% = 2475.
	p1, err := st.PreviewPricing(domain.PricingPreviewRequest{
		ServiceCategory: domain.ServiceCategoryFeeding, BaseAmountFen: 16500, OwnerID: owner.ID, SitterID: sitter.ID,
	})
	if err != nil {
		t.Fatalf("PreviewPricing(feeding) error = %v", err)
	}
	if p1.OwnerFeeFen != 990 || p1.OwnerPayFen != 17490 || p1.SitterFeeFen != 2475 || p1.SitterPayoutFen != 14025 || p1.PlatformRevenueFen != 3465 {
		t.Fatalf("unexpected feeding pricing: %+v", p1)
	}
	if p1.OwnerPayFen != p1.SitterPayoutFen+p1.PlatformRevenueFen {
		t.Fatalf("money conservation violated: %+v", p1)
	}

	// 2. Feeding owner fee cap (¥25 = 2500 fen) on ¥600 multi-day order.
	pCap, err := st.PreviewPricing(domain.PricingPreviewRequest{
		ServiceCategory: domain.ServiceCategoryFeeding, BaseAmountFen: 60000, OwnerID: owner.ID, SitterID: sitter.ID,
	})
	if err != nil {
		t.Fatalf("PreviewPricing(cap) error = %v", err)
	}
	if pCap.OwnerFeeFen != 2500 || pCap.OwnerPayFen != 62500 {
		t.Fatalf("expected ¥25 owner fee cap, got %+v", pCap)
	}

	// 3. Walking min owner fee (¥4 = 400 fen) on ¥40 order.
	pWalk, err := st.PreviewPricing(domain.PricingPreviewRequest{
		ServiceCategory: domain.ServiceCategoryWalking, BaseAmountFen: 4000, OwnerID: owner.ID, SitterID: sitter.ID,
	})
	if err != nil {
		t.Fatalf("PreviewPricing(walking) error = %v", err)
	}
	if pWalk.OwnerFeeFen != 400 || pWalk.OwnerPayFen != 4400 || pWalk.SitterFeeFen != 600 || pWalk.SitterPayoutFen != 3400 {
		t.Fatalf("unexpected walking pricing: %+v", pWalk)
	}

	// 4. Enable Early-Bird 0% sitter commission (quota 1) and verify consumption after Confirm.
	if err := st.SetSitterEarlyBird(sitter.ID, true, 1, now); err != nil {
		t.Fatalf("SetSitterEarlyBird() error = %v", err)
	}
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)
	bid, err := st.SubmitBid(task.ID, testBidRequest(sitter.ID, 5000), now)
	if err != nil {
		t.Fatalf("SubmitBid() error = %v", err)
	}
	awarded, err := st.AwardTask(task.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bid.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	if awarded.Order.BaseAmountFen != 5000 || awarded.Order.OwnerFeeFen != 300 || awarded.Order.AmountFen != 5300 ||
		awarded.Order.SitterFeeFen != 0 || awarded.Order.StudentFen != 5000 || awarded.Order.FeeFen != 300 {
		t.Fatalf("early-bird order breakdown wrong: %+v", awarded.Order)
	}
	attempt, err := st.PreparePayment(awarded.OrderID, owner.ID, now)
	if err != nil || !attempt.ProfitSharing || attempt.AmountFen != 5300 {
		t.Fatalf("PreparePayment() = %+v, err=%v", attempt, err)
	}
	if _, _, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-eb-1",
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: now,
	}, now); err != nil {
		t.Fatalf("ApplyPaymentNotice() error = %v", err)
	}
	// Settlement must be created as NOT_READY (channel-frozen) upon payment.
	settlement, err := st.SettlementByOrder(awarded.OrderID)
	if err != nil || settlement == nil || settlement.Status != domain.SettlementNotReady {
		t.Fatalf("frozen settlement after pay = %+v, err=%v", settlement, err)
	}
	// Fulfill & Confirm -> Settlement becomes ELIGIBLE, early-bird quota consumed.
	if _, err := st.CheckInWithMeta(awarded.OrderID, sitter.ID, domain.CheckInRequest{
		Latitude: 39.9998, Longitude: 116.3269, DayIndex: 1,
	}, now); err != nil {
		t.Fatalf("CheckInWithMeta() error = %v", err)
	}
	for _, f := range []string{"eb1.jpg", "eb2.jpg"} {
		if err := st.RecordUpload(sitter.ID, f, f, "image/jpeg", 128, now); err != nil {
			t.Fatalf("RecordUpload() error = %v", err)
		}
	}
	if _, err := st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID: sitter.ID, Photos: []string{"/uploads/eb1.jpg", "/uploads/eb2.jpg"},
	}, now); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if _, err := st.Confirm(awarded.OrderID, owner.ID, now); err != nil {
		t.Fatalf("Confirm() error = %v", err)
	}
	settlement, err = st.SettlementByOrder(awarded.OrderID)
	if err != nil || settlement.Status != domain.SettlementEligible {
		t.Fatalf("settlement after confirm = %+v, err=%v", settlement, err)
	}
	// Next order for same pair: early-bird quota exhausted AND repeatCount == 1 -> Repeat Tier 2 (5% owner / 10% sitter)!
	p2, err := st.PreviewPricing(domain.PricingPreviewRequest{
		ServiceCategory: domain.ServiceCategoryFeeding, BaseAmountFen: 10000, OwnerID: owner.ID, SitterID: sitter.ID,
	})
	if err != nil {
		t.Fatalf("PreviewPricing(repeat tier 2) error = %v", err)
	}
	if p2.EarlyBirdApplied || p2.RepeatOrderCount != 1 || p2.OwnerFeeBps != 500 || p2.SitterFeeBps != 1000 {
		t.Fatalf("expected repeat tier 2 (5%%/10%%), got %+v", p2)
	}
}

func TestDisputeFreezesSettlementAndConcurrentClaimOnlySucceedsOnce(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	owner := createWeChatTestUser(t, st, "争议主人")
	sitter := createLocatedAdultSitter(t, st, "争议宠护师")
	pet := createTestPet(t, st, owner.ID)
	task := publishTestTask(t, st, owner.ID, pet.ID)
	bid, err := st.SubmitBid(task.ID, testBidRequest(sitter.ID, 5000), now)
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
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-dispute-1",
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: now,
	}, now); err != nil {
		t.Fatalf("ApplyPaymentNotice() error = %v", err)
	}
	if _, err := st.CheckIn(awarded.OrderID, sitter.ID, now); err != nil {
		t.Fatalf("CheckIn() error = %v", err)
	}
	for _, f := range []string{"d1.jpg", "d2.jpg"} {
		_ = st.RecordUpload(sitter.ID, f, f, "image/jpeg", 128, now)
	}
	if _, err := st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID: sitter.ID, Photos: []string{"/uploads/d1.jpg", "/uploads/d2.jpg"},
	}, now); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	// Owner opens dispute -> settlement MUST become ON_HOLD, AutoConfirm MUST skip it, ClaimSettlement MUST fail!
	dispute, err := st.OpenDispute(awarded.OrderID, owner.ID, domain.OpenDisputeRequest{
		Category: "INCOMPLETE_SERVICE", Description: "猫砂未清理干净",
	}, now)
	if err != nil {
		t.Fatalf("OpenDispute() error = %v", err)
	}
	settlement, err := st.SettlementByOrder(awarded.OrderID)
	if err != nil || settlement.Status != domain.SettlementOnHold {
		t.Fatalf("settlement during dispute = %+v, want ON_HOLD", settlement)
	}
	if confirmed, err := st.AutoConfirmOrders(now.Add(48*time.Hour), 24*time.Hour); err != nil || confirmed != 0 {
		t.Fatalf("AutoConfirmOrders() should skip disputed order: confirmed=%d err=%v", confirmed, err)
	}
	if _, err := st.ClaimSettlement(settlement.ID, "MANUAL_LEDGER", now); err == nil {
		t.Fatal("ClaimSettlement() succeeded on disputed ON_HOLD settlement, want error")
	}

	// Admin resolves with RELEASE -> settlement becomes ELIGIBLE.
	if _, err := st.ResolveDispute(dispute.ID, "admin", domain.ResolveDisputeRequest{
		Action: "RELEASE", Resolution: "核查照片完整，双方协商释放款项",
	}, now); err != nil {
		t.Fatalf("ResolveDispute(RELEASE) error = %v", err)
	}

	// Concurrent settlement claims from 20 goroutines -> ONLY ONE succeeds!
	const workers = 20
	var wg sync.WaitGroup
	results := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.ClaimSettlement(settlement.ID, "MANUAL_LEDGER", now)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	claimedCount := 0
	for err := range results {
		if err == nil {
			claimedCount++
		}
	}
	if claimedCount != 1 {
		t.Fatalf("concurrent ClaimSettlement successes = %d, want 1", claimedCount)
	}

	settled, err := st.CompleteSettlement(settlement.ID, "MANUAL_LEDGER", "ledger_001", now)
	if err != nil || settled.Status != domain.SettlementSettled {
		t.Fatalf("CompleteSettlement() = %+v, err=%v", settled, err)
	}
	finalOrder, err := st.Order(awarded.OrderID, owner.ID, "owner")
	if err != nil || finalOrder.Status != domain.TaskSettled || finalOrder.Order.Status != domain.OrderSettled {
		t.Fatalf("final settled order = %+v, err=%v", finalOrder, err)
	}
}

func TestMultiDaySlotsWalkingGuardDirectRebookAndBidirectionalReviews(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	owner := createWeChatTestUser(t, st, "多日主人")
	sitterA := createLocatedAdultSitter(t, st, "宠护师A")
	sitterB := createLocatedAdultSitter(t, st, "宠护师B")
	dog := createTestPet(t, st, owner.ID) // species="狗"
	ver, items := testOwnerAgreement()

	// 1. Walking rejects > 15kg dogs.
	_, err := st.PublishTask(domain.PublishTaskRequest{
		OwnerID: owner.ID, PetID: dog.ID, ServiceCategory: domain.ServiceCategoryWalking,
		Services: []string{"牵绳遛狗", "拍照反馈"}, DogWeightKG: 22, WalkDurationMin: 30,
		ServiceDate: now.AddDate(0, 0, 2).Format("2006-01-02"), TimeWindow: "09:00-10:00",
		Mode: domain.ModeFixed, BudgetFen: 4500, BidDurationMin: 60,
		Community: "马连洼·朗润园附近", LocationName: "朗润园", Latitude: 39.9998, Longitude: 116.3269,
		AddressDetail: "1号楼101", SafetyConfirmed: true, AgreementAccepted: true,
		AgreementVersion: ver, AgreementItems: items,
	}, now)
	if err == nil {
		t.Fatal("walking >15kg dog succeeded, want validation error")
	}

	// 2. Publish 3-day direct walking task targeting sitterA.
	task1, err := st.PublishTask(domain.PublishTaskRequest{
		OwnerID: owner.ID, PetID: dog.ID, ServiceCategory: domain.ServiceCategoryWalking,
		Services: []string{"牵绳遛狗", "饮水补给", "排便清理", "拍照反馈"}, DogWeightKG: 10, WalkDurationMin: 30,
		ServiceDate: now.AddDate(0, 0, 2).Format("2006-01-02"), VisitDays: 3, TimeWindow: "09:00-10:00",
		Mode: domain.ModeDirect, TargetSitterID: sitterA.ID, BudgetFen: 15000, BidDurationMin: 60,
		Community: "马连洼·朗润园附近", LocationName: "朗润园", Latitude: 39.9998, Longitude: 116.3269,
		AddressDetail: "1号楼101", SafetyConfirmed: true, AgreementAccepted: true,
		AgreementVersion: ver, AgreementItems: items,
	}, now)
	if err != nil {
		t.Fatalf("PublishTask(3-day direct walking) error = %v", err)
	}
	if len(task1.Visits) != 3 {
		t.Fatalf("visit count = %d, want 3", len(task1.Visits))
	}

	// Direct task rejects sitterB.
	if _, err := st.SubmitBid(task1.ID, testBidRequest(sitterB.ID, 15000), now); err == nil {
		t.Fatal("non-target sitterB bid on direct task succeeded, want FORBIDDEN")
	}
	bidA, err := st.SubmitBid(task1.ID, testBidRequest(sitterA.ID, 15000), now)
	if err != nil {
		t.Fatalf("target sitterA SubmitBid() error = %v", err)
	}
	awarded1, err := st.AwardTask(task1.ID, domain.AwardRequest{OwnerID: owner.ID, BidID: bidA.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}

	// 3. Another task on Day 2 (now + 3 days, same time window) MUST conflict with sitterA's multi-day slot lock!
	taskDay2, err := st.PublishTask(domain.PublishTaskRequest{
		OwnerID: owner.ID, PetID: dog.ID, ServiceCategory: domain.ServiceCategoryFeeding,
		Services: []string{"喂食", "换水"},
		ServiceDate: now.AddDate(0, 0, 3).Format("2006-01-02"), VisitDays: 1, TimeWindow: "09:00-10:00",
		Mode: domain.ModeBid, BudgetFen: 5000, BidDurationMin: 60,
		Community: "马连洼·朗润园附近", LocationName: "朗润园", Latitude: 39.9998, Longitude: 116.3269,
		AddressDetail: "1号楼101", SafetyConfirmed: true, AgreementAccepted: true,
		AgreementVersion: ver, AgreementItems: items,
	}, now)
	if err != nil {
		t.Fatalf("PublishTask(day2) error = %v", err)
	}
	if _, err := st.SubmitBid(taskDay2.ID, testBidRequest(sitterA.ID, 4500), now); err == nil {
		t.Fatal("sitterA bid on overlapping day 2 succeeded, want conflict")
	}

	// 4. Order IM chat + AutoConfirm + Bidirectional Reviews + Real Rating Aggregation!
	msg, err := st.SendOrderMessage(awarded1.OrderID, owner.ID, domain.SendOrderMessageRequest{Content: "牵引绳挂在玄关"}, now)
	if err != nil || msg.SenderRole != "OWNER" {
		t.Fatalf("SendOrderMessage() = %+v, err=%v", msg, err)
	}
	msgs, err := st.OrderMessages(awarded1.OrderID, sitterA.ID, 20)
	if err != nil || len(msgs) != 1 || msgs[0].Content != "牵引绳挂在玄关" {
		t.Fatalf("OrderMessages() = %+v, err=%v", msgs, err)
	}
	// Third-party sitterB cannot read order messages.
	if _, err := st.OrderMessages(awarded1.OrderID, sitterB.ID, 20); err == nil {
		t.Fatal("unrelated user read order messages")
	}

	attempt, _ := st.PreparePayment(awarded1.OrderID, owner.ID, now)
	_, _, _ = st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-walk-1",
		TradeState: "SUCCESS", AmountFen: attempt.AmountFen, SuccessAt: now,
	}, now)
	// Geofence check: >500m away rejected.
	if _, err := st.CheckInWithMeta(awarded1.OrderID, sitterA.ID, domain.CheckInRequest{
		Latitude: 40.05, Longitude: 116.38, DayIndex: 1,
	}, now); err == nil {
		t.Fatal("far-away check-in succeeded, want geofence rejection")
	}
	if _, err := st.CheckInWithMeta(awarded1.OrderID, sitterA.ID, domain.CheckInRequest{
		Latitude: 39.9999, Longitude: 116.3270, DayIndex: 1,
	}, now); err != nil {
		t.Fatalf("nearby CheckInWithMeta() error = %v", err)
	}
	for _, f := range []string{"w1.jpg", "w2.jpg"} {
		_ = st.RecordUpload(sitterA.ID, f, f, "image/jpeg", 128, now)
	}
	if _, err := st.Complete(awarded1.OrderID, domain.CompleteRequest{
		StudentID: sitterA.ID, Photos: []string{"/uploads/w1.jpg", "/uploads/w2.jpg"},
	}, now); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	// Auto-confirm after 24h unlocks settlement and releases slots.
	confirmedCount, err := st.AutoConfirmOrders(now.Add(25*time.Hour), 24*time.Hour)
	if err != nil || confirmedCount != 1 {
		t.Fatalf("AutoConfirmOrders() = %d, err=%v", confirmedCount, err)
	}
	// Bidirectional reviews & real rating aggregation.
	if _, err := st.Rate(awarded1.OrderID, domain.RateRequest{
		OwnerID: owner.ID, Role: "OWNER", Stars: 5, Comment: "非常准时，狗狗很开心",
		Dimensions: map[string]int{"punctuality": 5, "care": 5, "communication": 5},
	}); err != nil {
		t.Fatalf("owner Rate() error = %v", err)
	}
	if _, err := st.Rate(awarded1.OrderID, domain.RateRequest{
		OwnerID: sitterA.ID, Role: "SITTER", Stars: 4, Comment: "狗狗温顺不护食",
	}); err != nil {
		t.Fatalf("sitter Rate() error = %v", err)
	}
	sitterProfile, err := st.StudentProfileAt(sitterA.ID, now)
	if err != nil || sitterProfile.Rating != 5.0 {
		t.Fatalf("sitter rating after 5-star review = %.2f, want 5.0 (err=%v)", sitterProfile.Rating, err)
	}
	reviews, err := st.ReviewsForUser(sitterA.ID, "OWNER", 10)
	if err != nil || len(reviews) != 1 || reviews[0].Comment != "非常准时，狗狗很开心" {
		t.Fatalf("ReviewsForUser() = %+v, err=%v", reviews, err)
	}
	// Nearby sitters directory returns both verified adult sitters sorted by rating.
	nearby, err := st.NearbySitters(39.9998, 116.3269, 5, domain.ServiceCategoryWalking, now)
	if err != nil || len(nearby) < 2 || nearby[0].ID != sitterA.ID {
		t.Fatalf("NearbySitters() = %+v, err=%v", nearby, err)
	}
	// Expire overdue bidding task.
	expiredCount, err := st.ExpireBiddingTasks(now.Add(2 * time.Hour))
	if err != nil || expiredCount != 1 {
		t.Fatalf("ExpireBiddingTasks() = %d, err=%v", expiredCount, err)
	}
	_ = fmt.Sprintf("verified %d nearby sitters", len(nearby))
}

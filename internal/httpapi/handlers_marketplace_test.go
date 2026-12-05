package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
	"zoo-go/internal/store"
)

func TestMarketplaceV2EndpointsWithoutLoopback(t *testing.T) {
	st, err := store.New(filepath.Join(t.TempDir(), "v2.db"))
	if err != nil {
		t.Fatalf("store.New() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := New(st, Config{DevAuth: true, AdminToken: "adm-secret", UploadDir: t.TempDir()}, nil)
	handler := srv.Handler()

	doJSON := func(method, path, bearer, adminToken string, body any, wantStatus int) map[string]any {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatalf("encode body: %v", err)
			}
		}
		req := httptest.NewRequest(method, path, &buf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if adminToken != "" {
			req.Header.Set("X-Admin-Token", adminToken)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("%s %s status = %d, want %d; body=%s", method, path, rec.Code, wantStatus, rec.Body.String())
		}
		var parsed map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Fatalf("decode response %s: %v", rec.Body.String(), err)
		}
		return parsed
	}

	now := time.Now()
	ownerSess, _ := st.Login("wx_http_owner", "测试主人", "", "", now)
	sitterSess, _ := st.Login("wx_http_sitter", "普通宠护师", "", "", now)

	makeAdultID := func(seq int) string {
		base := "11010519900101" + string('0'+byte((seq/100)%10)) + string('0'+byte((seq/10)%10)) + string('0'+byte(seq%10))
		weights := [...]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
		checks := "10X98765432"
		sum := 0
		for i, ch := range base {
			sum += int(ch-'0') * weights[i]
		}
		return base + string(checks[sum%11])
	}

	// Verify both identities (18+ adults)
	for idx, u := range []struct{ id, name string }{
		{ownerSess.Profile.ID, "测试主人"},
		{sitterSess.Profile.ID, "普通宠护师"},
	} {
		if _, err := st.SubmitIdentityVerification(u.id, domain.SubmitIdentityVerificationRequest{
			RealName: u.name, IDNumber: makeAdultID(idx + 1), Consent: true, ConsentVersion: agreement.IdentityConsentVersion,
		}, now); err != nil {
			t.Fatalf("SubmitIdentityVerification(%s) error = %v", u.name, err)
		}
	}
	apps, _ := st.IdentityVerificationApplications(domain.IdentityPending)
	for _, a := range apps {
		_ = st.ApproveIdentityVerification(a.ID, "admin", now)
	}

	// Update sitter profile + location + enable early bird via Admin API
	doJSON(http.MethodPost, "/v1/student/location", sitterSess.Token, "", map[string]any{
		"latitude": 39.9999, "longitude": 116.3270, "radiusKm": 5,
	}, http.StatusOK)
	doJSON(http.MethodPost, "/v1/sitter/profile", sitterSess.Token, "", map[string]any{
		"intro": "5年养猫遛狗经验", "acceptedCategories": []string{"FEEDING", "WALKING"}, "maxDogWeightKg": 15,
	}, http.StatusOK)
	doJSON(http.MethodPost, "/v1/admin/users/"+sitterSess.Profile.ID+"/early-bird", "", "adm-secret", map[string]any{
		"enabled": true, "quota": 10,
	}, http.StatusOK)

	// Owner queries nearby sitters & previews two-sided pricing
	nearby := doJSON(http.MethodGet, "/v1/sitters/nearby?lat=39.9998&lng=116.3269&category=WALKING", ownerSess.Token, "", nil, http.StatusOK)
	if len(nearby["data"].([]any)) != 1 {
		t.Fatalf("expected 1 nearby sitter, got %+v", nearby)
	}
	preview := doJSON(http.MethodPost, "/v1/pricing/preview", ownerSess.Token, "", map[string]any{
		"serviceCategory": "WALKING", "baseAmountFen": 5000, "sitterId": sitterSess.Profile.ID,
	}, http.StatusOK)["data"].(map[string]any)
	if preview["earlyBirdApplied"] != true || int64(preview["ownerFeeFen"].(float64)) != 400 || int64(preview["sitterFeeFen"].(float64)) != 0 {
		t.Fatalf("unexpected walking early-bird preview: %+v", preview)
	}

	// Admin fee rules endpoint works
	rules := doJSON(http.MethodGet, "/v1/admin/fee-rules", "", "adm-secret", nil, http.StatusOK)
	if len(rules["data"].([]any)) != 2 {
		t.Fatalf("expected 2 fee rules, got %+v", rules)
	}

	// Admin settlements & disputes endpoints work cleanly
	doJSON(http.MethodGet, "/v1/admin/settlements", "", "adm-secret", nil, http.StatusOK)
	doJSON(http.MethodGet, "/v1/admin/disputes?status=ALL", "", "adm-secret", nil, http.StatusOK)

	// End-to-end blind rating privacy test:
	// Owner publishes -> sitter bids -> owner awards & pays -> sitter checks in & completes -> owner confirms & rates.
	pet, err := st.CreatePet(ownerSess.Profile.ID, domain.CreatePetRequest{Name: "年糕", Species: "猫"}, now)
	if err != nil {
		t.Fatalf("CreatePet() error = %v", err)
	}
	ownerAg, _ := agreement.Current(agreement.RoleOwner)
	ownerItems := make([]string, 0, len(ownerAg.RequiredItems))
	for _, it := range ownerAg.RequiredItems {
		ownerItems = append(ownerItems, it.Code)
	}
	sitterAg, _ := agreement.Current(agreement.RoleSitter)
	sitterItems := make([]string, 0, len(sitterAg.RequiredItems))
	for _, it := range sitterAg.RequiredItems {
		sitterItems = append(sitterItems, it.Code)
	}
	taskView, err := st.PublishTask(domain.PublishTaskRequest{
		OwnerID: ownerSess.Profile.ID, PetID: pet.ID, ServiceCategory: domain.ServiceCategoryFeeding,
		Services: []string{"喂食", "换水"}, ServiceDate: now.AddDate(0, 0, 1).Format("2006-01-02"),
		ServiceDateText: "明天", VisitDays: 1, TimeWindow: "09:00-10:00", Mode: domain.ModeBid,
		BudgetFen: 6000, BidDurationMin: 60, Community: "马连洼·朗润园附近", LocationName: "测试小区南门",
		Latitude: 39.9998, Longitude: 116.3269, AddressDetail: "1号楼101",
		SafetyConfirmed: true, AgreementVersion: ownerAg.Version,
		AgreementItems: ownerItems, AgreementAccepted: true,
	}, now)
	if err != nil {
		t.Fatalf("PublishTask() error = %v", err)
	}
	bidView, err := st.SubmitBid(taskView.ID, domain.SubmitBidRequest{
		StudentID: sitterSess.Profile.ID, PriceFen: 5500, Message: "细心照护",
		AgreementVersion: sitterAg.Version,
		AgreementItems:   sitterItems, AgreementAccepted: true,
	}, now)
	if err != nil {
		t.Fatalf("SubmitBid() error = %v", err)
	}
	awarded, err := st.AwardTask(taskView.ID, domain.AwardRequest{OwnerID: ownerSess.Profile.ID, BidID: bidView.MyBid.ID}, now)
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	pay, err := st.PreparePayment(awarded.OrderID, ownerSess.Profile.ID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	if _, _, err := st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: pay.OutTradeNo, TransactionID: "wx_blind_tx_1",
		TradeState: "SUCCESS", AmountFen: pay.AmountFen, SuccessAt: now,
	}, now); err != nil {
		t.Fatalf("ApplyPaymentNotice() error = %v", err)
	}
	if _, err := st.CheckInWithMeta(awarded.OrderID, sitterSess.Profile.ID, domain.CheckInRequest{Latitude: 39.9999, Longitude: 116.3270}, now); err != nil {
		t.Fatalf("CheckInWithMeta() error = %v", err)
	}
	for _, f := range []string{"bl1.jpg", "bl2.jpg"} {
		if err := st.RecordUpload(sitterSess.Profile.ID, f, f, "image/jpeg", 128, now); err != nil {
			t.Fatalf("RecordUpload() error = %v", err)
		}
	}
	if _, err := st.Complete(awarded.OrderID, domain.CompleteRequest{
		StudentID: sitterSess.Profile.ID, Photos: []string{"/uploads/bl1.jpg", "/uploads/bl2.jpg"},
	}, now); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	doJSON(http.MethodPost, "/v1/orders/"+awarded.OrderID+"/confirm", ownerSess.Token, "", map[string]any{}, http.StatusOK)
	doJSON(http.MethodPost, "/v1/orders/"+awarded.OrderID+"/rate", ownerSess.Token, "", map[string]any{
		"role": "OWNER", "stars": 4, "comment": "很认真但稍微晚到了5分钟",
	}, http.StatusOK)

	// Owner CAN see sitter reviews; sitter CANNOT see own reviews, rating, or order ratingStars.
	ownerReviews := doJSON(http.MethodGet, "/v1/sitters/"+sitterSess.Profile.ID+"/reviews", ownerSess.Token, "", nil, http.StatusOK)["data"].([]any)
	if len(ownerReviews) != 1 {
		t.Fatalf("owner should see sitter review, got %+v", ownerReviews)
	}
	sitterSelfReviews := doJSON(http.MethodGet, "/v1/sitters/"+sitterSess.Profile.ID+"/reviews", sitterSess.Token, "", nil, http.StatusOK)["data"].([]any)
	if len(sitterSelfReviews) != 0 {
		t.Fatalf("sitter must NOT see own owner reviews, got %+v", sitterSelfReviews)
	}
	sitterProf := doJSON(http.MethodGet, "/v1/student/profile", sitterSess.Token, "", nil, http.StatusOK)["data"].(map[string]any)
	if sitterProf["rating"].(float64) != 0 {
		t.Fatalf("sitter profile must hide rating from sitter, got %v", sitterProf["rating"])
	}
	sitterOrder := doJSON(http.MethodGet, "/v1/orders/"+awarded.OrderID+"?role=student", sitterSess.Token, "", nil, http.StatusOK)["data"].(map[string]any)
	if sitterOrder["rated"] == true {
		t.Fatalf("sitter order view must hide owner rated flag, got %+v", sitterOrder)
	}
	if ordMap, ok := sitterOrder["order"].(map[string]any); ok {
		if stars, exists := ordMap["ratingStars"]; exists && stars.(float64) != 0 {
			t.Fatalf("sitter order view must hide ratingStars, got %v", stars)
		}
	}
}

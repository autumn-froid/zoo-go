package httpapi

// IDOR regression tests for issue 4: task-view authorization and
// participant-based field minimization (owner / winner / losing bidder /
// unrelated student). All identifiers are prefixed with IDRG.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
)

const (
	idrgOwnerName    = "主人IDRG"
	idrgWinnerName   = "学生WinnerIDRG"
	idrgLoserName    = "学生LoserIDRG"
	idrgStrangerName = "学生StrangerIDRG"
	idrgCommunity    = "马连洼·朗润园附近"
	idrgLocationName = "朗润园东门"
	idrgAddress      = "3号楼2单元401"
)

type IDRGActors struct {
	OwnerToken, OwnerID       string
	WinnerToken, WinnerID     string
	LoserToken, LoserID       string
	StrangerToken, StrangerID string
}

// IDRGNewActors creates the owner plus winner/loser/stranger students.
// Owner and bidding students are identity-verified; bidding students also get
// an approved student verification and a location near the test task.
func IDRGNewActors(t *testing.T, api *testAPI) IDRGActors {
	t.Helper()
	now := time.Now()
	ownerToken, ownerID := api.loginWeChat(t, "wx_idrg_owner", idrgOwnerName)
	api.verifyIdentity(t, ownerToken, idrgOwnerName)
	winnerToken, winnerID := api.loginWeChat(t, "wx_idrg_winner", idrgWinnerName)
	loserToken, loserID := api.loginWeChat(t, "wx_idrg_loser", idrgLoserName)
	strangerToken, strangerID := api.loginWeChat(t, "wx_idrg_stranger", idrgStrangerName)

	students := []struct {
		token, id, name, suffix string
	}{
		{winnerToken, winnerID, idrgWinnerName, "WIN"},
		{loserToken, loserID, idrgLoserName, "LOS"},
	}
	for _, student := range students {
		api.verifyIdentity(t, student.token, student.name)
		if _, err := api.st.SubmitStudentVerification(student.id, domain.SubmitStudentVerificationRequest{
			RealName: student.name, School: "中国农业大学",
			StudentNo: "IDRG" + student.suffix + "2026", Major: "动物医学",
			EnrollmentYear: 2024, ChsiCode: "IDRGCHSI" + student.suffix + "2026",
		}, now); err != nil {
			t.Fatalf("SubmitStudentVerification(%s) error = %v", student.name, err)
		}
		if err := api.st.ApproveStudent(student.id, now); err != nil {
			t.Fatalf("ApproveStudent(%s) error = %v", student.name, err)
		}
	}
	for _, studentID := range []string{winnerID, loserID, strangerID} {
		if _, err := api.st.UpdateStudentLocation(studentID, domain.UpdateLocationRequest{
			Latitude: 39.9998, Longitude: 116.3269, RadiusKM: 5,
		}, now); err != nil {
			t.Fatalf("UpdateStudentLocation() error = %v", err)
		}
	}
	return IDRGActors{
		OwnerToken: ownerToken, OwnerID: ownerID,
		WinnerToken: winnerToken, WinnerID: winnerID,
		LoserToken: loserToken, LoserID: loserID,
		StrangerToken: strangerToken, StrangerID: strangerID,
	}
}

func IDRGPublishTask(t *testing.T, api *testAPI, ownerID, timeWindow string) string {
	t.Helper()
	now := time.Now()
	pet, err := api.st.CreatePet(ownerID, domain.CreatePetRequest{
		Name: "豆豆", Species: "狗", Breed: "金毛", Age: "3岁",
	}, now)
	if err != nil {
		t.Fatalf("CreatePet() error = %v", err)
	}
	ownerVersion, ownerItems := httpAgreementFields(agreement.RoleOwner)
	task, err := api.st.PublishTask(domain.PublishTaskRequest{
		OwnerID: ownerID, PetID: pet.ID, Services: []string{"喂食", "换水", "拍照反馈"},
		ServiceDate: now.AddDate(0, 0, 2).Format("2006-01-02"), TimeWindow: timeWindow,
		Mode: domain.ModeBid, BudgetFen: 6000, BidDurationMin: 60,
		Community: idrgCommunity, LocationName: idrgLocationName,
		Latitude: 39.9998, Longitude: 116.3269, AddressDetail: idrgAddress,
		Note: "按清单完成", SafetyConfirmed: true, AgreementAccepted: true,
		AgreementVersion: ownerVersion, AgreementItems: ownerItems,
	}, now)
	if err != nil {
		t.Fatalf("PublishTask() error = %v", err)
	}
	return task.ID
}

func IDRGSubmitBid(t *testing.T, api *testAPI, taskID, studentID string, priceFen int64) string {
	t.Helper()
	sitterVersion, sitterItems := httpAgreementFields(agreement.RoleSitter)
	view, err := api.st.SubmitBid(taskID, domain.SubmitBidRequest{
		StudentID: studentID, PriceFen: priceFen, Message: "可以准时到",
		AgreementAccepted: true, AgreementVersion: sitterVersion, AgreementItems: sitterItems,
	}, time.Now())
	if err != nil {
		t.Fatalf("SubmitBid(%s, %d) error = %v", studentID, priceFen, err)
	}
	if view.MyBid == nil {
		t.Fatalf("SubmitBid(%s) returned no myBid", studentID)
	}
	return view.MyBid.ID
}

func IDRGAwardTask(t *testing.T, api *testAPI, ownerID, taskID, bidID string) (string, int64) {
	t.Helper()
	awarded, err := api.st.AwardTask(taskID, domain.AwardRequest{OwnerID: ownerID, BidID: bidID}, time.Now())
	if err != nil {
		t.Fatalf("AwardTask() error = %v", err)
	}
	if awarded.OrderID == "" {
		t.Fatal("AwardTask() returned no order id")
	}
	if awarded.PriceFen <= 0 {
		t.Fatalf("AwardTask() returned invalid priceFen = %d", awarded.PriceFen)
	}
	return awarded.OrderID, awarded.PriceFen
}

func IDRGPayOrder(t *testing.T, api *testAPI, orderID, ownerID string, amountFen int64) {
	t.Helper()
	now := time.Now()
	attempt, err := api.st.PreparePayment(orderID, ownerID, now)
	if err != nil {
		t.Fatalf("PreparePayment() error = %v", err)
	}
	if _, _, err := api.st.ApplyPaymentNotice(domain.PaymentNotice{
		OutTradeNo: attempt.OutTradeNo, TransactionID: "wx-idrg-" + orderID,
		TradeState: "SUCCESS", AmountFen: amountFen, SuccessAt: now,
	}, now); err != nil {
		t.Fatalf("ApplyPaymentNotice() error = %v", err)
	}
}

// IDRGCompleteOrder drives the order to COMPLETED and returns the raw upload
// paths embedded in the evidence photos.
func IDRGCompleteOrder(t *testing.T, api *testAPI, actors IDRGActors, orderID string) []string {
	t.Helper()
	api.request(t, http.MethodPost, "/v1/orders/"+orderID+"/checkin", actors.WinnerToken, map[string]any{}, http.StatusOK)
	first := api.uploadTestImage(t, actors.WinnerToken)
	second := api.uploadTestImage(t, actors.WinnerToken)
	api.request(t, http.MethodPost, "/v1/orders/"+orderID+"/complete", actors.WinnerToken,
		map[string]any{"photos": []string{first, second}}, http.StatusOK)
	api.request(t, http.MethodPost, "/v1/orders/"+orderID+"/confirm", actors.OwnerToken, map[string]any{}, http.StatusOK)
	return []string{strings.Split(first, "?")[0], strings.Split(second, "?")[0]}
}

func IDRGRefundOrder(t *testing.T, api *testAPI, ownerToken, orderID string) {
	t.Helper()
	result := api.request(t, http.MethodPost, "/v1/orders/"+orderID+"/refunds", ownerToken,
		map[string]any{"reason": "临时取消"}, http.StatusCreated)
	refundID := IDRGFieldString(t, "refund.id", IDRGFieldMap(t, "refund", result["data"])["id"])
	api.adminRequest(t, http.MethodPost, "/v1/admin/refunds/"+refundID+"/approve", nil, http.StatusOK)
}

// IDRGDo performs an HTTP request and returns the status code plus decoded body
// without failing on non-2xx responses.
func IDRGDo(t *testing.T, api *testAPI, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, api.base+path, reader)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	payload := map[string]any{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatalf("decode %s %s response: %v, body=%s", method, path, err, data)
		}
	}
	return resp.StatusCode, payload
}

func IDRGTaskBody(t *testing.T, api *testAPI, taskID, role, token string) (int, map[string]any) {
	t.Helper()
	path := "/v1/tasks/" + taskID
	if role != "" {
		path += "?role=" + url.QueryEscape(role)
	}
	return IDRGDo(t, api, http.MethodGet, path, token, nil)
}

func IDRGData(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	return IDRGFieldMap(t, "data", payload["data"])
}

func IDRGDataList(t *testing.T, payload map[string]any) []any {
	t.Helper()
	list, ok := payload["data"].([]any)
	if !ok {
		t.Fatalf("data is not a list: %+v", payload)
	}
	return list
}

func IDRGErrorCode(t *testing.T, payload map[string]any) string {
	t.Helper()
	return IDRGFieldString(t, "error.code", IDRGFieldMap(t, "error", payload["error"])["code"])
}

func IDRGFieldMap(t *testing.T, label string, value any) map[string]any {
	t.Helper()
	result, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object: %+v", label, value)
	}
	return result
}

func IDRGFieldList(t *testing.T, label string, value any) []any {
	t.Helper()
	result, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is not a list: %+v", label, value)
	}
	return result
}

func IDRGFieldString(t *testing.T, label string, value any) string {
	t.Helper()
	result, ok := value.(string)
	if !ok {
		t.Fatalf("%s is not a string: %+v", label, value)
	}
	return result
}

func IDRGFieldNumber(t *testing.T, label string, value any) float64 {
	t.Helper()
	result, ok := value.(float64)
	if !ok {
		t.Fatalf("%s is not a number: %+v", label, value)
	}
	return result
}

func IDRGRawJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal value for leak check: %v", err)
	}
	return string(data)
}

func IDRGTaskInList(t *testing.T, list []any, taskID string) map[string]any {
	t.Helper()
	for _, raw := range list {
		item := IDRGFieldMap(t, "task list item", raw)
		if item["id"] == taskID {
			return item
		}
	}
	t.Fatalf("task %s not found in list %+v", taskID, list)
	return nil
}

// IDRGRequireMinimized asserts a non-participant payload carries none of the
// order / refund / winner / photos / awarded-price fields and leaks none of the
// supplied identifiers.
func IDRGRequireMinimized(t *testing.T, label string, view map[string]any, leaked ...string) {
	t.Helper()
	for _, key := range []string{
		"order", "refund", "winner", "orderId", "winnerBidId",
		"addressDetail", "locationName", "bids",
	} {
		if value, ok := view[key]; ok && value != nil {
			t.Fatalf("%s: leaked field %q = %+v", label, key, value)
		}
	}
	if photos, ok := view["photos"]; ok && photos != nil {
		if list, ok := photos.([]any); !ok || len(list) != 0 {
			t.Fatalf("%s: leaked photos = %+v", label, photos)
		}
	}
	if price := IDRGFieldNumber(t, label+".priceFen", view["priceFen"]); price != 0 {
		t.Fatalf("%s: leaked priceFen = %v, want 0", label, price)
	}
	raw := IDRGRawJSON(t, view)
	needles := append([]string{idrgWinnerName, idrgAddress, idrgLocationName}, leaked...)
	for _, needle := range needles {
		if needle == "" {
			continue
		}
		if strings.Contains(raw, needle) {
			t.Fatalf("%s: payload leaked %q: %s", label, needle, raw)
		}
	}
}

// IDRGRequireWinnerOrderView asserts a participant payload contains the caller's
// own order, the winner identity and the awarded price.
func IDRGRequireWinnerOrderView(t *testing.T, label string, view map[string]any, orderID, winnerBidID, winnerID, wantTaskStatus, wantOrderStatus string, wantPriceFen int64) {
	t.Helper()
	if got := IDRGFieldString(t, label+".status", view["status"]); got != wantTaskStatus {
		t.Fatalf("%s: status = %s, want %s", label, got, wantTaskStatus)
	}
	if got := IDRGFieldString(t, label+".orderId", view["orderId"]); got != orderID {
		t.Fatalf("%s: orderId = %s, want %s", label, got, orderID)
	}
	if got := IDRGFieldString(t, label+".winnerBidId", view["winnerBidId"]); got != winnerBidID {
		t.Fatalf("%s: winnerBidId = %s, want %s", label, got, winnerBidID)
	}
	if price := IDRGFieldNumber(t, label+".priceFen", view["priceFen"]); price != float64(wantPriceFen) {
		t.Fatalf("%s: priceFen = %v, want %d", label, price, wantPriceFen)
	}
	myBid := IDRGFieldMap(t, label+".myBid", view["myBid"])
	if got := IDRGFieldString(t, label+".myBid.status", myBid["status"]); got != domain.BidWon {
		t.Fatalf("%s: myBid.status = %s, want %s", label, got, domain.BidWon)
	}
	order := IDRGFieldMap(t, label+".order", view["order"])
	if got := IDRGFieldString(t, label+".order.id", order["id"]); got != orderID {
		t.Fatalf("%s: order.id = %s, want %s", label, got, orderID)
	}
	if got := IDRGFieldString(t, label+".order.studentId", order["studentId"]); got != winnerID {
		t.Fatalf("%s: order.studentId = %s, want %s", label, got, winnerID)
	}
	if wantOrderStatus != "" {
		if got := IDRGFieldString(t, label+".order.status", order["status"]); got != wantOrderStatus {
			t.Fatalf("%s: order.status = %s, want %s", label, got, wantOrderStatus)
		}
	}
	winner := IDRGFieldMap(t, label+".winner", view["winner"])
	if got := IDRGFieldString(t, label+".winner.id", winner["id"]); got != winnerID {
		t.Fatalf("%s: winner.id = %s, want %s", label, got, winnerID)
	}
}

func IDRGRequireForbidden(t *testing.T, api *testAPI, taskID, token, label string) {
	t.Helper()
	status, body := IDRGTaskBody(t, api, taskID, "student", token)
	if status != http.StatusForbidden {
		t.Fatalf("%s: status = %d, want %d, body=%+v", label, status, http.StatusForbidden, body)
	}
	if code := IDRGErrorCode(t, body); code != "FORBIDDEN" {
		t.Fatalf("%s: error code = %s, want FORBIDDEN", label, code)
	}
}

func TestIDRGClosedTaskViewAuthorizationMatrix(t *testing.T) {
	api := newTestAPI(t)
	actors := IDRGNewActors(t, api)
	taskID := IDRGPublishTask(t, api, actors.OwnerID, "09:00-10:00")
	winnerBidID := IDRGSubmitBid(t, api, taskID, actors.WinnerID, 4500)
	loserBidID := IDRGSubmitBid(t, api, taskID, actors.LoserID, 4300)
	orderID, priceFen := IDRGAwardTask(t, api, actors.OwnerID, taskID, winnerBidID)

	// --- Awarded, non-BIDDING task: unrelated authenticated student is denied.
	IDRGRequireForbidden(t, api, taskID, actors.StrangerToken, "stranger@PENDING_PAYMENT")

	// Losing bidder is a participant but only sees their own INVALIDATED bid.
	status, body := IDRGTaskBody(t, api, taskID, "student", actors.LoserToken)
	if status != http.StatusOK {
		t.Fatalf("loser@PENDING_PAYMENT: status = %d, want 200, body=%+v", status, body)
	}
	loserView := IDRGData(t, body)
	IDRGRequireMinimized(t, "loser@PENDING_PAYMENT", loserView, actors.WinnerID, orderID, winnerBidID)
	loserBid := IDRGFieldMap(t, "loser.myBid", loserView["myBid"])
	if got := IDRGFieldString(t, "loser.myBid.status", loserBid["status"]); got != domain.BidInvalidated {
		t.Fatalf("loser myBid.status = %s, want %s", got, domain.BidInvalidated)
	}
	if got := IDRGFieldString(t, "loser.myBid.id", loserBid["id"]); got != loserBidID {
		t.Fatalf("loser myBid.id = %s, want %s", got, loserBidID)
	}
	if got := IDRGFieldString(t, "loser.status", loserView["status"]); got != domain.TaskPendingPayment {
		t.Fatalf("loser task status = %s, want %s", got, domain.TaskPendingPayment)
	}

	// Winner sees their own order, but the door number stays hidden until pay.
	status, body = IDRGTaskBody(t, api, taskID, "student", actors.WinnerToken)
	if status != http.StatusOK {
		t.Fatalf("winner@PENDING_PAYMENT: status = %d, want 200, body=%+v", status, body)
	}
	winnerView := IDRGData(t, body)
	IDRGRequireWinnerOrderView(t, "winner@PENDING_PAYMENT", winnerView, orderID, winnerBidID,
		actors.WinnerID, domain.TaskPendingPayment, domain.OrderUnpaid, priceFen)
	if value, ok := winnerView["addressDetail"]; ok && value != nil && value != "" {
		t.Fatalf("winner saw door number before payment: %+v", winnerView)
	}
	winnerRaw := IDRGRawJSON(t, winnerView)
	for _, leak := range []string{actors.LoserID, loserBidID, idrgLoserName} {
		if strings.Contains(winnerRaw, leak) {
			t.Fatalf("winner payload leaked another bidder %q: %s", leak, winnerRaw)
		}
	}

	// Owner "preview as student" keeps working on a closed task.
	status, body = IDRGTaskBody(t, api, taskID, "student", actors.OwnerToken)
	if status != http.StatusOK {
		t.Fatalf("owner preview as student: status = %d, want 200, body=%+v", status, body)
	}
	ownerPreview := IDRGData(t, body)
	if value, ok := ownerPreview["bids"]; ok && value != nil {
		t.Fatalf("owner preview as student leaked owner bids: %+v", ownerPreview)
	}

	// Owner keeps the full view: bids, winner, order, door number.
	status, body = IDRGTaskBody(t, api, taskID, "owner", actors.OwnerToken)
	if status != http.StatusOK {
		t.Fatalf("owner view: status = %d, want 200, body=%+v", status, body)
	}
	ownerView := IDRGData(t, body)
	bids := IDRGFieldList(t, "owner.bids", ownerView["bids"])
	if len(bids) != 2 {
		t.Fatalf("owner bids = %d, want 2", len(bids))
	}
	if got := IDRGFieldString(t, "owner.addressDetail", ownerView["addressDetail"]); got != idrgAddress {
		t.Fatalf("owner addressDetail = %q, want %q", got, idrgAddress)
	}
	if got := IDRGFieldString(t, "owner.orderId", ownerView["orderId"]); got != orderID {
		t.Fatalf("owner orderId = %q, want %q", got, orderID)
	}
	if value, ok := ownerView["myBid"]; ok && value != nil {
		t.Fatalf("owner.myBid = %+v, want empty", value)
	}

	// --- Paid (BOOKED): winner gets payment and address details, others stay out.
	IDRGPayOrder(t, api, orderID, actors.OwnerID, priceFen)
	status, body = IDRGTaskBody(t, api, taskID, "student", actors.WinnerToken)
	if status != http.StatusOK {
		t.Fatalf("winner@BOOKED: status = %d, want 200, body=%+v", status, body)
	}
	paidView := IDRGData(t, body)
	IDRGRequireWinnerOrderView(t, "winner@BOOKED", paidView, orderID, winnerBidID,
		actors.WinnerID, domain.TaskBooked, domain.OrderPaid, priceFen)
	paidOrder := IDRGFieldMap(t, "winner@BOOKED.order", paidView["order"])
	if got := IDRGFieldString(t, "winner@BOOKED.order.paymentStatus", paidOrder["paymentStatus"]); got != domain.PaymentPaid {
		t.Fatalf("order.paymentStatus = %s, want %s", got, domain.PaymentPaid)
	}
	if got := IDRGFieldString(t, "winner@BOOKED.order.outTradeNo", paidOrder["outTradeNo"]); got == "" {
		t.Fatal("winner did not receive the payment trade number for their own paid order")
	}
	if got := IDRGFieldString(t, "winner@BOOKED.addressDetail", paidView["addressDetail"]); got != idrgAddress {
		t.Fatalf("winner@BOOKED addressDetail = %q, want %q", got, idrgAddress)
	}
	if got := IDRGFieldString(t, "winner@BOOKED.locationName", paidView["locationName"]); got != idrgLocationName {
		t.Fatalf("winner@BOOKED locationName = %q, want %q", got, idrgLocationName)
	}
	IDRGRequireForbidden(t, api, taskID, actors.StrangerToken, "stranger@BOOKED")

	// --- COMPLETED: winner keeps order + evidence photos; loser stays minimized.
	photoPaths := IDRGCompleteOrder(t, api, actors, orderID)
	status, body = IDRGTaskBody(t, api, taskID, "student", actors.WinnerToken)
	if status != http.StatusOK {
		t.Fatalf("winner@COMPLETED: status = %d, want 200, body=%+v", status, body)
	}
	completedView := IDRGData(t, body)
	IDRGRequireWinnerOrderView(t, "winner@COMPLETED", completedView, orderID, winnerBidID,
		actors.WinnerID, domain.TaskCompleted, domain.OrderCompleted, priceFen)
	photos := IDRGFieldList(t, "winner@COMPLETED.photos", completedView["photos"])
	if len(photos) != 2 || IDRGFieldString(t, "winner photo", photos[0]) == "" {
		t.Fatalf("winner@COMPLETED photos = %+v, want 2 signed evidence URLs", photos)
	}
	if got := IDRGFieldString(t, "winner@COMPLETED.addressDetail", completedView["addressDetail"]); got != idrgAddress {
		t.Fatalf("winner@COMPLETED addressDetail = %q, want %q", got, idrgAddress)
	}

	IDRGRequireForbidden(t, api, taskID, actors.StrangerToken, "stranger@COMPLETED")
	status, body = IDRGTaskBody(t, api, taskID, "student", actors.LoserToken)
	if status != http.StatusOK {
		t.Fatalf("loser@COMPLETED: status = %d, want 200, body=%+v", status, body)
	}
	completedLoserView := IDRGData(t, body)
	IDRGRequireMinimized(t, "loser@COMPLETED", completedLoserView, append([]string{
		actors.WinnerID, orderID, winnerBidID,
	}, photoPaths...)...)
	loserBid = IDRGFieldMap(t, "loser@COMPLETED.myBid", completedLoserView["myBid"])
	if got := IDRGFieldString(t, "loser@COMPLETED.myBid.status", loserBid["status"]); got != domain.BidInvalidated {
		t.Fatalf("loser@COMPLETED myBid.status = %s, want %s", got, domain.BidInvalidated)
	}

	// --- Handler role validation: garbage is rejected, casing/space normalized.
	status, body = IDRGTaskBody(t, api, taskID, "garbage", actors.WinnerToken)
	if status != http.StatusBadRequest {
		t.Fatalf("role=garbage status = %d, want 400, body=%+v", status, body)
	}
	if code := IDRGErrorCode(t, body); code != "VALIDATION_ERROR" {
		t.Fatalf("role=garbage error code = %s, want VALIDATION_ERROR", code)
	}
	status, body = IDRGTaskBody(t, api, taskID, "OWNER", actors.OwnerToken)
	if status != http.StatusOK {
		t.Fatalf("role=OWNER normalized status = %d, want 200, body=%+v", status, body)
	}
	if bids := IDRGFieldList(t, "role=OWNER bids", IDRGData(t, body)["bids"]); len(bids) != 2 {
		t.Fatalf("role=OWNER bids = %d, want owner full view with 2 bids", len(bids))
	}
	status, body = IDRGTaskBody(t, api, taskID, " Student ", actors.WinnerToken)
	if status != http.StatusOK {
		t.Fatalf("role=' Student ' normalized status = %d, want 200, body=%+v", status, body)
	}
	status, body = IDRGTaskBody(t, api, taskID, " Student ", actors.StrangerToken)
	if status != http.StatusForbidden {
		t.Fatalf("stranger role=' Student ' status = %d, want 403, body=%+v", status, body)
	}
	// Missing role defaults to owner.
	status, body = IDRGTaskBody(t, api, taskID, "", actors.OwnerToken)
	if status != http.StatusOK {
		t.Fatalf("default role for owner: status = %d, want 200, body=%+v", status, body)
	}
	if bids := IDRGFieldList(t, "default-role bids", IDRGData(t, body)["bids"]); len(bids) != 2 {
		t.Fatalf("default role bids = %d, want owner full view", len(bids))
	}
	status, body = IDRGTaskBody(t, api, taskID, "", actors.WinnerToken)
	if status != http.StatusForbidden {
		t.Fatalf("default role for non-owner: status = %d, want 403, body=%+v", status, body)
	}
}

func TestIDRGStudentTasksParticipantMinimization(t *testing.T) {
	api := newTestAPI(t)
	actors := IDRGNewActors(t, api)
	taskID := IDRGPublishTask(t, api, actors.OwnerID, "09:00-10:00")
	winnerBidID := IDRGSubmitBid(t, api, taskID, actors.WinnerID, 4500)
	loserBidID := IDRGSubmitBid(t, api, taskID, actors.LoserID, 4300)
	orderID, priceFen := IDRGAwardTask(t, api, actors.OwnerID, taskID, winnerBidID)
	IDRGPayOrder(t, api, orderID, actors.OwnerID, priceFen)

	// Losing bidder list: own INVALIDATED myBid only, no winner/order/photos.
	status, body := IDRGDo(t, api, http.MethodGet, "/v1/student/tasks", actors.LoserToken, nil)
	if status != http.StatusOK {
		t.Fatalf("loser GET /v1/student/tasks: status = %d, want 200, body=%+v", status, body)
	}
	loserItems := IDRGDataList(t, body)
	if len(loserItems) != 1 {
		t.Fatalf("loser student tasks = %d, want 1", len(loserItems))
	}
	loserTask := IDRGTaskInList(t, loserItems, taskID)
	IDRGRequireMinimized(t, "loser student/tasks", loserTask, actors.WinnerID, orderID, winnerBidID)
	loserBid := IDRGFieldMap(t, "loser student/tasks.myBid", loserTask["myBid"])
	if got := IDRGFieldString(t, "loser student/tasks.myBid.status", loserBid["status"]); got != domain.BidInvalidated {
		t.Fatalf("loser student/tasks myBid.status = %s, want %s", got, domain.BidInvalidated)
	}
	if got := IDRGFieldString(t, "loser student/tasks.myBid.id", loserBid["id"]); got != loserBidID {
		t.Fatalf("loser student/tasks myBid.id = %s, want %s", got, loserBidID)
	}
	if got := IDRGFieldString(t, "loser student/tasks.status", loserTask["status"]); got != domain.TaskBooked {
		t.Fatalf("loser student/tasks status = %s, want %s", got, domain.TaskBooked)
	}

	// Winner list: order/payment/address details plus WON myBid.
	status, body = IDRGDo(t, api, http.MethodGet, "/v1/student/tasks", actors.WinnerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("winner GET /v1/student/tasks: status = %d, want 200, body=%+v", status, body)
	}
	winnerItems := IDRGDataList(t, body)
	if len(winnerItems) != 1 {
		t.Fatalf("winner student tasks = %d, want 1", len(winnerItems))
	}
	winnerTask := IDRGTaskInList(t, winnerItems, taskID)
	IDRGRequireWinnerOrderView(t, "winner student/tasks", winnerTask, orderID, winnerBidID,
		actors.WinnerID, domain.TaskBooked, domain.OrderPaid, priceFen)
	if got := IDRGFieldString(t, "winner student/tasks.addressDetail", winnerTask["addressDetail"]); got != idrgAddress {
		t.Fatalf("winner student/tasks addressDetail = %q, want %q", got, idrgAddress)
	}
	if photos, ok := winnerTask["photos"]; ok && photos != nil {
		t.Fatalf("winner student/tasks photos before completion = %+v, want null", photos)
	}
	winnerRaw := IDRGRawJSON(t, winnerTask)
	for _, leak := range []string{actors.LoserID, loserBidID, idrgLoserName} {
		if strings.Contains(winnerRaw, leak) {
			t.Fatalf("winner student/tasks leaked another bidder %q: %s", leak, winnerRaw)
		}
	}

	// Detail endpoint must agree with the list view for the winner.
	status, body = IDRGTaskBody(t, api, taskID, "student", actors.WinnerToken)
	if status != http.StatusOK {
		t.Fatalf("winner task detail: status = %d, want 200, body=%+v", status, body)
	}
	IDRGRequireWinnerOrderView(t, "winner detail", IDRGData(t, body), orderID, winnerBidID,
		actors.WinnerID, domain.TaskBooked, domain.OrderPaid, priceFen)
}

func TestIDRGRefundedTaskParticipantVisibility(t *testing.T) {
	api := newTestAPI(t)
	actors := IDRGNewActors(t, api)
	taskID := IDRGPublishTask(t, api, actors.OwnerID, "09:00-10:00")
	winnerBidID := IDRGSubmitBid(t, api, taskID, actors.WinnerID, 4500)
	IDRGSubmitBid(t, api, taskID, actors.LoserID, 4300)
	orderID, priceFen := IDRGAwardTask(t, api, actors.OwnerID, taskID, winnerBidID)
	IDRGPayOrder(t, api, orderID, actors.OwnerID, priceFen)
	IDRGRefundOrder(t, api, actors.OwnerToken, orderID)

	// Owner order view confirms the refunded terminal state used below.
	status, body := IDRGDo(t, api, http.MethodGet, "/v1/orders/"+orderID+"?role=owner", actors.OwnerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("owner GET order after refund: status = %d, want 200, body=%+v", status, body)
	}
	refundedOwnerView := IDRGData(t, body)
	if got := IDRGFieldString(t, "refunded task status", refundedOwnerView["status"]); got != domain.TaskCancelled {
		t.Fatalf("refunded task status = %s, want %s", got, domain.TaskCancelled)
	}
	ownerRefund := IDRGFieldMap(t, "refunded owner.refund", refundedOwnerView["refund"])
	if got := IDRGFieldString(t, "refunded owner.refund.status", ownerRefund["status"]); got != domain.RefundSucceeded {
		t.Fatalf("refund status = %s, want %s", got, domain.RefundSucceeded)
	}

	// Unrelated student keeps no access; both participants still do.
	IDRGRequireForbidden(t, api, taskID, actors.StrangerToken, "stranger@refunded")

	status, body = IDRGTaskBody(t, api, taskID, "student", actors.LoserToken)
	if status != http.StatusOK {
		t.Fatalf("loser@refunded: status = %d, want 200, body=%+v", status, body)
	}
	refundedLoserView := IDRGData(t, body)
	IDRGRequireMinimized(t, "loser@refunded", refundedLoserView, actors.WinnerID, orderID, winnerBidID)

	status, body = IDRGTaskBody(t, api, taskID, "student", actors.WinnerToken)
	if status != http.StatusOK {
		t.Fatalf("winner@refunded: status = %d, want 200, body=%+v", status, body)
	}
	refundedWinnerView := IDRGData(t, body)
	IDRGRequireWinnerOrderView(t, "winner@refunded", refundedWinnerView, orderID, winnerBidID,
		actors.WinnerID, domain.TaskCancelled, domain.OrderRefunded, priceFen)
	winnerRefund := IDRGFieldMap(t, "refunded winner.refund", refundedWinnerView["refund"])
	if got := IDRGFieldString(t, "refunded winner.refund.status", winnerRefund["status"]); got != domain.RefundSucceeded {
		t.Fatalf("winner refund status = %s, want %s", got, domain.RefundSucceeded)
	}
	if value, ok := refundedWinnerView["addressDetail"]; ok && value != nil && value != "" {
		t.Fatalf("winner saw door number after refund: %+v", refundedWinnerView)
	}

	status, body = IDRGTaskBody(t, api, taskID, "student", actors.OwnerToken)
	if status != http.StatusOK {
		t.Fatalf("owner preview@refunded: status = %d, want 200, body=%+v", status, body)
	}
}

func TestIDRGHallBiddingAndOrderAuthorizationUnchanged(t *testing.T) {
	api := newTestAPI(t)
	actors := IDRGNewActors(t, api)

	// BIDDING task with one bid: hall hides participant-only fields.
	biddingTaskID := IDRGPublishTask(t, api, actors.OwnerID, "15:00-16:00")
	loserBidID := IDRGSubmitBid(t, api, biddingTaskID, actors.LoserID, 4300)

	status, body := IDRGDo(t, api, http.MethodGet, "/v1/student/tasks/available", actors.StrangerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("stranger GET hall: status = %d, want 200, body=%+v", status, body)
	}
	hallItems := IDRGDataList(t, body)
	if len(hallItems) != 1 {
		t.Fatalf("hall items = %d, want 1", len(hallItems))
	}
	hallTask := IDRGTaskInList(t, hallItems, biddingTaskID)
	IDRGRequireMinimized(t, "hall task", hallTask)
	if got := IDRGFieldNumber(t, "hall.bidCount", hallTask["bidCount"]); got != 1 {
		t.Fatalf("hall bidCount = %v, want 1", got)
	}
	if got := IDRGFieldString(t, "hall.status", hallTask["status"]); got != domain.TaskBidding {
		t.Fatalf("hall status = %s, want %s", got, domain.TaskBidding)
	}

	// BIDDING detail keeps today's behavior: own ACTIVE bid, no order fields.
	status, body = IDRGTaskBody(t, api, biddingTaskID, "student", actors.LoserToken)
	if status != http.StatusOK {
		t.Fatalf("loser bidding detail: status = %d, want 200, body=%+v", status, body)
	}
	loserBiddingView := IDRGData(t, body)
	loserBiddingBid := IDRGFieldMap(t, "bidding loser.myBid", loserBiddingView["myBid"])
	if got := IDRGFieldString(t, "bidding loser.myBid.status", loserBiddingBid["status"]); got != domain.BidActive {
		t.Fatalf("bidding loser.myBid.status = %s, want %s", got, domain.BidActive)
	}
	if got := IDRGFieldString(t, "bidding loser.myBid.id", loserBiddingBid["id"]); got != loserBidID {
		t.Fatalf("bidding loser.myBid.id = %s, want %s", got, loserBidID)
	}
	if value, ok := loserBiddingView["orderId"]; ok && value != nil {
		t.Fatalf("bidding task leaked orderId: %+v", loserBiddingView)
	}
	if value, ok := loserBiddingView["addressDetail"]; ok && value != nil && value != "" {
		t.Fatalf("bidding task leaked addressDetail: %+v", loserBiddingView)
	}

	// Non-bidder nearby student can still read a BIDDING task (distance gate).
	status, body = IDRGTaskBody(t, api, biddingTaskID, "student", actors.StrangerToken)
	if status != http.StatusOK {
		t.Fatalf("stranger bidding detail: status = %d, want 200, body=%+v", status, body)
	}
	if value, ok := IDRGData(t, body)["myBid"]; ok && value != nil {
		t.Fatalf("non-bidder got myBid on bidding task: %+v", body)
	}

	// Location gate and distance gate for BIDDING tasks are unchanged.
	noLocationToken, _ := api.loginWeChat(t, "wx_idrg_noloc", "学生NoLocIDRG")
	status, body = IDRGTaskBody(t, api, biddingTaskID, "student", noLocationToken)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("no-location student status = %d, want 422, body=%+v", status, body)
	}
	if code := IDRGErrorCode(t, body); code != "LOCATION_REQUIRED" {
		t.Fatalf("no-location error code = %s, want LOCATION_REQUIRED", code)
	}
	farToken, farID := api.loginWeChat(t, "wx_idrg_far", "学生FarIDRG")
	if _, err := api.st.UpdateStudentLocation(farID, domain.UpdateLocationRequest{
		Latitude: 40.1, Longitude: 116.4, RadiusKM: 5,
	}, time.Now()); err != nil {
		t.Fatalf("UpdateStudentLocation(far) error = %v", err)
	}
	status, body = IDRGTaskBody(t, api, biddingTaskID, "student", farToken)
	if status != http.StatusForbidden {
		t.Fatalf("far student status = %d, want 403, body=%+v", status, body)
	}
	if code := IDRGErrorCode(t, body); code != "FORBIDDEN" {
		t.Fatalf("far student error code = %s, want FORBIDDEN", code)
	}

	// Order endpoint authz: own order 200, everyone else 403.
	orderTaskID := IDRGPublishTask(t, api, actors.OwnerID, "18:00-19:00")
	winnerBidID := IDRGSubmitBid(t, api, orderTaskID, actors.WinnerID, 4500)
	orderID, priceFen := IDRGAwardTask(t, api, actors.OwnerID, orderTaskID, winnerBidID)
	IDRGPayOrder(t, api, orderID, actors.OwnerID, priceFen)

	status, body = IDRGDo(t, api, http.MethodGet, "/v1/orders/"+orderID+"?role=student", actors.WinnerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("winner GET order: status = %d, want 200, body=%+v", status, body)
	}
	ownOrderView := IDRGData(t, body)
	IDRGRequireWinnerOrderView(t, "winner own order", ownOrderView, orderID, winnerBidID,
		actors.WinnerID, domain.TaskBooked, domain.OrderPaid, priceFen)
	if got := IDRGFieldString(t, "winner own order.addressDetail", ownOrderView["addressDetail"]); got != idrgAddress {
		t.Fatalf("winner own order addressDetail = %q, want %q", got, idrgAddress)
	}
	for label, token := range map[string]string{
		"loser GET order":    actors.LoserToken,
		"stranger GET order": actors.StrangerToken,
	} {
		status, body = IDRGDo(t, api, http.MethodGet, "/v1/orders/"+orderID+"?role=student", token, nil)
		if status != http.StatusForbidden {
			t.Fatalf("%s status = %d, want 403, body=%+v", label, status, body)
		}
		if code := IDRGErrorCode(t, body); code != "FORBIDDEN" {
			t.Fatalf("%s error code = %s, want FORBIDDEN", label, code)
		}
	}
	status, body = IDRGDo(t, api, http.MethodGet, "/v1/orders/"+orderID+"?role=owner", actors.OwnerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("owner GET order: status = %d, want 200, body=%+v", status, body)
	}
}

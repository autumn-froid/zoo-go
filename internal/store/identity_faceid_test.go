package store

import (
	"testing"
	"time"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
)

func TestFaceIDVerificationStartRejectRetryAndVerify(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	session, err := st.Login("wx_faceid_user", "人脸核身用户", "", "", now)
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	req := domain.SubmitIdentityVerificationRequest{
		RealName:       "林小暖",
		IDNumber:       "110105199003071234",
		Consent:        true,
		ConsentVersion: agreement.IdentityConsentVersion,
	}
	// Build a valid checksum 18-digit adult ID number.
	base := "11010519950615002"
	weights := [...]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	checks := "10X98765432"
	sum := 0
	for i, ch := range base {
		sum += int(ch-'0') * weights[i]
	}
	req.IDNumber = base + string(checks[sum%11])

	// 1. Start FaceID session 1.
	v1, err := st.StartFaceIDVerification(session.Profile.ID, req, "TENCENT_FACEID", "biz_tok_1", "https://faceid.mock/1", now)
	if err != nil {
		t.Fatalf("StartFaceIDVerification(1) error = %v", err)
	}
	if v1.Status != domain.IdentityPending || v1.Provider != "TENCENT_FACEID" || v1.BizToken != "biz_tok_1" {
		t.Fatalf("unexpected v1: %+v", v1)
	}

	// 2. Session 1 fails liveness -> marked REJECTED, user remains unverified.
	failed, err := st.CompleteFaceIDVerification(session.Profile.ID, "biz_tok_1", false, "光线不足，请重试", `{"ErrCode":1001}`, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("CompleteFaceIDVerification(fail) error = %v", err)
	}
	if failed.Status != domain.IdentityRejected || failed.ReviewNote != "光线不足，请重试" {
		t.Fatalf("unexpected failed verification: %+v", failed)
	}
	prof, err := st.Profile(session.Profile.ID)
	if err != nil || prof.Verified {
		t.Fatalf("expected unverified profile after fail: %+v, err=%v", prof, err)
	}

	// 3. Retry with FaceID session 2 -> passes -> user becomes owner_verified=1!
	v2, err := st.StartFaceIDVerification(session.Profile.ID, req, "TENCENT_FACEID", "biz_tok_2", "https://faceid.mock/2", now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("StartFaceIDVerification(2) error = %v", err)
	}
	if v2.BizToken != "biz_tok_2" {
		t.Fatalf("unexpected v2: %+v", v2)
	}
	verified, err := st.CompleteFaceIDVerification(session.Profile.ID, "biz_tok_2", true, "", `{"ErrCode":0,"Sim":"97.8"}`, now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("CompleteFaceIDVerification(pass) error = %v", err)
	}
	if verified.Status != domain.IdentityVerified || verified.VerifiedAt == nil {
		t.Fatalf("unexpected verified record: %+v", verified)
	}
	prof, err = st.Profile(session.Profile.ID)
	if err != nil || !prof.Verified {
		t.Fatalf("expected verified profile after FaceID pass: %+v, err=%v", prof, err)
	}
}

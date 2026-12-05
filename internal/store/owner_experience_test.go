package store

import (
	"fmt"
	"testing"
	"time"

	"zoo-go/internal/domain"
)

func TestMatchSittersExpandsFrom5KMTo10KMAndRecommendsTopOf5(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	originLat, originLng := 39.9600, 116.3000

	// Create 3 sitters within 5km and 3 sitters between 5km and 10km (plus 1 outside 10km).
	coords := []struct {
		name   string
		lat    float64
		lng    float64
		rating float64
		done   int
	}{
		{"近邻小夏", 39.9690, 116.3080, 4.9, 42}, // ~1.2km (5km tier, best overall)
		{"温柔林林", 39.9850, 116.3100, 4.8, 25}, // ~2.9km (5km tier)
		{"暖心阿凯", 39.9980, 116.3150, 4.7, 15}, // ~4.4km (5km tier)
		{"细心米粒", 40.0180, 116.3200, 4.9, 30}, // ~6.7km (10km tier)
		{"靠谱大白", 40.0320, 116.3250, 4.8, 18}, // ~8.3km (10km tier)
		{"远方小周", 40.0420, 116.3300, 4.6, 10}, // ~9.5km (10km tier, 6th candidate)
		{"超距小吴", 40.1200, 116.4500, 5.0, 99}, // >15km (must be excluded)
	}
	for i, c := range coords {
		u := createWeChatTestUser(t, st, c.name)
		if _, err := st.db.Exec(`
			UPDATE users SET rating = ?, done_count = ?, service_latitude = ?, service_longitude = ?,
				service_radius_km = 10, intro = ?
			WHERE id = ?
		`, c.rating, c.done, c.lat, c.lng, fmt.Sprintf("专注上门照护 %d 年", i+1), u.ID); err != nil {
			t.Fatalf("update sitter %s: %v", c.name, err)
		}
	}

	res, err := st.MatchSitters(originLat, originLng, "", now)
	if err != nil {
		t.Fatalf("MatchSitters() error = %v", err)
	}
	if !res.ExpandedTo10KM || res.SearchRadiusKM != 10 {
		t.Fatalf("expected expansion to 10km, got radius=%d expanded=%v", res.SearchRadiusKM, res.ExpandedTo10KM)
	}
	if len(res.Sitters) != 5 {
		t.Fatalf("expected 5 matched sitters, got %d", len(res.Sitters))
	}
	if !res.Sitters[0].Recommended || res.Sitters[0].RecommendReason == "" {
		t.Fatalf("expected top sitter recommended with reason, got %+v", res.Sitters[0])
	}
	if res.Sitters[0].Name != "近邻小夏" {
		t.Fatalf("expected 近邻小夏 recommended first, got %s", res.Sitters[0].Name)
	}
	for idx, s := range res.Sitters {
		if idx > 0 && s.Recommended {
			t.Fatalf("only top sitter should be marked recommended, got idx %d", idx)
		}
		if s.DistanceKM > 10.0 {
			t.Fatalf("sitter %s outside 10km: %.2f", s.Name, s.DistanceKM)
		}
	}
}

func TestSaveOwnerAddressAndDailyPetTipBySpecies(t *testing.T) {
	st := newTestStore(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local)
	owner := createWeChatTestUser(t, st, "主人测试")

	saved, err := st.SaveOwnerAddress(owner.ID, domain.SaveOwnerAddressRequest{
		Community:    "万柳书院",
		Detail:       "6 号楼 1 单元 802",
		LocationName: "万柳书院南门",
		Latitude:     39.9685,
		Longitude:    116.2982,
	}, now)
	if err != nil {
		t.Fatalf("SaveOwnerAddress() error = %v", err)
	}
	if saved.LocationName != "万柳书院南门" {
		t.Fatalf("unexpected saved address: %+v", saved)
	}

	_, _ = st.CreatePet(owner.ID, domain.CreatePetRequest{Name: "年糕", Species: "猫", Breed: "英短"}, now)
	_, _ = st.CreatePet(owner.ID, domain.CreatePetRequest{Name: "可乐", Species: "狗", Breed: "柯基"}, now)

	home, err := st.OwnerHome(owner.ID)
	if err != nil {
		t.Fatalf("OwnerHome() error = %v", err)
	}
	if home.Area.Name != "万柳书院南门" {
		t.Fatalf("expected dynamic area name 万柳书院南门 (no fixed street), got %q", home.Area.Name)
	}
	if home.DailyTip == nil || len(home.DailyTips) != 2 {
		t.Fatalf("expected 2 daily tips (cat + dog), got %+v", home.DailyTips)
	}
	if home.DailyTips[0].Title == home.DailyTips[1].Title {
		t.Fatalf("expected cat tip and dog tip to differ: cat=%q dog=%q", home.DailyTips[0].Title, home.DailyTips[1].Title)
	}
}

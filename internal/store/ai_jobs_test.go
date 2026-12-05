package store

import (
	"testing"
	"time"

	"zoo-go/internal/domain"
)

func TestDailyPetTipsCacheOverridesFallbackInOwnerHome(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	today := now.Format("2006-01-02")
	owner := createWeChatTestUser(t, st, "贴士主人")
	pet, err := st.CreatePet(owner.ID, domain.CreatePetRequest{
		Name: "年糕", Species: "猫", Breed: "英短", Age: "2 岁",
	}, now)
	if err != nil {
		t.Fatalf("CreatePet() error = %v", err)
	}

	// Before refresh, pet is listed as needing today's tip.
	todo, err := st.ListPetsForDailyTipRefresh(today, false, now)
	if err != nil || len(todo) != 1 || todo[0].Pet.ID != pet.ID {
		t.Fatalf("ListPetsForDailyTipRefresh() = %+v, err=%v", todo, err)
	}

	// Store 05:00 AI-generated tip.
	err = st.UpsertDailyPetTip(owner.ID, domain.DailyPetTip{
		Date:         today,
		PetID:        pet.ID,
		PetName:      pet.Name,
		Species:      pet.Species,
		Weather:      "晴朗微风",
		TemperatureC: 5,
		HumidityPct:  34,
		Title:        "AI专属：给年糕换碗温水",
		Tip:          "今天晴朗 5°C 偏干，给 2 岁的英短年糕换一碗接近室温的新鲜饮水，顺手梳掉浮毛更舒服。",
		Tags:         []string{"温水补水", "冬季护毛"},
	}, "glm-4-flash", now)
	if err != nil {
		t.Fatalf("UpsertDailyPetTip() error = %v", err)
	}

	// Non-forced refresh skips already-generated pets.
	todoAfter, err := st.ListPetsForDailyTipRefresh(today, false, now)
	if err != nil || len(todoAfter) != 0 {
		t.Fatalf("expected 0 pets needing refresh, got %+v, err=%v", todoAfter, err)
	}

	// OwnerHome returns the cached AI tip instead of the fallback rule.
	home, err := st.OwnerHome(owner.ID)
	if err != nil {
		t.Fatalf("OwnerHome() error = %v", err)
	}
	if home.DailyTip == nil || home.DailyTip.Title != "AI专属：给年糕换碗温水" {
		t.Fatalf("expected cached AI daily tip in OwnerHome, got %+v", home.DailyTip)
	}
}

func TestAIModerationPendingQueueAndVerdictApplication(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	owner := createWeChatTestUser(t, st, "时光主人")

	post, err := st.CreateCommunityPost(owner.ID, domain.CreatePostRequest{
		Content: "年糕今天乖乖吃药，精神好多了。",
		Mood:    domain.MoodSick,
		PetName: "年糕",
	}, now)
	if err != nil {
		t.Fatalf("CreateCommunityPost() error = %v", err)
	}

	queue, err := st.PendingMomentsForAIReview(10)
	if err != nil || len(queue) != 1 || queue[0].ID != post.ID {
		t.Fatalf("PendingMomentsForAIReview() = %+v, err=%v", queue, err)
	}

	if err := st.ApplyAIModerationResult(post.ID, "APPROVE", "LOW", "正常毛孩子养病记录", "", "glm-4-flash", now); err != nil {
		t.Fatalf("ApplyAIModerationResult() error = %v", err)
	}

	// Queue should now be empty and post visible to another user.
	queueAfter, err := st.PendingMomentsForAIReview(10)
	if err != nil || len(queueAfter) != 0 {
		t.Fatalf("expected empty AI review queue, got %+v, err=%v", queueAfter, err)
	}
	other := createWeChatTestUser(t, st, "路人宠友")
	visible, err := st.CommunityPostByID(post.ID, other.ID)
	if err != nil || visible.ModerationStatus != domain.PostApproved {
		t.Fatalf("expected approved post visible to other user, got %+v, err=%v", visible, err)
	}
}

package store

import (
	"testing"
	"time"

	"zoo-go/internal/domain"
)

func TestPetMomentsMoodVisibilityAndQuietHug(t *testing.T) {
	st := newTestStore(t)
	now := time.Now()
	ownerA := createWeChatTestUser(t, st, "年糕麻麻")
	ownerB := createWeChatTestUser(t, st, "可乐麻麻")
	pet := createTestPet(t, st, ownerA.ID)

	// Public birthday moment
	pub, err := st.CreateCommunityPost(ownerA.ID, domain.CreatePostRequest{
		Content:       "年糕两岁啦，愿你岁岁平安、永远爱吃冻干！",
		Mood:          domain.MoodBirthday,
		PetID:         pet.ID,
		MilestoneText: "2 岁啦",
		Visibility:    domain.VisibilityPublic,
	}, now)
	if err != nil {
		t.Fatalf("CreateCommunityPost(public) error = %v", err)
	}
	if pub.Mood != domain.MoodBirthday || pub.MilestoneText != "2 岁啦" || pub.PetName == "" {
		t.Fatalf("unexpected public moment fields: %+v", pub)
	}
	_ = st.ApproveCommunityPost(pub.ID, now)

	// Private low-mood diary (visible only to ownerA)
	priv, err := st.CreateCommunityPost(ownerA.ID, domain.CreatePostRequest{
		Content:    "今天加班回来有点小低落，幸好有毛孩子靠在脚边。",
		Mood:       domain.MoodLow,
		Visibility: domain.VisibilityPrivate,
	}, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("CreateCommunityPost(private) error = %v", err)
	}
	_ = st.ApproveCommunityPost(priv.ID, now.Add(time.Minute))

	// Owner B sees public moment, NOT private moment
	feedB, err := st.CommunityPostsFiltered(ownerB.ID, "", "", 20)
	if err != nil {
		t.Fatalf("CommunityPostsFiltered(B) error = %v", err)
	}
	if len(feedB.Items) != 1 || feedB.Items[0].ID != pub.ID {
		t.Fatalf("expected owner B to see only public post, got %+v", feedB.Items)
	}

	// Mood filter works
	bdayFeed, err := st.CommunityPostsFiltered(ownerA.ID, "", domain.MoodBirthday, 20)
	if err != nil || len(bdayFeed.Items) != 1 || bdayFeed.Items[0].ID != pub.ID {
		t.Fatalf("unexpected birthday filter feed: %+v, err=%v", bdayFeed.Items, err)
	}

	// Owner B cannot open private moment by ID
	if _, err := st.CommunityPostByID(priv.ID, ownerB.ID); err == nil {
		t.Fatalf("expected private post to be hidden from owner B")
	}

	// Owner B can send a quiet 1-way hug to public moment (toggle on -> off)
	cnt, hugged, err := st.ToggleCommunityPostHug(pub.ID, ownerB.ID, now.Add(2*time.Minute))
	if err != nil || cnt != 1 || !hugged {
		t.Fatalf("expected hug count 1 hugged=true, got %d %v %v", cnt, hugged, err)
	}
	cnt, hugged, err = st.ToggleCommunityPostHug(pub.ID, ownerB.ID, now.Add(3*time.Minute))
	if err != nil || cnt != 0 || hugged {
		t.Fatalf("expected hug toggle off count 0, got %d %v %v", cnt, hugged, err)
	}
}

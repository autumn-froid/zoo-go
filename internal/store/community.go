package store

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/moderation"
)

func normalizeMood(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case domain.MoodBirthday:
		return domain.MoodBirthday
	case domain.MoodAnniversary:
		return domain.MoodAnniversary
	case domain.MoodHappy:
		return domain.MoodHappy
	case domain.MoodSad:
		return domain.MoodSad
	case domain.MoodSick:
		return domain.MoodSick
	case domain.MoodLow:
		return domain.MoodLow
	default:
		return domain.MoodDaily
	}
}

func normalizeVisibility(value string) string {
	if strings.ToUpper(strings.TrimSpace(value)) == domain.VisibilityPrivate {
		return domain.VisibilityPrivate
	}
	return domain.VisibilityPublic
}

func (s *Store) communitySummary(viewerID string, limit int) (domain.CommunitySummary, error) {
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM community_posts WHERE moderation_status = ? AND visibility = ?`, domain.PostApproved, domain.VisibilityPublic).Scan(&total); err != nil {
		return domain.CommunitySummary{}, err
	}
	feed, err := s.communityPosts(viewerID, "", "", limit, false)
	if err != nil {
		return domain.CommunitySummary{}, err
	}
	return domain.CommunitySummary{Total: total, Latest: feed.Items}, nil
}

func (s *Store) CommunityPosts(viewerID, cursor string, limit int) (domain.CommunityFeed, error) {
	return s.communityPosts(viewerID, cursor, "", limit, true)
}

func (s *Store) CommunityPostsFiltered(viewerID, cursor, mood string, limit int) (domain.CommunityFeed, error) {
	return s.communityPosts(viewerID, cursor, mood, limit, true)
}

func (s *Store) communityPosts(viewerID, cursor, mood string, limit int, includeOwn bool) (domain.CommunityFeed, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	args := make([]any, 0, 10)
	args = append(args, viewerID) // for EXISTS hug check
	where := "WHERE ((p.moderation_status = ? AND p.visibility = ?)"
	args = append(args, domain.PostApproved, domain.VisibilityPublic)
	if includeOwn {
		where += " OR p.author_id = ?"
		args = append(args, viewerID)
	}
	where += ")"
	mood = strings.ToUpper(strings.TrimSpace(mood))
	if mood != "" && mood != "ALL" {
		where += " AND p.mood = ?"
		args = append(args, normalizeMood(mood))
	}
	if cursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return domain.CommunityFeed{}, validation("分页游标无效")
		}
		parts := strings.SplitN(string(decoded), "|", 2)
		if len(parts) != 2 {
			return domain.CommunityFeed{}, validation("分页游标无效")
		}
		where += " AND (p.created_at < ? OR (p.created_at = ? AND p.id < ?))"
		args = append(args, parts[0], parts[0], parts[1])
	}
	args = append(args, limit+1)
	rows, err := s.db.Query(`
		SELECT p.id, p.author_id, u.name, u.avatar, u.owner_verified, u.student_verified,
		       p.mood, p.pet_id, p.pet_name, p.pet_breed, p.milestone_text, p.visibility, p.hug_count,
		       EXISTS(SELECT 1 FROM community_post_hugs h WHERE h.post_id = p.id AND h.user_id = ?),
		       p.content, p.images_json, p.moderation_status, p.moderation_reason,
		       p.moderation_risk, p.review_note, p.reviewed_at, p.created_at
		FROM community_posts p JOIN users u ON u.id = p.author_id
		`+where+`
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT ?
	`, args...)
	if err != nil {
		return domain.CommunityFeed{}, err
	}
	defer rows.Close()
	items := []domain.CommunityPost{}
	for rows.Next() {
		var post domain.CommunityPost
		var imagesJSON, reviewedAt, createdAt string
		var ownerVerified, studentVerified, hugged int
		if err := rows.Scan(&post.ID, &post.Author.ID, &post.Author.Name, &post.Author.Avatar,
			&ownerVerified, &studentVerified,
			&post.Mood, &post.PetID, &post.PetName, &post.PetBreed, &post.MilestoneText, &post.Visibility, &post.HugCount,
			&hugged,
			&post.Content, &imagesJSON,
			&post.ModerationStatus, &post.ModerationReason, &post.RiskLevel,
			&post.ReviewNote, &reviewedAt, &createdAt); err != nil {
			return domain.CommunityFeed{}, err
		}
		post.Author.OwnerVerified = ownerVerified == 1
		post.Author.StudentVerified = studentVerified == 1
		post.Mood = normalizeMood(post.Mood)
		post.Visibility = normalizeVisibility(post.Visibility)
		post.HuggedByMe = hugged == 1
		post.Images = decodeStrings(imagesJSON)
		post.ReviewedAt = nullableTimestamp(sql.NullString{String: reviewedAt, Valid: reviewedAt != ""})
		post.CreatedAt = parseTimestamp(createdAt)
		post.Mine = post.Author.ID == viewerID
		if post.ModerationStatus == domain.PostApproved || !post.Mine {
			post.ModerationReason = ""
			post.RiskLevel = ""
			post.ReviewNote = ""
			post.ReviewedAt = nil
		}
		items = append(items, post)
	}
	if err := rows.Err(); err != nil {
		return domain.CommunityFeed{}, err
	}
	feed := domain.CommunityFeed{Items: items}
	if len(items) > limit {
		feed.HasMore = true
		feed.Items = items[:limit]
		last := feed.Items[len(feed.Items)-1]
		feed.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(timestamp(last.CreatedAt) + "|" + last.ID))
	}
	return feed, nil
}

func (s *Store) CommunityPostByID(postID, viewerID string) (domain.CommunityPost, error) {
	postID = strings.TrimSpace(postID)
	if postID == "" {
		return domain.CommunityPost{}, validation("时光卡 ID 无效")
	}
	var post domain.CommunityPost
	var imagesJSON, reviewedAt, createdAt string
	var ownerVerified, studentVerified, hugged int
	err := s.db.QueryRow(`
		SELECT p.id, p.author_id, u.name, u.avatar, u.owner_verified, u.student_verified,
		       p.mood, p.pet_id, p.pet_name, p.pet_breed, p.milestone_text, p.visibility, p.hug_count,
		       EXISTS(SELECT 1 FROM community_post_hugs h WHERE h.post_id = p.id AND h.user_id = ?),
		       p.content, p.images_json, p.moderation_status, p.moderation_reason,
		       p.moderation_risk, p.review_note, p.reviewed_at, p.created_at
		FROM community_posts p JOIN users u ON u.id = p.author_id
		WHERE p.id = ?
	`, viewerID, postID).Scan(&post.ID, &post.Author.ID, &post.Author.Name, &post.Author.Avatar,
		&ownerVerified, &studentVerified,
		&post.Mood, &post.PetID, &post.PetName, &post.PetBreed, &post.MilestoneText, &post.Visibility, &post.HugCount,
		&hugged,
		&post.Content, &imagesJSON,
		&post.ModerationStatus, &post.ModerationReason, &post.RiskLevel,
		&post.ReviewNote, &reviewedAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CommunityPost{}, notFound("这张时光卡不存在")
	}
	if err != nil {
		return domain.CommunityPost{}, err
	}
	post.Mine = post.Author.ID == viewerID
	post.Visibility = normalizeVisibility(post.Visibility)
	if !post.Mine && (post.ModerationStatus != domain.PostApproved || post.Visibility != domain.VisibilityPublic) {
		return domain.CommunityPost{}, notFound("这张时光卡未公开")
	}
	post.Author.OwnerVerified = ownerVerified == 1
	post.Author.StudentVerified = studentVerified == 1
	post.Mood = normalizeMood(post.Mood)
	post.HuggedByMe = hugged == 1
	post.Images = decodeStrings(imagesJSON)
	post.ReviewedAt = nullableTimestamp(sql.NullString{String: reviewedAt, Valid: reviewedAt != ""})
	post.CreatedAt = parseTimestamp(createdAt)
	if post.ModerationStatus == domain.PostApproved || !post.Mine {
		post.ModerationReason = ""
		post.RiskLevel = ""
		post.ReviewNote = ""
		post.ReviewedAt = nil
	}
	return post, nil
}

func (s *Store) ToggleCommunityPostHug(postID, userID string, now time.Time) (int, bool, error) {
	post, err := s.CommunityPostByID(postID, userID)
	if err != nil {
		return 0, false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM community_post_hugs WHERE post_id = ? AND user_id = ?`, post.ID, userID).Scan(&exists); err != nil {
		return 0, false, err
	}
	hugged := false
	if exists > 0 {
		if _, err := tx.Exec(`DELETE FROM community_post_hugs WHERE post_id = ? AND user_id = ?`, post.ID, userID); err != nil {
			return 0, false, err
		}
		if _, err := tx.Exec(`UPDATE community_posts SET hug_count = MAX(0, hug_count - 1) WHERE id = ?`, post.ID); err != nil {
			return 0, false, err
		}
	} else {
		hugged = true
		if _, err := tx.Exec(`INSERT INTO community_post_hugs(post_id, user_id, created_at) VALUES(?, ?, ?)`, post.ID, userID, timestamp(now)); err != nil {
			return 0, false, err
		}
		if _, err := tx.Exec(`UPDATE community_posts SET hug_count = hug_count + 1 WHERE id = ?`, post.ID); err != nil {
			return 0, false, err
		}
	}
	var count int
	if err := tx.QueryRow(`SELECT hug_count FROM community_posts WHERE id = ?`, post.ID).Scan(&count); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return count, hugged, nil
}

func (s *Store) CreateCommunityPost(authorID string, req domain.CreatePostRequest, now time.Time) (domain.CommunityPost, error) {
	return s.createCommunityPost(authorID, req, now, false)
}

func (s *Store) CreateCommunityPostForMachineReview(authorID string, req domain.CreatePostRequest, now time.Time) (domain.CommunityPost, error) {
	return s.createCommunityPost(authorID, req, now, true)
}

func (s *Store) createCommunityPost(authorID string, req domain.CreatePostRequest, now time.Time, machineReview bool) (domain.CommunityPost, error) {
	user, err := s.userByID(authorID)
	if err != nil {
		return domain.CommunityPost{}, err
	}
	content := strings.TrimSpace(req.Content)
	images := nonEmptyStrings(req.Images)
	if content == "" && len(images) == 0 {
		return domain.CommunityPost{}, validation("动态内容和图片至少填写一项")
	}
	if len([]rune(content)) > 500 {
		return domain.CommunityPost{}, validation("动态内容不能超过 500 字")
	}
	if len(images) > 9 {
		return domain.CommunityPost{}, validation("每条动态最多 9 张图片")
	}
	seen := map[string]bool{}
	uniqueImages := images[:0]
	for _, image := range images {
		canonical, err := s.ensureUploadOwner(image, authorID)
		if err != nil {
			return domain.CommunityPost{}, err
		}
		if !seen[canonical] {
			seen[canonical] = true
			uniqueImages = append(uniqueImages, canonical)
		}
	}
	images = uniqueImages
	review := s.moderation.Review(content, len(images))
	if machineReview {
		review = s.moderation.ReviewLocal(content, len(images))
	}
	if review.Action == moderation.ActionReject {
		return domain.CommunityPost{}, validation("内容包含平台禁止的信息，请修改后重试")
	}
	status := domain.PostPending
	reason := strings.Join(review.Reasons, "；")
	if !machineReview && review.Action == moderation.ActionApprove {
		status = domain.PostApproved
		reason = ""
	}
	riskLevel := review.Level
	if machineReview && riskLevel == moderation.LevelLow {
		riskLevel = moderation.LevelMedium
	}
	if machineReview && reason == "" {
		reason = "等待机器审核"
	}
	mood := normalizeMood(req.Mood)
	visibility := normalizeVisibility(req.Visibility)
	petID := strings.TrimSpace(req.PetID)
	petName := strings.TrimSpace(req.PetName)
	petBreed := strings.TrimSpace(req.PetBreed)
	milestoneText := strings.TrimSpace(req.MilestoneText)
	if len([]rune(milestoneText)) > 24 {
		milestoneText = string([]rune(milestoneText)[:24])
	}
	if petID != "" && petName == "" {
		if pet, petErr := s.petByOwner(petID, authorID); petErr == nil {
			petName = pet.Name
			petBreed = pet.Breed
			if petBreed == "" {
				petBreed = pet.Species
			}
		}
	}
	post := domain.CommunityPost{
		ID: newID("post"),
		Author: domain.CommunityAuthor{
			ID: user.ID, Name: user.Name, Avatar: user.Avatar,
			OwnerVerified: user.OwnerVerified, StudentVerified: user.StudentVerified,
		},
		Mood: mood, PetID: petID, PetName: petName, PetBreed: petBreed,
		MilestoneText: milestoneText, Visibility: visibility, HugCount: 0,
		Content: content, Images: images, ModerationStatus: status,
		ModerationReason: reason, RiskLevel: string(riskLevel), CreatedAt: now, Mine: true,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return domain.CommunityPost{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.enforceCommunityPostLimit(tx, authorID, now); err != nil {
		return domain.CommunityPost{}, err
	}
	if _, err := tx.Exec(`
		INSERT INTO community_posts(
			id, author_id, mood, pet_id, pet_name, pet_breed, milestone_text, visibility, hug_count,
			content, images_json, moderation_status, moderation_reason, moderation_risk, created_at
		)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?)
	`, post.ID, authorID, post.Mood, post.PetID, post.PetName, post.PetBreed, post.MilestoneText, post.Visibility,
		post.Content, marshalJSON(post.Images), post.ModerationStatus,
		post.ModerationReason, post.RiskLevel, timestamp(now)); err != nil {
		return domain.CommunityPost{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.CommunityPost{}, err
	}
	return post, nil
}

func (s *Store) AdminCommunityPosts(status string, limit int) ([]domain.AdminCommunityPost, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status == "ALL" {
		status = ""
	}
	if status != "" && status != domain.PostPending && status != domain.PostApproved &&
		status != domain.PostRejected && status != domain.PostMachineReviewing {
		return nil, validation("动态审核状态筛选无效")
	}
	order := "p.created_at DESC, p.id DESC"
	if status == domain.PostPending {
		order = `CASE p.moderation_risk
			WHEN 'HIGH' THEN 0 WHEN 'MEDIUM' THEN 1 WHEN 'LOW' THEN 2 ELSE 3 END ASC,
			p.created_at ASC, p.id ASC`
	}
	rows, err := s.db.Query(`
		SELECT p.id, p.author_id, u.name, u.avatar, p.content, p.images_json,
		       p.moderation_status, p.moderation_risk, p.moderation_reason,
		       p.review_note, p.created_at, p.reviewed_at
		FROM community_posts p JOIN users u ON u.id = p.author_id
		WHERE (? = '' OR p.moderation_status = ?)
		ORDER BY `+order+`
		LIMIT ?
	`, status, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.AdminCommunityPost{}
	for rows.Next() {
		var item domain.AdminCommunityPost
		var imagesJSON, createdAt, reviewedAt string
		if err := rows.Scan(&item.ID, &item.AuthorID, &item.AuthorName, &item.AuthorAvatar,
			&item.Content, &imagesJSON, &item.ModerationStatus, &item.RiskLevel,
			&item.ModerationReason, &item.ReviewNote, &createdAt, &reviewedAt); err != nil {
			return nil, err
		}
		item.Images = decodeStrings(imagesJSON)
		item.CreatedAt = parseTimestamp(createdAt)
		item.ReviewedAt = nullableTimestamp(sql.NullString{String: reviewedAt, Valid: reviewedAt != ""})
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ApproveCommunityPost(id string, now time.Time) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return validation("动态 ID 无效")
	}
	result, err := s.db.Exec(`
		UPDATE community_posts
		SET moderation_status = ?, review_note = '', reviewed_by = 'admin', reviewed_at = ?
		WHERE id = ?
	`, domain.PostApproved, timestamp(now), id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return notFound("动态不存在")
	}
	return nil
}

func (s *Store) RejectCommunityPost(id, reason string, now time.Time) error {
	id = strings.TrimSpace(id)
	reason = strings.TrimSpace(reason)
	if id == "" {
		return validation("动态 ID 无效")
	}
	if reason == "" {
		return validation("请填写驳回原因")
	}
	if len([]rune(reason)) > 200 {
		return validation("驳回原因不能超过 200 字")
	}
	result, err := s.db.Exec(`
		UPDATE community_posts
		SET moderation_status = ?, review_note = ?, reviewed_by = 'admin', reviewed_at = ?
		WHERE id = ?
	`, domain.PostRejected, reason, timestamp(now), id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return notFound("动态不存在")
	}
	return nil
}

func (s *Store) RecordUpload(ownerID, filename, originalName, mimeType string, size int64, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.enforceUploadLimit(tx, ownerID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO uploads(id, owner_id, filename, original_name, mime_type, size_bytes, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)
	`, newID("upload"), ownerID, filename, originalName, mimeType, size, timestamp(now)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UploadOwner(filename string) (string, error) {
	var ownerID string
	err := s.db.QueryRow(`SELECT owner_id FROM uploads WHERE filename = ?`, filename).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound("上传文件不存在")
	}
	return ownerID, err
}

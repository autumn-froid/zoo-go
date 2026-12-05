package store

import (
	"strings"
	"time"

	"zoo-go/internal/domain"
)

type PetTipJobItem struct {
	Pet          domain.Pet
	OwnerID      string
	Address      *domain.OwnerAddress
	Weather      string
	TemperatureC int
	HumidityPct  int
}

type PendingMomentForAI struct {
	ID            string
	AuthorID      string
	Mood          string
	PetName       string
	MilestoneText string
	Content       string
	Images        []string
	CreatedAt     time.Time
}

// ListPetsForDailyTipRefresh returns pets needing a daily tip for tipDate (YYYY-MM-DD).
// When force is false, pets that already have a cached tip for tipDate are skipped.
func (s *Store) ListPetsForDailyTipRefresh(tipDate string, force bool, now time.Time) ([]PetTipJobItem, error) {
	query := `
		SELECT p.id, p.owner_id, p.name, p.species, p.breed, p.age, p.image, p.note, p.flags_json
		FROM pets p
		JOIN users u ON u.id = p.owner_id
		WHERE u.account_status = 'ACTIVE'
	`
	args := []any{}
	if !force {
		query += ` AND NOT EXISTS (SELECT 1 FROM pet_daily_tips t WHERE t.pet_id = p.id AND t.tip_date = ?)`
		args = append(args, tipDate)
	}
	query += ` ORDER BY p.created_at ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	type rawPet struct {
		pet     domain.Pet
		ownerID string
	}
	raws := []rawPet{}
	for rows.Next() {
		var p domain.Pet
		var flags string
		if err := rows.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Species, &p.Breed, &p.Age, &p.Image, &p.Note, &flags); err != nil {
			rows.Close()
			return nil, err
		}
		p.Flags = decodeStrings(flags)
		raws = append(raws, rawPet{pet: p, ownerID: p.OwnerID})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	// Resolve each owner's address once (after closing rows so SQLite 1-conn pool never deadlocks).
	addrCache := map[string]*domain.OwnerAddress{}
	out := make([]PetTipJobItem, 0, len(raws))
	for _, r := range raws {
		addr, ok := addrCache[r.ownerID]
		if !ok {
			loaded, _ := s.defaultAddress(r.ownerID)
			addrCache[r.ownerID] = loaded
			addr = loaded
		}
		w := deterministicDailyWeather(addr, now)
		out = append(out, PetTipJobItem{
			Pet:          r.pet,
			OwnerID:      r.ownerID,
			Address:      addr,
			Weather:      w.Weather,
			TemperatureC: w.TemperatureC,
			HumidityPct:  w.HumidityPct,
		})
	}
	return out, nil
}

func (s *Store) UpsertDailyPetTip(ownerID string, tip domain.DailyPetTip, model string, now time.Time) error {
	if strings.TrimSpace(tip.PetID) == "" || strings.TrimSpace(tip.Date) == "" {
		return validation("petId 和 date 不能为空")
	}
	ts := timestamp(now)
	_, err := s.db.Exec(`
		INSERT INTO pet_daily_tips(
			pet_id, tip_date, owner_id, pet_name, species, weather, temperature_c, humidity_pct,
			title, tip, tags_json, model, created_at, updated_at
		)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(pet_id, tip_date) DO UPDATE SET
			pet_name = excluded.pet_name,
			species = excluded.species,
			weather = excluded.weather,
			temperature_c = excluded.temperature_c,
			humidity_pct = excluded.humidity_pct,
			title = excluded.title,
			tip = excluded.tip,
			tags_json = excluded.tags_json,
			model = excluded.model,
			updated_at = excluded.updated_at
	`, tip.PetID, tip.Date, ownerID, tip.PetName, tip.Species, tip.Weather, tip.TemperatureC, tip.HumidityPct,
		tip.Title, tip.Tip, marshalJSON(tip.Tags), strings.TrimSpace(model), ts, ts)
	return err
}

func (s *Store) cachedDailyPetTips(ownerID, tipDate string) (map[string]domain.DailyPetTip, error) {
	rows, err := s.db.Query(`
		SELECT pet_id, tip_date, pet_name, species, weather, temperature_c, humidity_pct, title, tip, tags_json
		FROM pet_daily_tips
		WHERE owner_id = ? AND tip_date = ?
	`, ownerID, tipDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]domain.DailyPetTip{}
	for rows.Next() {
		var t domain.DailyPetTip
		var tagsJSON string
		if err := rows.Scan(&t.PetID, &t.Date, &t.PetName, &t.Species, &t.Weather, &t.TemperatureC, &t.HumidityPct, &t.Title, &t.Tip, &tagsJSON); err != nil {
			return nil, err
		}
		t.Tags = decodeStrings(tagsJSON)
		out[t.PetID] = t
	}
	return out, rows.Err()
}

// PendingMomentsForAIReview returns unreviewed PENDING / MACHINE_REVIEWING moments.
// Posts already marked with reviewed_by LIKE 'ai:%' are skipped so MANUAL_REVIEW items
// wait for a human admin rather than looping forever.
func (s *Store) PendingMomentsForAIReview(limit int) ([]PendingMomentForAI, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT id, author_id, mood, pet_name, milestone_text, content, images_json, created_at
		FROM community_posts
		WHERE moderation_status IN (?, ?)
		  AND (reviewed_by = '' OR reviewed_by NOT LIKE 'ai:%')
		ORDER BY created_at ASC, id ASC
		LIMIT ?
	`, domain.PostPending, domain.PostMachineReviewing, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []PendingMomentForAI{}
	for rows.Next() {
		var item PendingMomentForAI
		var imagesJSON, createdRaw string
		if err := rows.Scan(&item.ID, &item.AuthorID, &item.Mood, &item.PetName, &item.MilestoneText, &item.Content, &imagesJSON, &createdRaw); err != nil {
			return nil, err
		}
		item.Mood = normalizeMood(item.Mood)
		item.Images = decodeStrings(imagesJSON)
		item.CreatedAt = parseTimestamp(createdRaw)
		out = append(out, item)
	}
	return out, rows.Err()
}

// ApplyAIModerationResult persists a Zhipu AI moderation verdict onto community_posts.
func (s *Store) ApplyAIModerationResult(postID, decision, riskLevel, reason, userNote, model string, now time.Time) error {
	decision = strings.ToUpper(strings.TrimSpace(decision))
	riskLevel = strings.ToUpper(strings.TrimSpace(riskLevel))
	if riskLevel != "LOW" && riskLevel != "MEDIUM" && riskLevel != "HIGH" {
		riskLevel = "MEDIUM"
	}
	reviewer := "ai:" + strings.TrimSpace(model)
	if reviewer == "ai:" {
		reviewer = "ai:zhipu"
	}
	ts := timestamp(now)

	switch decision {
	case "APPROVE":
		_, err := s.db.Exec(`
			UPDATE community_posts
			SET moderation_status = ?, moderation_risk = ?, moderation_reason = ?,
			    review_note = '', reviewed_by = ?, reviewed_at = ?
			WHERE id = ?
		`, domain.PostApproved, riskLevel, strings.TrimSpace(reason), reviewer, ts, postID)
		return err
	case "REJECT":
		note := strings.TrimSpace(userNote)
		if note == "" {
			note = "内容暂不符合社区规范，请修改后重新发布"
		}
		_, err := s.db.Exec(`
			UPDATE community_posts
			SET moderation_status = ?, moderation_risk = ?, moderation_reason = ?,
			    review_note = ?, reviewed_by = ?, reviewed_at = ?
			WHERE id = ?
		`, domain.PostRejected, riskLevel, strings.TrimSpace(reason), note, reviewer, ts, postID)
		return err
	default:
		// MANUAL_REVIEW: keep PENDING so human admin can review, mark reviewed_by so script won't re-process endlessly.
		_, err := s.db.Exec(`
			UPDATE community_posts
			SET moderation_status = ?, moderation_risk = ?, moderation_reason = ?,
			    reviewed_by = ?, reviewed_at = ?
			WHERE id = ?
		`, domain.PostPending, riskLevel, "AI建议人工复核："+strings.TrimSpace(reason), reviewer, ts, postID)
		return err
	}
}

package store

import (
	"database/sql"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/geo"
)

func (s *Store) seedFeeRules() error {
	now := timestamp(time.Now())
	defaults := []domain.FeeRule{
		{
			ID:                        "fee_feeding",
			ServiceCategory:           domain.ServiceCategoryFeeding,
			OwnerFeeBps:               600,  // 6% 安心保障服务费
			OwnerFeeCapFen:            2500, // 单笔封顶 ¥25
			OwnerFeeMinFen:            0,
			SitterFeeBps:              1500, // 15% 平台技术服务费
			RepeatTier2MinOrders:      1,    // 熟人第 2-3 单
			RepeatTier2OwnerFeeBps:    500,  // 5%
			RepeatTier2SitterFeeBps:   1000, // 10%
			RepeatTier3MinOrders:      3,    // 熟人第 4 单起
			RepeatTier3OwnerFeeBps:    400,  // 4%
			RepeatTier3OwnerFeeCapFen: 990,  // 封顶 ¥9.90
			RepeatTier3SitterFeeBps:   800,  // 8%
			EarlyBirdQuota:            10,
			Active:                    true,
		},
		{
			ID:                        "fee_walking",
			ServiceCategory:           domain.ServiceCategoryWalking,
			OwnerFeeBps:               800,  // 8% 安心保障费（含户外三者险）
			OwnerFeeCapFen:            3000, // 单笔封顶 ¥30
			OwnerFeeMinFen:            400,  // 最低 ¥4 覆盖户外保险底价
			SitterFeeBps:              1500, // 15%
			RepeatTier2MinOrders:      1,
			RepeatTier2OwnerFeeBps:    600,
			RepeatTier2SitterFeeBps:   1000,
			RepeatTier3MinOrders:      3,
			RepeatTier3OwnerFeeBps:    500,
			RepeatTier3OwnerFeeCapFen: 990,
			RepeatTier3SitterFeeBps:   800,
			EarlyBirdQuota:            10,
			Active:                    true,
		},
	}
	for _, rule := range defaults {
		_, err := s.db.Exec(`
			INSERT INTO fee_rules(
				id, service_category, owner_fee_bps, owner_fee_cap_fen, owner_fee_min_fen,
				sitter_fee_bps, repeat_tier2_min_orders, repeat_tier2_owner_fee_bps, repeat_tier2_sitter_fee_bps,
				repeat_tier3_min_orders, repeat_tier3_owner_fee_bps, repeat_tier3_owner_fee_cap_fen,
				repeat_tier3_sitter_fee_bps, early_bird_quota, active, updated_at
			) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
			ON CONFLICT(service_category) DO NOTHING
		`, rule.ID, rule.ServiceCategory, rule.OwnerFeeBps, rule.OwnerFeeCapFen, rule.OwnerFeeMinFen,
			rule.SitterFeeBps, rule.RepeatTier2MinOrders, rule.RepeatTier2OwnerFeeBps, rule.RepeatTier2SitterFeeBps,
			rule.RepeatTier3MinOrders, rule.RepeatTier3OwnerFeeBps, rule.RepeatTier3OwnerFeeCapFen,
			rule.RepeatTier3SitterFeeBps, rule.EarlyBirdQuota, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func normalizeServiceCategory(category string) string {
	switch strings.ToUpper(strings.TrimSpace(category)) {
	case "", domain.ServiceCategoryFeeding:
		return domain.ServiceCategoryFeeding
	case domain.ServiceCategoryWalking:
		return domain.ServiceCategoryWalking
	default:
		return strings.ToUpper(strings.TrimSpace(category))
	}
}

func (s *Store) FeeRules() ([]domain.FeeRule, error) {
	rows, err := s.db.Query(`
		SELECT id, service_category, owner_fee_bps, owner_fee_cap_fen, owner_fee_min_fen,
		       sitter_fee_bps, repeat_tier2_min_orders, repeat_tier2_owner_fee_bps, repeat_tier2_sitter_fee_bps,
		       repeat_tier3_min_orders, repeat_tier3_owner_fee_bps, repeat_tier3_owner_fee_cap_fen,
		       repeat_tier3_sitter_fee_bps, early_bird_quota, active, updated_at
		FROM fee_rules ORDER BY service_category ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []domain.FeeRule{}
	for rows.Next() {
		var rule domain.FeeRule
		var active int
		var updatedAt string
		if err := rows.Scan(
			&rule.ID, &rule.ServiceCategory, &rule.OwnerFeeBps, &rule.OwnerFeeCapFen, &rule.OwnerFeeMinFen,
			&rule.SitterFeeBps, &rule.RepeatTier2MinOrders, &rule.RepeatTier2OwnerFeeBps, &rule.RepeatTier2SitterFeeBps,
			&rule.RepeatTier3MinOrders, &rule.RepeatTier3OwnerFeeBps, &rule.RepeatTier3OwnerFeeCapFen,
			&rule.RepeatTier3SitterFeeBps, &rule.EarlyBirdQuota, &active, &updatedAt,
		); err != nil {
			return nil, err
		}
		rule.Active = active == 1
		rule.UpdatedAt = parseTimestamp(updatedAt)
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (s *Store) UpdateFeeRule(rule domain.FeeRule, now time.Time) (domain.FeeRule, error) {
	category := normalizeServiceCategory(rule.ServiceCategory)
	if category != domain.ServiceCategoryFeeding && category != domain.ServiceCategoryWalking {
		return domain.FeeRule{}, validation("不支持的服务品类")
	}
	if rule.OwnerFeeBps < 0 || rule.OwnerFeeBps > 3000 || rule.SitterFeeBps < 0 || rule.SitterFeeBps > 3000 {
		return domain.FeeRule{}, validation("服务费率需在 0%–30% 之间")
	}
	if rule.OwnerFeeCapFen < 0 || rule.OwnerFeeMinFen < 0 || rule.RepeatTier3OwnerFeeCapFen < 0 {
		return domain.FeeRule{}, validation("费用封顶或保底不能为负")
	}
	if rule.RepeatTier2OwnerFeeBps < 0 || rule.RepeatTier2OwnerFeeBps > 3000 ||
		rule.RepeatTier2SitterFeeBps < 0 || rule.RepeatTier2SitterFeeBps > 3000 ||
		rule.RepeatTier3OwnerFeeBps < 0 || rule.RepeatTier3OwnerFeeBps > 3000 ||
		rule.RepeatTier3SitterFeeBps < 0 || rule.RepeatTier3SitterFeeBps > 3000 {
		return domain.FeeRule{}, validation("复购阶梯费率需在 0%–30% 之间")
	}
	if rule.EarlyBirdQuota < 0 || rule.EarlyBirdQuota > 100 {
		return domain.FeeRule{}, validation("早鸟免佣配额需在 0–100 单之间")
	}
	nowText := timestamp(now)
	res, err := s.db.Exec(`
		UPDATE fee_rules
		SET owner_fee_bps = ?, owner_fee_cap_fen = ?, owner_fee_min_fen = ?,
		    sitter_fee_bps = ?, repeat_tier2_min_orders = ?, repeat_tier2_owner_fee_bps = ?, repeat_tier2_sitter_fee_bps = ?,
		    repeat_tier3_min_orders = ?, repeat_tier3_owner_fee_bps = ?, repeat_tier3_owner_fee_cap_fen = ?,
		    repeat_tier3_sitter_fee_bps = ?, early_bird_quota = ?, updated_at = ?
		WHERE service_category = ?
	`, rule.OwnerFeeBps, rule.OwnerFeeCapFen, rule.OwnerFeeMinFen,
		rule.SitterFeeBps, rule.RepeatTier2MinOrders, rule.RepeatTier2OwnerFeeBps, rule.RepeatTier2SitterFeeBps,
		rule.RepeatTier3MinOrders, rule.RepeatTier3OwnerFeeBps, rule.RepeatTier3OwnerFeeCapFen,
		rule.RepeatTier3SitterFeeBps, rule.EarlyBirdQuota, nowText, category)
	if err != nil {
		return domain.FeeRule{}, err
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return domain.FeeRule{}, notFound("费率规则不存在")
	}
	return s.feeRuleByCategory(s.db, category)
}

type sqlQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

func (s *Store) feeRuleByCategory(q sqlQuerier, category string) (domain.FeeRule, error) {
	category = normalizeServiceCategory(category)
	var rule domain.FeeRule
	var active int
	var updatedAt string
	err := q.QueryRow(`
		SELECT id, service_category, owner_fee_bps, owner_fee_cap_fen, owner_fee_min_fen,
		       sitter_fee_bps, repeat_tier2_min_orders, repeat_tier2_owner_fee_bps, repeat_tier2_sitter_fee_bps,
		       repeat_tier3_min_orders, repeat_tier3_owner_fee_bps, repeat_tier3_owner_fee_cap_fen,
		       repeat_tier3_sitter_fee_bps, early_bird_quota, active, updated_at
		FROM fee_rules WHERE service_category = ? AND active = 1
	`, category).Scan(
		&rule.ID, &rule.ServiceCategory, &rule.OwnerFeeBps, &rule.OwnerFeeCapFen, &rule.OwnerFeeMinFen,
		&rule.SitterFeeBps, &rule.RepeatTier2MinOrders, &rule.RepeatTier2OwnerFeeBps, &rule.RepeatTier2SitterFeeBps,
		&rule.RepeatTier3MinOrders, &rule.RepeatTier3OwnerFeeBps, &rule.RepeatTier3OwnerFeeCapFen,
		&rule.RepeatTier3SitterFeeBps, &rule.EarlyBirdQuota, &active, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FeeRule{}, validation("当前服务品类未配置有效费率规则")
	}
	if err != nil {
		return domain.FeeRule{}, err
	}
	rule.Active = active == 1
	rule.UpdatedAt = parseTimestamp(updatedAt)
	return rule, nil
}

func (s *Store) PreviewPricing(req domain.PricingPreviewRequest) (domain.PricingBreakdown, error) {
	if req.BaseAmountFen < minBidFen {
		return domain.PricingBreakdown{}, validation("基础服务费不能低于 ¥20 底价")
	}
	return s.calculatePricing(s.db, req.ServiceCategory, req.BaseAmountFen, req.OwnerID, req.SitterID)
}

func (s *Store) calculatePricing(q sqlQuerier, category string, baseAmountFen int64, ownerID, sitterID string) (domain.PricingBreakdown, error) {
	category = normalizeServiceCategory(category)
	rule, err := s.feeRuleByCategory(q, category)
	if err != nil {
		return domain.PricingBreakdown{}, err
	}
	if baseAmountFen <= 0 {
		return domain.PricingBreakdown{}, validation("基础服务金额必须大于 0")
	}

	repeatCount := 0
	if ownerID != "" && sitterID != "" {
		if err := q.QueryRow(`
			SELECT COUNT(*) FROM orders
			WHERE owner_id = ? AND student_id = ? AND status IN ('COMPLETED', 'SETTLED')
		`, ownerID, sitterID).Scan(&repeatCount); err != nil {
			return domain.PricingBreakdown{}, err
		}
	}

	earlyBirdEligible := false
	if sitterID != "" {
		var eb, ebQuota, ebUsed int
		err := q.QueryRow(`
			SELECT early_bird, early_bird_quota, early_bird_used
			FROM users WHERE id = ?
		`, sitterID).Scan(&eb, &ebQuota, &ebUsed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.PricingBreakdown{}, err
		}
		if err == nil && eb == 1 && ebUsed < ebQuota {
			earlyBirdEligible = true
		}
	}

	ownerBps := rule.OwnerFeeBps
	ownerCap := rule.OwnerFeeCapFen
	sitterBps := rule.SitterFeeBps
	tierLabel := "首单标准费率"

	if repeatCount >= rule.RepeatTier3MinOrders && rule.RepeatTier3MinOrders > 0 {
		ownerBps = rule.RepeatTier3OwnerFeeBps
		ownerCap = rule.RepeatTier3OwnerFeeCapFen
		sitterBps = rule.RepeatTier3SitterFeeBps
		tierLabel = "熟人长期复购特惠"
	} else if repeatCount >= rule.RepeatTier2MinOrders && rule.RepeatTier2MinOrders > 0 {
		ownerBps = rule.RepeatTier2OwnerFeeBps
		sitterBps = rule.RepeatTier2SitterFeeBps
		tierLabel = "熟人复购降佣"
	}

	ownerFee := baseAmountFen * ownerBps / 10000
	if rule.OwnerFeeMinFen > 0 && ownerFee < rule.OwnerFeeMinFen {
		ownerFee = rule.OwnerFeeMinFen
	}
	if ownerCap > 0 && ownerFee > ownerCap {
		ownerFee = ownerCap
	}

	sitterFee := baseAmountFen * sitterBps / 10000
	earlyBirdApplied := false
	if earlyBirdEligible {
		sitterBps = 0
		sitterFee = 0
		earlyBirdApplied = true
		tierLabel = "早鸟宠护师 0 佣金"
	}

	ownerPay := baseAmountFen + ownerFee
	sitterPayout := baseAmountFen - sitterFee
	platformRevenue := ownerFee + sitterFee

	if ownerPay != sitterPayout+platformRevenue || sitterPayout < 0 {
		return domain.PricingBreakdown{}, conflict("费用试算一致性校验失败")
	}

	return domain.PricingBreakdown{
		ServiceCategory:    category,
		BaseAmountFen:      baseAmountFen,
		OwnerFeeFen:        ownerFee,
		OwnerPayFen:        ownerPay,
		SitterFeeFen:       sitterFee,
		SitterPayoutFen:    sitterPayout,
		PlatformRevenueFen: platformRevenue,
		OwnerFeeBps:        ownerBps,
		OwnerFeeCapFen:     ownerCap,
		SitterFeeBps:       sitterBps,
		RepeatOrderCount:   repeatCount,
		EarlyBirdApplied:   earlyBirdApplied,
		TierLabel:          tierLabel,
		RuleID:             rule.ID,
	}, nil
}

func (s *Store) SetSitterEarlyBird(userID string, enabled bool, quota int, now time.Time) error {
	if quota <= 0 {
		quota = 10
	}
	if quota > 100 {
		return validation("早鸟配额不能超过 100 单")
	}
	flag := 0
	if enabled {
		flag = 1
	}
	res, err := s.db.Exec(`
		UPDATE users SET early_bird = ?, early_bird_quota = ?, updated_at = ?
		WHERE id = ?
	`, flag, quota, timestamp(now), userID)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return notFound("用户不存在")
	}
	return nil
}

func (s *Store) UpdateSitterProfile(userID string, req domain.UpdateSitterProfileRequest, now time.Time) (domain.Student, error) {
	if _, err := s.userByID(userID); err != nil {
		return domain.Student{}, err
	}
	intro := strings.TrimSpace(req.Intro)
	if len([]rune(intro)) > 200 {
		return domain.Student{}, validation("个人简介不能超过 200 字")
	}
	categories := []string{}
	for _, cat := range req.AcceptedCategories {
		norm := normalizeServiceCategory(cat)
		if norm != domain.ServiceCategoryFeeding && norm != domain.ServiceCategoryWalking {
			return domain.Student{}, validation("不支持的服务品类：" + cat)
		}
		if !contains(categories, norm) {
			categories = append(categories, norm)
		}
	}
	if len(categories) == 0 {
		categories = []string{domain.ServiceCategoryFeeding, domain.ServiceCategoryWalking}
	}
	maxWeight := req.MaxDogWeightKG
	if maxWeight <= 0 {
		maxWeight = maxWalkDogWeightKG
	}
	if maxWeight > maxWalkDogWeightKG {
		return domain.Student{}, validation("首期上门遛狗仅支持 15kg 以下中小型犬")
	}
	if _, err := s.db.Exec(`
		UPDATE users
		SET intro = ?, accepted_categories_json = ?, max_dog_weight_kg = ?, updated_at = ?
		WHERE id = ?
	`, intro, marshalJSON(categories), maxWeight, timestamp(now), userID); err != nil {
		return domain.Student{}, err
	}
	return s.StudentProfileAt(userID, now)
}

func (s *Store) NearbySitters(lat, lng, radiusKM float64, category string, now time.Time) ([]domain.Student, error) {
	if err := s.expireStudentVerifications(now); err != nil {
		return nil, err
	}
	origin := geo.Point{Latitude: lat, Longitude: lng}
	if !geo.Valid(origin) {
		return nil, validation("请提供有效的位置坐标")
	}
	if radiusKM <= 0 || radiusKM > geo.MaxDispatchRadiusKM {
		radiusKM = geo.DefaultDispatchRadius
	}
	category = strings.TrimSpace(category)
	if category != "" {
		category = normalizeServiceCategory(category)
	}

	rows, err := s.db.Query(`
		SELECT ` + userSelectColumns + `
		FROM users
		WHERE account_status = 'ACTIVE' AND owner_verified = 1
		  AND service_latitude <> 0 AND service_longitude <> 0
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sitters := []domain.Student{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		sitterPoint := geo.Point{Latitude: user.ServiceLatitude, Longitude: user.ServiceLongitude}
		if !geo.Valid(sitterPoint) {
			continue
		}
		dist := geo.DistanceKM(origin, sitterPoint)
		effectiveRadius := math.Min(radiusKM, user.ServiceRadiusKM)
		if effectiveRadius <= 0 {
			effectiveRadius = radiusKM
		}
		if dist > effectiveRadius {
			continue
		}
		if category != "" && !contains(user.AcceptedCategories, category) {
			continue
		}
		verification := "实名核验"
		if studentVerificationActive(user, now) {
			verification = "实名+高校学籍徽章"
		}
		ebRemaining := 0
		if user.EarlyBird && user.EarlyBirdQuota > user.EarlyBirdUsed {
			ebRemaining = user.EarlyBirdQuota - user.EarlyBirdUsed
		}
		sitters = append(sitters, domain.Student{
			ID: user.ID, Name: user.Name, Avatar: user.Avatar, Rating: user.Rating,
			DoneCount: user.DoneCount, DistanceKM: geo.RoundKM(dist), Intro: user.Intro,
			Verified: true, Verification: verification, VerificationStatus: user.StudentStatus,
			School: user.School, ServiceRadius: user.ServiceRadiusKM, LocationEnabled: true,
			EarlyBird: user.EarlyBird, EarlyBirdRemaining: ebRemaining,
			AcceptedCategories: user.AcceptedCategories, MaxDogWeightKG: user.MaxDogWeightKG,
			Badges: computeSitterBadges(user, now),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(sitters, func(i, j int) bool {
		if sitters[i].Rating != sitters[j].Rating {
			return sitters[i].Rating > sitters[j].Rating
		}
		if sitters[i].DoneCount != sitters[j].DoneCount {
			return sitters[i].DoneCount > sitters[j].DoneCount
		}
		return sitters[i].DistanceKM < sitters[j].DistanceKM
	})
	return sitters, nil
}

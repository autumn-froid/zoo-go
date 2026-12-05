package store

import (
	"database/sql"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/geo"
)

const (
	matchPrimaryRadiusKM  = 5.0
	matchExpandedRadiusKM = 10.0
	matchTargetCount      = 5
)

func (s *Store) OwnerAddress(ownerID string) (*domain.OwnerAddress, error) {
	if _, err := s.userByID(ownerID); err != nil {
		return nil, err
	}
	return s.defaultAddress(ownerID)
}

func (s *Store) SaveOwnerAddress(ownerID string, req domain.SaveOwnerAddressRequest, now time.Time) (domain.OwnerAddress, error) {
	if _, err := s.userByID(ownerID); err != nil {
		return domain.OwnerAddress{}, err
	}
	community := strings.TrimSpace(req.Community)
	detail := strings.TrimSpace(req.Detail)
	locationName := strings.TrimSpace(req.LocationName)
	if locationName == "" {
		locationName = community
	}
	if community == "" {
		community = locationName
	}
	if community == "" {
		return domain.OwnerAddress{}, validation("请填写小区或位置名称")
	}
	if detail == "" {
		return domain.OwnerAddress{}, validation("请填写详细门牌信息")
	}
	point := geo.Point{Latitude: req.Latitude, Longitude: req.Longitude}
	if !geo.Valid(point) {
		return domain.OwnerAddress{}, validation("请先在地图中选择有效位置坐标")
	}
	encDetail, err := s.encryptPII(piiScopeAddressDetail, detail)
	if err != nil {
		return domain.OwnerAddress{}, err
	}
	encLocName, err := s.encryptPII(piiScopeAddressName, locationName)
	if err != nil {
		return domain.OwnerAddress{}, err
	}
	if _, err := s.db.Exec(`
		INSERT INTO owner_addresses(owner_id, community, detail, location_name, latitude, longitude, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(owner_id) DO UPDATE SET
			community = excluded.community,
			detail = excluded.detail,
			location_name = excluded.location_name,
			latitude = excluded.latitude,
			longitude = excluded.longitude,
			updated_at = excluded.updated_at
	`, ownerID, community, encDetail, encLocName, point.Latitude, point.Longitude, timestamp(now)); err != nil {
		return domain.OwnerAddress{}, err
	}
	return domain.OwnerAddress{
		Community:    community,
		Detail:       detail,
		LocationName: locationName,
		Latitude:     point.Latitude,
		Longitude:    point.Longitude,
	}, nil
}

// MatchSitters matches verified pet nurses around the user's address:
// 1. Prioritize nurses within 5 km.
// 2. If fewer than 5 nurses are found, expand to 10 km.
// 3. Return up to 5 selectable nurses with ratings, order counts, reviews,
//    distance, and one system-recommended highlight with explanation.
func (s *Store) MatchSitters(lat, lng float64, category string, now time.Time) (domain.SitterMatchResult, error) {
	if err := s.expireStudentVerifications(now); err != nil {
		return domain.SitterMatchResult{}, err
	}
	origin := geo.Point{Latitude: lat, Longitude: lng}
	if !geo.Valid(origin) {
		return domain.SitterMatchResult{}, validation("请提供有效的位置坐标")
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
		return domain.SitterMatchResult{}, err
	}
	defer rows.Close()

	type candidate struct {
		sitter domain.MatchedSitter
		score  float64
		in5KM  bool
	}
	var within5 []candidate
	var within10 []candidate

	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return domain.SitterMatchResult{}, err
		}
		sitterPoint := geo.Point{Latitude: user.ServiceLatitude, Longitude: user.ServiceLongitude}
		if !geo.Valid(sitterPoint) {
			continue
		}
		if category != "" && !contains(user.AcceptedCategories, category) {
			continue
		}
		dist := geo.DistanceKM(origin, sitterPoint)
		if dist > matchExpandedRadiusKM {
			continue
		}
		in5 := dist <= matchPrimaryRadiusKM
		tier := "10km"
		if in5 {
			tier = "5km"
		}
		badges := computeSitterBadges(user, now)
		score := computeMatchScore(user.Rating, user.DoneCount, dist, len(badges), in5)
		ms := domain.MatchedSitter{
			ID:                 user.ID,
			Name:               user.Name,
			Avatar:             user.Avatar,
			Rating:             user.Rating,
			DoneCount:          user.DoneCount,
			DistanceKM:         geo.RoundKM(dist),
			DistanceTier:       tier,
			Intro:              user.Intro,
			School:             user.School,
			Badges:             badges,
			AcceptedCategories: user.AcceptedCategories,
			Reviews:            []domain.SitterReviewSnippet{},
		}
		if in5 {
			within5 = append(within5, candidate{sitter: ms, score: score, in5KM: true})
		} else {
			within10 = append(within10, candidate{sitter: ms, score: score, in5KM: false})
		}
	}
	if err := rows.Err(); err != nil {
		return domain.SitterMatchResult{}, err
	}
	rows.Close()

	sortCandidates := func(list []candidate) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].score != list[j].score {
				return list[i].score > list[j].score
			}
			if list[i].sitter.DistanceKM != list[j].sitter.DistanceKM {
				return list[i].sitter.DistanceKM < list[j].sitter.DistanceKM
			}
			return list[i].sitter.DoneCount > list[j].sitter.DoneCount
		})
	}
	sortCandidates(within5)
	sortCandidates(within10)

	selected := make([]candidate, 0, matchTargetCount)
	for _, c := range within5 {
		if len(selected) >= matchTargetCount {
			break
		}
		selected = append(selected, c)
	}
	expanded := false
	searchRadius := int(matchPrimaryRadiusKM)
	if len(selected) < matchTargetCount && len(within10) > 0 {
		expanded = true
		searchRadius = int(matchExpandedRadiusKM)
		for _, c := range within10 {
			if len(selected) >= matchTargetCount {
				break
			}
			selected = append(selected, c)
		}
	}

	sitters := make([]domain.MatchedSitter, 0, len(selected))
	for idx, c := range selected {
		item := c.sitter
		if reviews, revErr := s.sitterReviewSnippets(item.ID, 2); revErr == nil {
			item.Reviews = reviews
		}
		if idx == 0 {
			item.Recommended = true
			item.RecommendReason = buildRecommendReason(item)
		}
		sitters = append(sitters, item)
	}

	summary := fmt.Sprintf("已按你的地址优先匹配 5km 内，为你精选 %d 位宠护师", len(sitters))
	if expanded {
		summary = fmt.Sprintf("5km 内不足 5 位，已自动扩展至 10km，为你精选 %d 位宠护师", len(sitters))
	} else if len(sitters) == 0 {
		summary = "周边 10km 内暂无在线宠护师，请稍后重试或调整服务地址"
	}

	return domain.SitterMatchResult{
		SearchRadiusKM: searchRadius,
		ExpandedTo10KM: expanded,
		MatchSummary:   summary,
		Sitters:        sitters,
	}, nil
}

func computeMatchScore(rating float64, doneCount int, distKM float64, badgeCount int, in5KM bool) float64 {
	effectiveRating := rating
	if effectiveRating <= 0 {
		effectiveRating = 4.6
	}
	proximity := math.Max(0, 10.0-distKM) * 2.2
	experience := math.Min(float64(doneCount), 60.0) * 0.35
	tierBonus := 0.0
	if in5KM {
		tierBonus = 6.0
	}
	return effectiveRating*10.0 + experience + proximity + float64(badgeCount)*1.8 + tierBonus
}

func buildRecommendReason(s domain.MatchedSitter) string {
	parts := []string{}
	if s.DistanceKM <= 2.5 {
		parts = append(parts, fmt.Sprintf("离你最近（约 %.1fkm）", s.DistanceKM))
	} else {
		parts = append(parts, fmt.Sprintf("距离约 %.1fkm", s.DistanceKM))
	}
	if s.Rating >= 4.8 {
		parts = append(parts, fmt.Sprintf("服务评分 %.1f 高口碑", s.Rating))
	} else if s.Rating > 0 {
		parts = append(parts, fmt.Sprintf("服务评分 %.1f", s.Rating))
	}
	if s.DoneCount >= 10 {
		parts = append(parts, fmt.Sprintf("已累计完成 %d 单照护", s.DoneCount))
	} else if s.DoneCount > 0 {
		parts = append(parts, fmt.Sprintf("已完成 %d 单照护", s.DoneCount))
	}
	if len(parts) == 0 {
		return "综合距离与认证资质表现最优，系统优先推荐"
	}
	return "系统推荐：" + strings.Join(parts, " · ")
}

func (s *Store) sitterReviewSnippets(sitterID string, limit int) ([]domain.SitterReviewSnippet, error) {
	if limit <= 0 {
		limit = 2
	}
	rows, err := s.db.Query(`
		SELECT COALESCE(u.name, '宠友'), r.stars, r.comment, r.created_at
		FROM reviews r
		LEFT JOIN users u ON u.id = r.reviewer_id
		WHERE r.reviewee_id = ? AND r.role = 'OWNER' AND TRIM(r.comment) <> ''
		ORDER BY r.created_at DESC
		LIMIT ?
	`, sitterID, limit)
	if err != nil {
		return []domain.SitterReviewSnippet{}, err
	}
	defer rows.Close()
	out := []domain.SitterReviewSnippet{}
	for rows.Next() {
		var name, comment, createdRaw string
		var stars int
		if err := rows.Scan(&name, &stars, &comment, &createdRaw); err != nil {
			return nil, err
		}
		created := parseTimestamp(createdRaw)
		dateText := ""
		if !created.IsZero() {
			dateText = created.Format("01-02")
		}
		out = append(out, domain.SitterReviewSnippet{
			ReviewerName: maskReviewerName(name),
			Stars:        stars,
			Comment:      comment,
			DateText:     dateText,
		})
	}
	return out, rows.Err()
}

func maskReviewerName(name string) string {
	r := []rune(strings.TrimSpace(name))
	if len(r) == 0 {
		return "邻里宠友"
	}
	if len(r) <= 2 {
		return string(r[0]) + "同学"
	}
	return string(r[0]) + "*" + string(r[len(r)-1])
}

type dailyWeatherSample struct {
	Weather      string
	TemperatureC int
	HumidityPct  int
}

func deterministicDailyWeather(address *domain.OwnerAddress, now time.Time) dailyWeatherSample {
	dateKey := now.Format("2006-01-02")
	latBucket := 400
	lngBucket := 1163
	if address != nil && address.Latitude != 0 && address.Longitude != 0 {
		latBucket = int(math.Round(address.Latitude * 10))
		lngBucket = int(math.Round(address.Longitude * 10))
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(fmt.Sprintf("%s:%d:%d", dateKey, latBucket, lngBucket)))
	seed := int(h.Sum32())

	month := now.Month()
	var presets []dailyWeatherSample
	switch {
	case month == time.December || month == time.January || month == time.February:
		presets = []dailyWeatherSample{
			{Weather: "晴朗微风", TemperatureC: 4, HumidityPct: 32},
			{Weather: "多云偏干", TemperatureC: 2, HumidityPct: 38},
			{Weather: "晴间多云", TemperatureC: 6, HumidityPct: 40},
			{Weather: "阴有小雨夹雪", TemperatureC: 1, HumidityPct: 68},
		}
	case month >= time.June && month <= time.August:
		presets = []dailyWeatherSample{
			{Weather: "晴热阳光", TemperatureC: 31, HumidityPct: 54},
			{Weather: "多云闷热", TemperatureC: 29, HumidityPct: 74},
			{Weather: "阵雨转晴", TemperatureC: 26, HumidityPct: 78},
			{Weather: "晴间多云", TemperatureC: 30, HumidityPct: 48},
		}
	default:
		presets = []dailyWeatherSample{
			{Weather: "晴转多云", TemperatureC: 19, HumidityPct: 44},
			{Weather: "温暖晴朗", TemperatureC: 22, HumidityPct: 42},
			{Weather: "微雨清凉", TemperatureC: 16, HumidityPct: 73},
			{Weather: "多云舒适", TemperatureC: 20, HumidityPct: 52},
		}
	}
	return presets[seed%len(presets)]
}

func buildDailyPetTips(address *domain.OwnerAddress, pets []domain.Pet, now time.Time) (*domain.DailyPetTip, []domain.DailyPetTip) {
	w := deterministicDailyWeather(address, now)
	dateStr := now.Format("2006-01-02")

	makeTip := func(petID, petName, species string) domain.DailyPetTip {
		isDog := strings.Contains(species, "狗") || strings.Contains(strings.ToLower(species), "dog")
		kind := "猫"
		if isDog {
			kind = "狗"
		}
		var title, tip string
		var tags []string
		if !isDog {
			// Cat-specific weather/temperature/humidity tip
			switch {
			case w.HumidityPct <= 42:
				title = "今日干燥，记得多帮喵星人补水"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%% 偏干，猫咪容易口渴和起静电。建议多换一次温凉流动水、适当加一点主食罐头，梳毛时可轻喷去静电水。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"补水提醒", "防静电梳毛"}
			case w.HumidityPct >= 68:
				title = "空气偏潮，留意猫砂盆与毛发干爽"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%%，猫砂易结块返潮、猫咪容易闷出猫癣。建议及时清理猫砂并保持室内微通风，让小猫睡在干燥软垫上。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"猫砂防潮", "皮肤护理"}
			case w.TemperatureC >= 28:
				title = "气温偏高，帮猫咪留好凉爽角落"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%%，猫咪汗腺少怕闷热。出门前把室内空调保持在 26°C 左右、拉半边窗帘，并准备两碗新鲜凉白开。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"防暑降温", "充足饮水"}
			case w.TemperatureC <= 10:
				title = "天气偏凉，给猫咪留个暖呼呼的小窝"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%%，降温容易引起猫咪肠胃着凉。可以把猫窝挪到能晒太阳且避风的位置，饮水换成接近室温的温水更贴心。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"暖窝避风", "温水护胃"}
			default:
				title = "气候舒爽，很适合开窗晒晒太阳"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%% 非常舒服，记得检查好纱窗锁扣，让毛孩子安心晒太阳，顺手逗猫互动 15 分钟消耗精力。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"纱窗安全", "轻松互动"}
			}
		} else {
			// Dog-specific weather/temperature/humidity tip
			switch {
			case w.HumidityPct >= 68:
				title = "湿润天气遛弯，回家记得擦干小脚垫"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%%，地面偏潮。遛狗回家后用干毛巾彻底擦干爪缝和肚皮，防止趾间炎，也可以在家多玩 10 分钟嗅闻游戏。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"擦干爪缝", "防趾间炎"}
			case w.TemperatureC >= 28:
				title = "地面升温快，建议错开正午遛狗"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%%，正午柏油路容易烫伤肉垫。建议选早晚凉爽时段牵绳散步，随身带便携水壶帮狗狗少量多次补水。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"早晚遛弯", "肉垫防烫"}
			case w.TemperatureC <= 10:
				title = "气温偏低，中小型犬出门注意保暖"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%% 偏冷，短毛或小型犬出门可穿上轻便小衣服，遛弯时长控制在 20–30 分钟，回家及时清理爪垫防干裂。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"出门保暖", "护爪保湿"}
			case w.HumidityPct <= 42:
				title = "天气清爽偏干，遛弯别忘带饮水"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%%，干燥天气狗狗跑动后容易口渴。散步时带上小水杯，回家顺手擦拭鼻头和爪垫保持润泽。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"随身补水", "护爪润泽"}
			default:
				title = "天气刚刚好，最适合出门撒欢散步"
				tip = fmt.Sprintf("今天%s %d°C、湿度 %d%% 体感很舒适，牵好牵引绳带狗狗去小区步道慢走 30 分钟，顺便补充温水与小零食奖励。", w.Weather, w.TemperatureC, w.HumidityPct)
				tags = []string{"舒适遛狗", "牵绳出行"}
			}
		}
		return domain.DailyPetTip{
			Date:         dateStr,
			PetID:        petID,
			PetName:      petName,
			Species:      kind,
			Weather:      w.Weather,
			TemperatureC: w.TemperatureC,
			HumidityPct:  w.HumidityPct,
			Title:        title,
			Tip:          tip,
			Tags:         tags,
		}
	}

	if len(pets) == 0 {
		fallback := makeTip("", "毛孩子", "猫")
		return &fallback, []domain.DailyPetTip{fallback}
	}
	tips := make([]domain.DailyPetTip, 0, len(pets))
	for _, p := range pets {
		tips = append(tips, makeTip(p.ID, p.Name, p.Species))
	}
	first := tips[0]
	return &first, tips
}

func (s *Store) activeServiceTrack(tasks []domain.TaskView, address *domain.OwnerAddress) *domain.ActiveServiceTrack {
	for _, task := range tasks {
		if task.Status != domain.TaskInService && task.Status != domain.TaskPendingConfirm {
			continue
		}
		if task.OrderID == "" || task.Winner == nil {
			continue
		}
		var homeLat, homeLng float64
		if address != nil && address.Latitude != 0 && address.Longitude != 0 {
			homeLat = address.Latitude
			homeLng = address.Longitude
		}
		var taskLat, taskLng float64
		_ = s.db.QueryRow(`SELECT latitude, longitude FROM tasks WHERE id = ?`, task.ID).Scan(&taskLat, &taskLng)
		if taskLat != 0 && taskLng != 0 {
			homeLat, homeLng = taskLat, taskLng
		}
		var sitterLat, sitterLng float64
		var checkedInAtRaw sql.NullString
		_ = s.db.QueryRow(`SELECT service_latitude, service_longitude FROM users WHERE id = ?`, task.Winner.ID).Scan(&sitterLat, &sitterLng)
		_ = s.db.QueryRow(`SELECT check_in_at FROM orders WHERE id = ?`, task.OrderID).Scan(&checkedInAtRaw)
		var checkLat, checkLng float64
		_ = s.db.QueryRow(`
			SELECT COALESCE(check_in_lat, 0), COALESCE(check_in_lng, 0)
			FROM task_visits
			WHERE task_id = ? AND check_in_lat <> 0 AND check_in_lng <> 0
			ORDER BY day_index DESC
			LIMIT 1
		`, task.ID).Scan(&checkLat, &checkLng)
		if checkLat != 0 && checkLng != 0 {
			sitterLat, sitterLng = checkLat, checkLng
		}
		if homeLat == 0 || homeLng == 0 {
			homeLat, homeLng = 39.9998, 116.3269
		}
		if sitterLat == 0 || sitterLng == 0 {
			sitterLat, sitterLng = homeLat+0.0018, homeLng+0.0021
		}
		dist := geo.RoundKM(geo.DistanceKM(
			geo.Point{Latitude: homeLat, Longitude: homeLng},
			geo.Point{Latitude: sitterLat, Longitude: sitterLng},
		))
		progress := 65
		statusText := "服务进行中"
		stepText := "宠护师已到场签到，正在按清单照护毛孩子"
		if task.Status == domain.TaskPendingConfirm {
			progress = 90
			statusText = "待你验收"
			stepText = "已上传现场照片凭证，等待你确认验收"
		}
		categoryLabel := "上门喂养"
		if task.ServiceCategory == domain.ServiceCategoryWalking {
			categoryLabel = "上门遛狗"
		}
		var checkedInAt *time.Time
		if checkedInAtRaw.Valid && strings.TrimSpace(checkedInAtRaw.String) != "" {
			if t := parseTimestamp(checkedInAtRaw.String); !t.IsZero() {
				checkedInAt = &t
			}
		}
		return &domain.ActiveServiceTrack{
			OrderID:          task.OrderID,
			TaskID:           task.ID,
			Status:           task.Status,
			StatusText:       statusText,
			PetName:          task.Pet.Name,
			PetImage:         task.Pet.Image,
			CategoryLabel:    categoryLabel,
			SitterID:         task.Winner.ID,
			SitterName:       task.Winner.Name,
			SitterAvatar:     task.Winner.Avatar,
			HomeLatitude:     homeLat,
			HomeLongitude:    homeLng,
			SitterLatitude:   sitterLat,
			SitterLongitude:  sitterLng,
			DistanceKM:       dist,
			ProgressPercent:  progress,
			ProgressStepText: stepText,
			CheckedInAt:      checkedInAt,
		}
	}
	return nil
}

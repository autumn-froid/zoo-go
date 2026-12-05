package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"zoo-go/internal/agreement"
	"zoo-go/internal/domain"
	"zoo-go/internal/geo"
)

// Transaction invariant: the store pins a single pooled connection
// (SetMaxOpenConns(1) in NewWithOptions). An open *sql.Tx owns that connection,
// so Store helpers that query s.db (taskByID, taskView, userByID,
// communityPostByID, ...) must never be called while a transaction is open: they
// would block forever waiting for the connection and deadlock the whole API.
// Use tx-based helpers, or end the transaction first (see rollbackIdempotentTx
// for the idempotent early-return branches).

// rollbackIdempotentTx ends the current transaction before an idempotent result
// is hydrated through s.db-based helpers. The caller's deferred rollback then
// becomes a no-op (sql.ErrTxDone is ignored).
func rollbackIdempotentTx(tx *sql.Tx) error {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return err
	}
	return nil
}

func (s *Store) PublishTask(req domain.PublishTaskRequest, now time.Time) (domain.TaskView, error) {
	owner, err := s.userByID(req.OwnerID)
	if err != nil {
		return domain.TaskView{}, err
	}
	if !owner.OwnerVerified {
		return domain.TaskView{}, forbidden("请先完成 18+ 实名认证后再发布任务")
	}
	category := normalizeServiceCategory(req.ServiceCategory)
	if category != domain.ServiceCategoryFeeding && category != domain.ServiceCategoryWalking {
		return domain.TaskView{}, validation("不支持的服务品类：" + req.ServiceCategory)
	}
	petIDs := nonEmptyStrings(req.PetIDs)
	if len(petIDs) == 0 && strings.TrimSpace(req.PetID) != "" {
		petIDs = []string{strings.TrimSpace(req.PetID)}
	}
	if len(petIDs) == 0 {
		return domain.TaskView{}, validation("请选择有效的宠物")
	}
	if len(petIDs) > 3 {
		return domain.TaskView{}, validation("单次任务最多选择 3 只宠物，超出请联系客服")
	}
	pets := make([]domain.Pet, 0, len(petIDs))
	petSnapshots := make([]domain.PetSnapshot, 0, len(petIDs))
	seenPets := map[string]bool{}
	hasDog := false
	for _, pid := range petIDs {
		if seenPets[pid] {
			continue
		}
		seenPets[pid] = true
		p, err := s.petByOwner(pid, req.OwnerID)
		if err != nil {
			return domain.TaskView{}, err
		}
		if p.Species == "狗" {
			hasDog = true
		}
		pets = append(pets, p)
		petSnapshots = append(petSnapshots, snapshotPet(p))
	}
	primaryPet := pets[0]
	if category == domain.ServiceCategoryWalking {
		if !hasDog {
			return domain.TaskView{}, validation("上门遛狗服务需选择狗狗宠物档案")
		}
		if req.DogWeightKG < 0 || req.DogWeightKG > maxWalkDogWeightKG {
			return domain.TaskView{}, validation("首期上门遛狗仅支持 15kg 及以下温顺中小型犬")
		}
		if req.WalkDurationMin == 0 {
			req.WalkDurationMin = 30
		}
		if req.WalkDurationMin != 30 && req.WalkDurationMin != 45 && req.WalkDurationMin != 60 {
			return domain.TaskView{}, validation("遛狗时长仅支持 30 / 45 / 60 分钟")
		}
	}
	if len(req.Services) == 0 {
		return domain.TaskView{}, validation("请至少选择一项服务")
	}
	allowedServices := serviceTypes
	if category == domain.ServiceCategoryWalking {
		allowedServices = walkingServiceTypes
	}
	for _, service := range req.Services {
		if !contains(allowedServices, service) {
			return domain.TaskView{}, validation("包含不支持的服务项目：" + service)
		}
	}
	if !contains(timeWindows, req.TimeWindow) {
		return domain.TaskView{}, validation("请选择有效的服务时段")
	}
	if req.Mode != domain.ModeBid && req.Mode != domain.ModeFixed && req.Mode != domain.ModeDirect {
		return domain.TaskView{}, validation("请选择竞价、一口价或指定直约模式")
	}
	visitDays := req.VisitDays
	if visitDays == 0 {
		visitDays = 1
	}
	if visitDays < 1 || visitDays > maxVisitDays {
		return domain.TaskView{}, validation("连续预约天数需在 1–7 天之间")
	}
	targetSitterID := strings.TrimSpace(req.TargetSitterID)
	if req.Mode == domain.ModeDirect {
		if targetSitterID == "" {
			return domain.TaskView{}, validation("指定直约模式必须选择宠护师")
		}
		if targetSitterID == req.OwnerID {
			return domain.TaskView{}, validation("不能指定自己作为宠护师")
		}
		sitter, err := s.userByID(targetSitterID)
		if err != nil {
			return domain.TaskView{}, validation("指定的宠护师不存在")
		}
		if !sitter.OwnerVerified {
			return domain.TaskView{}, conflict("该宠护师尚未完成实名认证")
		}
		if !contains(sitter.AcceptedCategories, category) {
			return domain.TaskView{}, conflict("该宠护师暂未开启该服务品类")
		}
	}
	if req.BudgetFen < budgetMinFen || req.BudgetFen > budgetMaxFen {
		return domain.TaskView{}, validation(fmt.Sprintf("预算需在 ¥%d–¥%d 之间", budgetMinFen/100, budgetMaxFen/100))
	}
	if !req.SafetyConfirmed || !req.AgreementAccepted {
		return domain.TaskView{}, validation("请确认宠物安全情况并同意服务协议")
	}
	if err := agreement.Validate(agreement.RoleOwner, req.AgreementVersion, req.AgreementItems); err != nil {
		return domain.TaskView{}, validation("请逐项阅读并同意当前版本的宠物照护服务协议")
	}
	areas, err := s.serviceAreaNames()
	if err != nil {
		return domain.TaskView{}, err
	}
	community := strings.TrimSpace(req.Community)
	if community == "" && len(areas) > 0 {
		community = areas[0]
	}
	if !contains(areas, community) {
		return domain.TaskView{}, validation("当前地址不在开放服务区")
	}
	locationPoint := geo.Point{Latitude: req.Latitude, Longitude: req.Longitude}
	if !geo.Valid(locationPoint) {
		return domain.TaskView{}, validation("请在地图中选择服务地址位置")
	}
	locationName := strings.TrimSpace(req.LocationName)
	if locationName == "" {
		locationName = community
	}
	if len([]rune(locationName)) > 120 {
		return domain.TaskView{}, validation("地址位置名称不能超过 120 字")
	}
	addressDetail := strings.TrimSpace(req.AddressDetail)
	if addressDetail == "" {
		saved, err := s.defaultAddress(req.OwnerID)
		if err != nil {
			return domain.TaskView{}, err
		}
		if saved != nil {
			addressDetail = saved.Detail
		}
	}
	if addressDetail == "" || len([]rune(addressDetail)) > 120 {
		return domain.TaskView{}, validation("请填写有效门牌地址，最多 120 字")
	}
	startDate, err := time.ParseInLocation("2006-01-02", req.ServiceDate, now.Location())
	if err != nil {
		return domain.TaskView{}, validation("服务日期格式不正确")
	}
	windowStart := strings.Split(req.TimeWindow, "-")[0]
	startAt, err := time.ParseInLocation("2006-01-02 15:04", req.ServiceDate+" "+windowStart, now.Location())
	if err != nil {
		return domain.TaskView{}, validation("服务时段格式不正确")
	}
	if startAt.Before(now.Add(6*time.Hour)) || startAt.After(now.AddDate(0, 0, 14)) {
		return domain.TaskView{}, validation("预约需至少提前 6 小时，且在 14 天内")
	}
	if req.BidDurationMin == 0 {
		req.BidDurationMin = 60
	}
	if !contains([]string{"15", "30", "60", "120", "720"}, fmt.Sprint(req.BidDurationMin)) {
		return domain.TaskView{}, validation("竞价时长无效")
	}
	deadline := now.Add(time.Duration(req.BidDurationMin) * time.Minute)
	if !deadline.Before(startAt) {
		return domain.TaskView{}, validation("竞价截止时间必须早于服务开始时间")
	}
	dateText := strings.TrimSpace(req.ServiceDateText)
	if dateText == "" {
		weekdays := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
		dateText = fmt.Sprintf("%s %s", startDate.Format("01-02"), weekdays[startDate.Weekday()])
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "请按清单完成照护并拍照反馈。"
	}
	if len([]rune(note)) > 300 {
		return domain.TaskView{}, validation("备注不能超过 300 字")
	}
	services := nonEmptyStrings(req.Services)
	task := domain.Task{
		ID: newID("task"), OwnerID: req.OwnerID, PetID: primaryPet.ID, PetIDs: petIDs,
		Pet: petSnapshots[0], Pets: petSnapshots, ServiceCategory: category,
		Mode: req.Mode, Status: domain.TaskBidding, BudgetFen: req.BudgetFen,
		ServiceDate: req.ServiceDate, ServiceDateText: dateText, VisitDays: visitDays, TimeWindow: req.TimeWindow, StartAt: startAt,
		Services: services, WalkDurationMin: req.WalkDurationMin, DogWeightKG: req.DogWeightKG, TargetSitterID: targetSitterID,
		Community: community, AddressMasked: community + " · 门牌成交后可见",
		LocationName: locationName, Latitude: locationPoint.Latitude, Longitude: locationPoint.Longitude,
		AddressDetail: addressDetail, Note: note, Checklist: append([]string(nil), services...),
		BidDeadlineAt: deadline, Photos: []string{}, Version: 1, CreatedAt: now,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	encryptedLocationName, err := s.encryptPII(piiScopeTaskLocation, task.LocationName)
	if err != nil {
		return domain.TaskView{}, err
	}
	encryptedAddressDetail, err := s.encryptPII(piiScopeTaskAddress, task.AddressDetail)
	if err != nil {
		return domain.TaskView{}, err
	}
	encryptedOwnerDetail, err := s.encryptPII(piiScopeAddressDetail, addressDetail)
	if err != nil {
		return domain.TaskView{}, err
	}
	encryptedAddressName, err := s.encryptPII(piiScopeAddressName, locationName)
	if err != nil {
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`
		INSERT INTO tasks(id, owner_id, pet_id, pet_ids_json, pet_snapshot, pets_snapshot, service_category, mode, status, budget_fen, price_fen,
		                  service_date, service_date_text, visit_days, time_window, start_at, services_json,
		                  walk_duration_min, dog_weight_kg, target_sitter_id,
		                  community, location_name, latitude, longitude, address_masked, address_detail, note, checklist_json,
		                  bid_deadline_at, pay_deadline_at, winner_bid_id, order_id, photos_json,
		                  rated, version, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, '', '', '[]', 0, 1, ?)
	`, task.ID, task.OwnerID, task.PetID, marshalJSON(task.PetIDs), marshalJSON(task.Pet), marshalJSON(task.Pets),
		task.ServiceCategory, task.Mode, task.Status, task.BudgetFen,
		task.ServiceDate, task.ServiceDateText, task.VisitDays, task.TimeWindow, timestamp(task.StartAt),
		marshalJSON(task.Services), task.WalkDurationMin, task.DogWeightKG, task.TargetSitterID,
		task.Community, encryptedLocationName, task.Latitude, task.Longitude,
		task.AddressMasked, encryptedAddressDetail, task.Note,
		marshalJSON(task.Checklist), timestamp(task.BidDeadlineAt), timestamp(task.CreatedAt)); err != nil {
		return domain.TaskView{}, err
	}
	for day := 1; day <= task.VisitDays; day++ {
		visitDate := startDate.AddDate(0, 0, day-1).Format("2006-01-02")
		if _, err := tx.Exec(`
			INSERT INTO task_visits(id, task_id, order_id, day_index, visit_date, time_window, status)
			VALUES(?, ?, '', ?, ?, ?, 'PENDING')
		`, newID("visit"), task.ID, day, visitDate, task.TimeWindow); err != nil {
			return domain.TaskView{}, err
		}
	}
	if _, err := tx.Exec(`
		INSERT INTO owner_addresses(owner_id, community, detail, location_name, latitude, longitude, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(owner_id) DO UPDATE SET community = excluded.community, detail = excluded.detail,
			location_name = excluded.location_name, latitude = excluded.latitude,
			longitude = excluded.longitude, updated_at = excluded.updated_at
	`, req.OwnerID, community, encryptedOwnerDetail, encryptedAddressName, locationPoint.Latitude, locationPoint.Longitude, timestamp(now)); err != nil {
		return domain.TaskView{}, err
	}
	if err := s.recordAgreementAcceptanceTx(tx, task.ID, "", req.OwnerID, agreement.RoleOwner,
		req.AgreementVersion, req.AgreementItems, req.ClientIP, req.UserAgent, now); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, req.OwnerID, true, true, now)
}

func (s *Store) petByOwner(petID, ownerID string) (domain.Pet, error) {
	var pet domain.Pet
	var flags string
	err := s.db.QueryRow(`
		SELECT id, owner_id, name, species, breed, age, image, note, flags_json
		FROM pets WHERE id = ? AND owner_id = ?
	`, petID, ownerID).Scan(&pet.ID, &pet.OwnerID, &pet.Name, &pet.Species, &pet.Breed,
		&pet.Age, &pet.Image, &pet.Note, &flags)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Pet{}, validation("请选择有效的宠物")
	}
	if err != nil {
		return domain.Pet{}, err
	}
	pet.Flags = decodeStrings(flags)
	return pet, nil
}

func snapshotPet(pet domain.Pet) domain.PetSnapshot {
	return domain.PetSnapshot{
		ID: pet.ID, Name: pet.Name, Species: pet.Species, Breed: pet.Breed, Age: pet.Age,
		Image: pet.Image, Note: pet.Note, Flags: append([]string(nil), pet.Flags...),
	}
}

func (s *Store) SubmitBid(taskID string, req domain.SubmitBidRequest, now time.Time) (domain.TaskView, error) {
	if !req.AgreementAccepted {
		return domain.TaskView{}, validation("请逐项阅读并同意当前版本的服务协议")
	}
	if err := agreement.Validate(agreement.RoleSitter, req.AgreementVersion, req.AgreementItems); err != nil {
		return domain.TaskView{}, validation("请逐项阅读并同意当前版本的宠托师服务协议")
	}
	if err := s.expireStudentVerifications(now); err != nil {
		return domain.TaskView{}, err
	}
	student, err := s.userByID(req.StudentID)
	if err != nil {
		return domain.TaskView{}, err
	}
	if !student.OwnerVerified {
		return domain.TaskView{}, forbidden("请先完成 18+ 实名认证后再接单报价")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	task, err := s.scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("任务不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if task.OwnerID == req.StudentID {
		return domain.TaskView{}, forbidden("不能给自己的任务报价")
	}
	if task.Status != domain.TaskBidding {
		return domain.TaskView{}, conflict("任务已停止竞价")
	}
	if !now.Before(task.BidDeadlineAt) {
		return domain.TaskView{}, conflict("报价已截止")
	}
	if task.Mode == domain.ModeDirect && task.TargetSitterID != "" && task.TargetSitterID != req.StudentID {
		return domain.TaskView{}, forbidden("该任务为熟人指定直约单，仅被指定宠护师可响应")
	}
	if !contains(student.AcceptedCategories, task.ServiceCategory) {
		return domain.TaskView{}, forbidden("你的服务偏好未开启该品类")
	}
	if task.ServiceCategory == domain.ServiceCategoryWalking && task.DogWeightKG > student.MaxDogWeightKG {
		return domain.TaskView{}, forbidden("狗狗体重超出你设置的可接上限")
	}
	studentPoint := geo.Point{Latitude: student.ServiceLatitude, Longitude: student.ServiceLongitude}
	if !geo.Valid(studentPoint) {
		return domain.TaskView{}, locationRequired("请先开启定位后再报价")
	}
	taskPoint := geo.Point{Latitude: task.Latitude, Longitude: task.Longitude}
	if !geo.Valid(taskPoint) {
		return domain.TaskView{}, conflict("该任务缺少有效服务位置，无法报价")
	}
	radius := student.ServiceRadiusKM
	if radius <= 0 || radius > geo.MaxDispatchRadiusKM {
		radius = geo.DefaultDispatchRadius
	}
	if geo.DistanceKM(studentPoint, taskPoint) > radius {
		return domain.TaskView{}, forbidden("任务距离超过接单范围，仅可承接 5 公里内任务")
	}
	if task.Mode == domain.ModeFixed {
		if req.PriceFen == 0 {
			req.PriceFen = task.BudgetFen
		}
		if req.PriceFen != task.BudgetFen {
			return domain.TaskView{}, validation("一口价任务需按固定价格响应")
		}
	}
	if req.PriceFen < minBidFen {
		return domain.TaskView{}, validation("报价不能低于 ¥20 底价")
	}
	if req.PriceFen > task.BudgetFen {
		return domain.TaskView{}, validation("报价不能超过主人预算")
	}
	if len([]rune(req.Message)) > 200 {
		return domain.TaskView{}, validation("报价说明不能超过 200 字")
	}
	// Check multi-day slot conflicts against authoritative student_slots table.
	visitDays := task.VisitDays
	if visitDays < 1 {
		visitDays = 1
	}
	for day := 0; day < visitDays; day++ {
		slots, err := reservationSlots(task.StartAt.AddDate(0, 0, day), task.TimeWindow)
		if err != nil {
			return domain.TaskView{}, err
		}
		for _, slot := range slots {
			var exists int
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM student_slots WHERE student_id = ? AND slot_at = ?)`, req.StudentID, slot).Scan(&exists); err != nil {
				return domain.TaskView{}, err
			}
			if exists == 1 {
				return domain.TaskView{}, conflict("预约时段内已有冲突订单，暂不能报价")
			}
		}
	}

	var bidID string
	var revision int
	err = tx.QueryRow(`SELECT id, revision FROM bids WHERE task_id = ? AND student_id = ? AND status = 'ACTIVE'`, taskID, req.StudentID).Scan(&bidID, &revision)
	if err == nil {
		if revision >= 2 {
			return domain.TaskView{}, conflict("报价最多修改 2 次")
		}
		if _, err := tx.Exec(`
			UPDATE bids SET price_fen = ?, message = ?, revision = revision + 1, updated_at = ?
			WHERE id = ?
		`, req.PriceFen, strings.TrimSpace(req.Message), timestamp(now), bidID); err != nil {
			return domain.TaskView{}, err
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		bidID = newID("bid")
		if _, err := tx.Exec(`
			INSERT INTO bids(id, task_id, student_id, price_fen, message, revision, status, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, 0, 'ACTIVE', ?, ?)
		`, bidID, taskID, req.StudentID, req.PriceFen, strings.TrimSpace(req.Message), timestamp(now), timestamp(now)); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return domain.TaskView{}, conflict("你已经提交过报价，请刷新后修改")
			}
			return domain.TaskView{}, err
		}
	} else {
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`UPDATE tasks SET version = version + 1 WHERE id = ?`, taskID); err != nil {
		return domain.TaskView{}, err
	}
	if err := s.recordAgreementAcceptanceTx(tx, taskID, bidID, req.StudentID, agreement.RoleSitter,
		req.AgreementVersion, req.AgreementItems, req.ClientIP, req.UserAgent, now); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err = s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, req.StudentID, false, true, now)
}

func (s *Store) AwardTask(taskID string, req domain.AwardRequest, now time.Time) (domain.TaskView, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	task, err := s.scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("任务不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if task.OwnerID != req.OwnerID {
		return domain.TaskView{}, forbidden("无权操作该任务")
	}
	if task.Status != domain.TaskBidding {
		return domain.TaskView{}, conflict("任务已被选定或已停止竞价")
	}
	if !now.Before(task.BidDeadlineAt) {
		return domain.TaskView{}, conflict("报价已截止")
	}
	var bid domain.Bid
	var bidCreated string
	err = tx.QueryRow(`
		SELECT id, task_id, student_id, price_fen, message, revision, status, created_at
		FROM bids WHERE id = ? AND task_id = ? AND status = 'ACTIVE'
	`, req.BidID, taskID).Scan(&bid.ID, &bid.TaskID, &bid.StudentID, &bid.PriceFen,
		&bid.Message, &bid.Revision, &bid.Status, &bidCreated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, conflict("报价已失效，请刷新后重试")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	var ownerVerified int
	var accountStatus string
	if err := tx.QueryRow(`
		SELECT owner_verified, account_status
		FROM users WHERE id = ?
	`, bid.StudentID).Scan(&ownerVerified, &accountStatus); err != nil {
		return domain.TaskView{}, err
	}
	if ownerVerified != 1 || accountStatus == domain.AccountDisabled {
		return domain.TaskView{}, conflict("该宠护师实名或账号状态异常")
	}
	ownerAccepted, err := s.agreementAcceptedTx(tx, taskID, req.OwnerID, agreement.RoleOwner)
	if err != nil {
		return domain.TaskView{}, err
	}
	sitterAccepted, err := s.agreementAcceptedTx(tx, taskID, bid.StudentID, agreement.RoleSitter)
	if err != nil {
		return domain.TaskView{}, err
	}
	if !ownerAccepted || !sitterAccepted {
		return domain.TaskView{}, conflict("双方尚未确认当前版本的服务协议，不能成交")
	}
	pricing, err := s.calculatePricing(tx, task.ServiceCategory, bid.PriceFen, req.OwnerID, bid.StudentID)
	if err != nil {
		return domain.TaskView{}, err
	}
	payDeadline := now.Add(paymentTimeout)
	result, err := tx.Exec(`
		UPDATE tasks SET status = 'PENDING_PAYMENT', price_fen = ?, winner_bid_id = ?, pay_deadline_at = ?,
		                 version = version + 1
		WHERE id = ? AND status = 'BIDDING' AND version = ?
	`, pricing.OwnerPayFen, bid.ID, timestamp(payDeadline), taskID, task.Version)
	if err != nil {
		return domain.TaskView{}, err
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return domain.TaskView{}, conflict("任务状态已变化，请刷新后重试")
	}
	if _, err := tx.Exec(`UPDATE bids SET status = 'WON', updated_at = ? WHERE id = ?`, timestamp(now), bid.ID); err != nil {
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`UPDATE bids SET status = 'INVALIDATED', updated_at = ? WHERE task_id = ? AND id <> ? AND status = 'ACTIVE'`, timestamp(now), taskID, bid.ID); err != nil {
		return domain.TaskView{}, err
	}
	orderID := newID("order")
	if _, err := tx.Exec(`
		INSERT INTO orders(
			id, task_id, bid_id, owner_id, student_id, service_category,
			base_amount_fen, owner_fee_fen, sitter_fee_fen,
			amount_fen, fee_fen, student_fen, fee_rule_snapshot,
			status, version, created_at
		)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'UNPAID', 1, ?)
	`, orderID, taskID, bid.ID, req.OwnerID, bid.StudentID, task.ServiceCategory,
		pricing.BaseAmountFen, pricing.OwnerFeeFen, pricing.SitterFeeFen,
		pricing.OwnerPayFen, pricing.PlatformRevenueFen, pricing.SitterPayoutFen, marshalJSON(pricing),
		timestamp(now)); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return domain.TaskView{}, conflict("任务已经成交，请刷新")
		}
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`UPDATE tasks SET order_id = ? WHERE id = ?`, orderID, taskID); err != nil {
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`UPDATE task_visits SET order_id = ? WHERE task_id = ?`, orderID, taskID); err != nil {
		return domain.TaskView{}, err
	}
	if err := s.linkAgreementAcceptancesToOrderTx(tx, taskID, orderID, task.OwnerID, bid.StudentID); err != nil {
		return domain.TaskView{}, err
	}
	if err := s.createOrderAgreementSnapshotTx(tx, taskID, orderID, task.OwnerID, bid.StudentID, now); err != nil {
		return domain.TaskView{}, err
	}
	if err := reserveStudentSlotsMultiDayTx(tx, orderID, bid.StudentID, task.StartAt, task.TimeWindow, task.VisitDays, timestamp(now)); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err = s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, req.OwnerID, true, true, now)
}

func (s *Store) ReopenTask(taskID, ownerID string, now time.Time) (domain.TaskView, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	task, err := s.scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("任务不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if task.OwnerID != ownerID {
		return domain.TaskView{}, forbidden("无权操作该任务")
	}
	if task.Status != domain.TaskPendingPayment {
		return domain.TaskView{}, conflict("仅待付款任务可重新竞价")
	}
	if task.OrderID != "" {
		var orderStatus string
		if err := tx.QueryRow(`SELECT status FROM orders WHERE id = ?`, task.OrderID).Scan(&orderStatus); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.TaskView{}, err
		}
		if orderStatus == domain.OrderPaid || orderStatus == domain.OrderInService || orderStatus == domain.OrderPendingConfirm || orderStatus == domain.OrderCompleted || orderStatus == domain.OrderRefunding {
			return domain.TaskView{}, conflict("订单已支付，不能重新竞价")
		}
		if orderStatus != "" {
			if _, err := tx.Exec(`UPDATE orders SET status = 'CANCELLED' WHERE id = ?`, task.OrderID); err != nil {
				return domain.TaskView{}, err
			}
		}
		if err := releaseStudentSlotsTx(tx, task.OrderID); err != nil {
			return domain.TaskView{}, err
		}
		if err := s.ClosePaymentForOrder(tx, task.OrderID, now); err != nil {
			return domain.TaskView{}, err
		}
	}
	if _, err := tx.Exec(`
		UPDATE tasks SET status = 'BIDDING', winner_bid_id = '', order_id = '', price_fen = 0,
		                 pay_deadline_at = NULL, bid_deadline_at = ?, version = version + 1
		WHERE id = ?
	`, timestamp(now.Add(30*time.Minute)), taskID); err != nil {
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`UPDATE bids SET status = 'ACTIVE', updated_at = ? WHERE task_id = ? AND status IN ('WON', 'INVALIDATED')`, timestamp(now), taskID); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err = s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, ownerID, true, true, now)
}

func (s *Store) CancelTask(taskID, ownerID string, now time.Time) (domain.TaskView, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	task, err := s.scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("任务不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if task.OwnerID != ownerID {
		return domain.TaskView{}, forbidden("无权操作该任务")
	}
	if task.Status != domain.TaskBidding && task.Status != domain.TaskPendingPayment {
		return domain.TaskView{}, conflict("当前状态不能直接撤单")
	}
	if task.OrderID != "" {
		var orderStatus string
		if err := tx.QueryRow(`SELECT status FROM orders WHERE id = ?`, task.OrderID).Scan(&orderStatus); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.TaskView{}, err
		}
		if orderStatus == domain.OrderPaid || orderStatus == domain.OrderInService || orderStatus == domain.OrderPendingConfirm || orderStatus == domain.OrderCompleted || orderStatus == domain.OrderRefunding {
			return domain.TaskView{}, conflict("订单已支付，请走退款/客服流程")
		}
		if orderStatus != "" {
			if _, err := tx.Exec(`UPDATE orders SET status = 'CANCELLED' WHERE id = ?`, task.OrderID); err != nil {
				return domain.TaskView{}, err
			}
		}
		if err := releaseStudentSlotsTx(tx, task.OrderID); err != nil {
			return domain.TaskView{}, err
		}
		if err := s.ClosePaymentForOrder(tx, task.OrderID, now); err != nil {
			return domain.TaskView{}, err
		}
	}
	if _, err := tx.Exec(`UPDATE tasks SET status = 'CANCELLED', version = version + 1 WHERE id = ?`, taskID); err != nil {
		return domain.TaskView{}, err
	}
	if _, err := tx.Exec(`UPDATE bids SET status = 'INVALIDATED', updated_at = ? WHERE task_id = ? AND status IN ('ACTIVE', 'WON')`, timestamp(now), taskID); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err = s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, ownerID, true, true, now)
}

func (s *Store) CheckIn(orderID, studentID string, now time.Time) (domain.TaskView, error) {
	return s.CheckInWithMeta(orderID, studentID, domain.CheckInRequest{}, now)
}

func (s *Store) SetFulfillmentPolicy(strict bool, minFeeding time.Duration) {
	s.strictFulfillment = strict
	if minFeeding > 0 {
		s.minFeedingDuration = minFeeding
	} else {
		s.minFeedingDuration = 0
	}
}

func (s *Store) minServiceDurationSeconds(serviceCategory string, walkDurationMin int) int {
	minSec := int(s.minFeedingDuration.Seconds())
	if minSec <= 0 {
		minSec = int(defaultMinFeedingDuration.Seconds())
	}
	if serviceCategory == domain.ServiceCategoryWalking && walkDurationMin > 0 {
		walkTarget := int(float64(walkDurationMin*60) * 0.8)
		if walkTarget > minSec {
			minSec = walkTarget
		}
	}
	return minSec
}

func (s *Store) CheckInWithMeta(orderID, studentID string, req domain.CheckInRequest, now time.Time) (domain.TaskView, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var taskID, sitterID, status string
	var taskLat, taskLng float64
	err = tx.QueryRow(`
		SELECT o.task_id, o.student_id, o.status, t.latitude, t.longitude
		FROM orders o JOIN tasks t ON t.id = o.task_id
		WHERE o.id = ?
	`, orderID).Scan(&taskID, &sitterID, &status, &taskLat, &taskLng)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if sitterID != studentID {
		return domain.TaskView{}, forbidden("无权操作该订单")
	}
	arriveDistM := 0
	hasCoords := req.Latitude != 0 || req.Longitude != 0
	if s.strictFulfillment && !hasCoords {
		return domain.TaskView{}, validation("请先开启定位并在服务地址 500 米内签到")
	}
	if hasCoords {
		checkPoint := geo.Point{Latitude: req.Latitude, Longitude: req.Longitude}
		taskPoint := geo.Point{Latitude: taskLat, Longitude: taskLng}
		if !geo.Valid(checkPoint) {
			return domain.TaskView{}, validation("签到定位坐标无效")
		}
		if geo.Valid(taskPoint) {
			distKM := geo.DistanceKM(checkPoint, taskPoint)
			if distKM > 0.5 {
				return domain.TaskView{}, forbidden("当前位置距离服务地址超过 500 米，请到达现场后再签到")
			}
			arriveDistM = int(distKM * 1000)
		}
	}

	arrivePhoto := strings.TrimSpace(req.ArrivePhoto)
	if s.strictFulfillment && arrivePhoto == "" {
		return domain.TaskView{}, validation("到场签到需用相机现拍 1 张到门照")
	}
	if arrivePhoto != "" {
		canonical, err := s.ensureUploadOwnerWith(tx, arrivePhoto, studentID)
		if err != nil {
			return domain.TaskView{}, err
		}
		arrivePhoto = canonical
	}

	if status == domain.OrderInService || status == domain.OrderPendingConfirm || status == domain.OrderCompleted || status == domain.OrderSettled {
		if req.DayIndex > 1 && status == domain.OrderInService {
			if _, err := tx.Exec(`
				UPDATE task_visits
				SET status = 'IN_SERVICE',
				    check_in_at = COALESCE(check_in_at, ?),
				    check_in_lat = ?,
				    check_in_lng = ?,
				    arrive_photo = CASE WHEN ? <> '' THEN ? ELSE arrive_photo END,
				    arrive_distance_m = CASE WHEN ? > 0 THEN ? ELSE arrive_distance_m END
				WHERE task_id = ? AND day_index = ? AND status = 'PENDING'
			`, timestamp(now), req.Latitude, req.Longitude, arrivePhoto, arrivePhoto, arriveDistM, arriveDistM, taskID, req.DayIndex); err != nil {
				return domain.TaskView{}, err
			}
			if err := tx.Commit(); err != nil {
				return domain.TaskView{}, err
			}
		} else {
			if err := rollbackIdempotentTx(tx); err != nil {
				return domain.TaskView{}, err
			}
		}
		task, err := s.taskByID(taskID)
		if err != nil {
			return domain.TaskView{}, err
		}
		return s.taskView(task, studentID, false, true, now)
	}
	if status != domain.OrderPaid {
		return domain.TaskView{}, conflict("仅已支付订单可签到")
	}
	dayIndex := req.DayIndex
	if dayIndex <= 0 {
		dayIndex = 1
	}
	orderResult, err := tx.Exec(`UPDATE orders SET status = 'IN_SERVICE', check_in_at = ?, version = version + 1 WHERE id = ? AND status = 'PAID'`, timestamp(now), orderID)
	if err != nil {
		return domain.TaskView{}, err
	}
	taskResult, err := tx.Exec(`UPDATE tasks SET status = 'IN_SERVICE', version = version + 1 WHERE id = ? AND order_id = ? AND status = 'BOOKED'`, taskID, orderID)
	if err != nil {
		return domain.TaskView{}, err
	}
	// Both guarded updates must land; otherwise the state changed underneath us
	// (or the task is bound to another order). The deferred rollback undoes the
	// other update.
	if affected, _ := orderResult.RowsAffected(); affected != 1 {
		return domain.TaskView{}, conflict("订单状态已变化，请刷新后重试")
	}
	if affected, _ := taskResult.RowsAffected(); affected != 1 {
		return domain.TaskView{}, conflict("订单状态已变化，请刷新后重试")
	}
	if _, err := tx.Exec(`
		UPDATE task_visits
		SET status = 'IN_SERVICE', check_in_at = ?, check_in_lat = ?, check_in_lng = ?,
		    arrive_photo = ?, arrive_distance_m = ?
		WHERE task_id = ? AND day_index = ?
	`, timestamp(now), req.Latitude, req.Longitude, arrivePhoto, arriveDistM, taskID, dayIndex); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, studentID, false, true, now)
}

func (s *Store) UpdateVisitChecklist(orderID, studentID string, req domain.UpdateChecklistRequest, now time.Time) (domain.TaskView, error) {
	var taskID, sitterID, status string
	err := s.db.QueryRow(`SELECT task_id, student_id, status FROM orders WHERE id = ?`, orderID).Scan(&taskID, &sitterID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if sitterID != studentID {
		return domain.TaskView{}, forbidden("无权操作该订单")
	}
	if status != domain.OrderInService {
		return domain.TaskView{}, conflict("仅服务进行中可勾选照护清单")
	}
	dayIndex := req.DayIndex
	if dayIndex <= 0 {
		dayIndex = 1
	}
	done := nonEmptyStrings(req.ChecklistDone)
	if _, err := s.db.Exec(`
		UPDATE task_visits SET checklist_done_json = ?
		WHERE task_id = ? AND day_index = ?
	`, marshalJSON(done), taskID, dayIndex); err != nil {
		return domain.TaskView{}, err
	}
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, studentID, false, true, now)
}

func (s *Store) Complete(orderID string, req domain.CompleteRequest, now time.Time) (domain.TaskView, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var taskID, studentID, status, category string
	var taskLat, taskLng float64
	var walkDurationMin int
	var checkInAtRaw sql.NullString
	err = tx.QueryRow(`
		SELECT o.task_id, o.student_id, o.status, o.check_in_at, t.service_category, t.walk_duration_min, t.latitude, t.longitude
		FROM orders o JOIN tasks t ON t.id = o.task_id
		WHERE o.id = ?
	`, orderID).Scan(&taskID, &studentID, &status, &checkInAtRaw, &category, &walkDurationMin, &taskLat, &taskLng)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if studentID != req.StudentID {
		return domain.TaskView{}, forbidden("无权操作该订单")
	}
	if status == domain.OrderPendingConfirm || status == domain.OrderCompleted {
		// Read-only idempotent result: release the tx connection before using
		// s.db-based helpers (see the transaction invariant above).
		if err := rollbackIdempotentTx(tx); err != nil {
			return domain.TaskView{}, err
		}
		task, err := s.taskByID(taskID)
		if err != nil {
			return domain.TaskView{}, err
		}
		return s.taskView(task, req.StudentID, false, true, now)
	}
	if status != domain.OrderInService {
		return domain.TaskView{}, conflict("请先到场签到")
	}

	// Enforce minimum service stay duration (default 20 minutes for feeding, max(20m, 80%*walkDuration) for walking).
	durationSec := 0
	if checkInAtRaw.Valid && strings.TrimSpace(checkInAtRaw.String) != "" {
		arrivedAt := parseTimestamp(checkInAtRaw.String)
		if !arrivedAt.IsZero() && now.After(arrivedAt) {
			durationSec = int(now.Sub(arrivedAt).Seconds())
		}
	}
	minSec := s.minServiceDurationSeconds(category, walkDurationMin)
	if s.strictFulfillment && minSec > 0 && durationSec < minSec {
		remain := minSec - durationSec
		return domain.TaskView{}, validation(fmt.Sprintf(
			"服务停留未满 %d 分钟（当前已服务 %d 分 %d 秒，还需 %d 分 %d 秒），请完成照护后再离场",
			minSec/60, durationSec/60, durationSec%60, remain/60, remain%60,
		))
	}

	// Validate leave GPS within 500m when strict mode or coordinates provided.
	leaveDistM := 0
	hasLeaveCoords := req.LeaveLatitude != 0 || req.LeaveLongitude != 0
	if s.strictFulfillment && !hasLeaveCoords {
		return domain.TaskView{}, validation("离场提交需获取当前定位以确认现场离场")
	}
	if hasLeaveCoords {
		leavePoint := geo.Point{Latitude: req.LeaveLatitude, Longitude: req.LeaveLongitude}
		taskPoint := geo.Point{Latitude: taskLat, Longitude: taskLng}
		if !geo.Valid(leavePoint) {
			return domain.TaskView{}, validation("离场定位坐标无效")
		}
		if geo.Valid(taskPoint) {
			distKM := geo.DistanceKM(leavePoint, taskPoint)
			if distKM > 0.5 {
				return domain.TaskView{}, forbidden("离场定位距离服务地址超过 500 米，请在现场关门确认后提交")
			}
			leaveDistM = int(distKM * 1000)
		}
	}

	// Validate leave confirmation photo (door closed/locked) when strict or provided.
	leavePhoto := strings.TrimSpace(req.LeavePhoto)
	if s.strictFulfillment && leavePhoto == "" {
		return domain.TaskView{}, validation("离场前需用相机现拍 1 张关门/反锁确认照")
	}
	if leavePhoto != "" {
		canonical, err := s.ensureUploadOwnerWith(tx, leavePhoto, req.StudentID)
		if err != nil {
			return domain.TaskView{}, err
		}
		leavePhoto = canonical
	}

	photos := nonEmptyStrings(req.Photos)
	uniquePhotos := photos[:0]
	seenPhotos := map[string]bool{}
	for _, photo := range photos {
		canonical, err := s.ensureUploadOwnerWith(tx, photo, req.StudentID)
		if err != nil {
			return domain.TaskView{}, err
		}
		if !seenPhotos[canonical] {
			seenPhotos[canonical] = true
			uniquePhotos = append(uniquePhotos, canonical)
		}
	}
	photos = uniquePhotos
	if len(photos) < 2 {
		return domain.TaskView{}, validation("完工需上传至少 2 张现场过程凭证")
	}
	if len(photos) > 9 {
		return domain.TaskView{}, validation("服务凭证最多 9 张")
	}
	orderResult, err := tx.Exec(`UPDATE orders SET status = 'PENDING_CONFIRM', completed_at = ? WHERE id = ? AND status = 'IN_SERVICE'`, timestamp(now), orderID)
	if err != nil {
		return domain.TaskView{}, err
	}
	taskResult, err := tx.Exec(`UPDATE tasks SET status = 'PENDING_CONFIRM', photos_json = ?, version = version + 1 WHERE id = ? AND order_id = ? AND status = 'IN_SERVICE'`, marshalJSON(photos), taskID, orderID)
	if err != nil {
		return domain.TaskView{}, err
	}
	// Both guarded updates must land; otherwise the state changed underneath us
	// (or the task is bound to another order). The deferred rollback undoes the
	// other update.
	if affected, _ := orderResult.RowsAffected(); affected != 1 {
		return domain.TaskView{}, conflict("订单状态已变化，请刷新后重试")
	}
	if affected, _ := taskResult.RowsAffected(); affected != 1 {
		return domain.TaskView{}, conflict("订单状态已变化，请刷新后重试")
	}
	checklistDone := nonEmptyStrings(req.ChecklistDone)
	if _, err := tx.Exec(`
		UPDATE task_visits
		SET status = 'COMPLETED',
		    completed_at = ?,
		    photos_json = ?,
		    leave_photo = ?,
		    leave_lat = ?,
		    leave_lng = ?,
		    leave_distance_m = ?,
		    duration_seconds = ?,
		    checklist_done_json = CASE WHEN ? <> '[]' THEN ? ELSE checklist_done_json END
		WHERE task_id = ? AND day_index = 1
	`, timestamp(now), marshalJSON(photos), leavePhoto, req.LeaveLatitude, req.LeaveLongitude, leaveDistM, durationSec,
		marshalJSON(checklistDone), marshalJSON(checklistDone), taskID); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, req.StudentID, false, true, now)
}

func (s *Store) Confirm(orderID, ownerID string, now time.Time) (domain.TaskView, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var taskID, orderOwner, sitterID, status string
	err = tx.QueryRow(`SELECT task_id, owner_id, student_id, status FROM orders WHERE id = ?`, orderID).Scan(&taskID, &orderOwner, &sitterID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	if orderOwner != ownerID {
		return domain.TaskView{}, forbidden("无权操作该订单")
	}
	if status == domain.OrderCompleted || status == domain.OrderSettled {
		if err := rollbackIdempotentTx(tx); err != nil {
			return domain.TaskView{}, err
		}
		task, err := s.taskByID(taskID)
		if err != nil {
			return domain.TaskView{}, err
		}
		return s.taskView(task, ownerID, true, true, now)
	}
	if status != domain.OrderPendingConfirm {
		return domain.TaskView{}, conflict("订单尚未提交验收")
	}
	var openDispute int
	if err := tx.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM disputes WHERE order_id = ? AND status IN ('OPEN', 'UNDER_REVIEW'))
	`, orderID).Scan(&openDispute); err != nil {
		return domain.TaskView{}, err
	}
	if openDispute == 1 {
		return domain.TaskView{}, conflict("订单处于争议处理中，已冻结结算")
	}
	if err := s.finalizeOrderCompletionTx(tx, orderID, taskID, sitterID, now); err != nil {
		return domain.TaskView{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, ownerID, true, true, now)
}

func (s *Store) finalizeOrderCompletionTx(tx *sql.Tx, orderID, taskID, sitterID string, now time.Time) error {
	nowText := timestamp(now)
	orderResult, err := tx.Exec(`
		UPDATE orders SET status = 'COMPLETED', confirmed_at = ?, version = version + 1
		WHERE id = ? AND status = 'PENDING_CONFIRM'
	`, nowText, orderID)
	if err != nil {
		return err
	}
	taskResult, err := tx.Exec(`
		UPDATE tasks SET status = 'COMPLETED', version = version + 1
		WHERE id = ? AND order_id = ? AND status = 'PENDING_CONFIRM'
	`, taskID, orderID)
	if err != nil {
		return err
	}
	// Both guarded updates must land; otherwise the state changed underneath us
	// (or the task is bound to another order). The caller's deferred rollback
	// undoes the other update.
	if affected, _ := orderResult.RowsAffected(); affected != 1 {
		return conflict("订单状态已变化，请刷新后重试")
	}
	if affected, _ := taskResult.RowsAffected(); affected != 1 {
		return conflict("订单状态已变化，请刷新后重试")
	}
	if _, err := tx.Exec(`UPDATE task_visits SET status = 'COMPLETED', completed_at = COALESCE(completed_at, ?) WHERE task_id = ? AND status <> 'COMPLETED'`, nowText, taskID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE users SET done_count = done_count + 1, updated_at = ? WHERE id = ?`, nowText, sitterID); err != nil {
		return err
	}
	if err := releaseStudentSlotsTx(tx, orderID); err != nil {
		return err
	}
	return s.markSettlementEligibleTx(tx, orderID, sitterID, now)
}

func (s *Store) Rate(orderID string, req domain.RateRequest) (domain.TaskView, error) {
	if req.Stars < 1 || req.Stars > 5 {
		return domain.TaskView{}, validation("评分需为 1–5 星")
	}
	comment := strings.TrimSpace(req.Comment)
	if len([]rune(comment)) > 500 {
		return domain.TaskView{}, validation("评价内容不能超过 500 字")
	}
	for k, v := range req.Dimensions {
		if strings.TrimSpace(k) == "" || v < 1 || v > 5 {
			return domain.TaskView{}, validation("细分维度评分需为 1–5 星")
		}
	}
	role := strings.ToUpper(strings.TrimSpace(req.Role))
	if role == "" {
		role = "OWNER"
	}
	if role != "OWNER" && role != "SITTER" {
		return domain.TaskView{}, validation("评价角色无效")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return domain.TaskView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var taskID, ownerID, sitterID, status string
	var rated int
	err = tx.QueryRow(`
		SELECT o.task_id, o.owner_id, o.student_id, o.status, t.rated
		FROM orders o JOIN tasks t ON t.id = o.task_id WHERE o.id = ?
	`, orderID).Scan(&taskID, &ownerID, &sitterID, &status, &rated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	reviewerID := req.OwnerID
	var revieweeID string
	if role == "OWNER" {
		if ownerID != reviewerID {
			return domain.TaskView{}, forbidden("无权评价该订单")
		}
		revieweeID = sitterID
	} else {
		if sitterID != reviewerID {
			return domain.TaskView{}, forbidden("无权评价该订单")
		}
		revieweeID = ownerID
	}
	if status != domain.OrderCompleted && status != domain.OrderSettled {
		return domain.TaskView{}, conflict("仅已完成订单可评价")
	}
	now := time.Now()
	dimensionsJSON := "{}"
	if len(req.Dimensions) > 0 {
		dimensionsJSON = marshalJSON(req.Dimensions)
	}
	res, err := tx.Exec(`
		INSERT OR IGNORE INTO reviews(id, order_id, task_id, reviewer_id, reviewee_id, role, stars, dimensions_json, comment, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, newID("rev"), orderID, taskID, reviewerID, revieweeID, role, req.Stars, dimensionsJSON, comment, timestamp(now))
	if err != nil {
		return domain.TaskView{}, err
	}
	inserted, _ := res.RowsAffected()
	if role == "OWNER" && (rated == 0 || inserted == 1) {
		if _, err := tx.Exec(`UPDATE tasks SET rated = 1 WHERE id = ?`, taskID); err != nil {
			return domain.TaskView{}, err
		}
		if _, err := tx.Exec(`UPDATE orders SET rating_stars = ? WHERE id = ?`, req.Stars, orderID); err != nil {
			return domain.TaskView{}, err
		}
		var avgRating float64
		if err := tx.QueryRow(`
			SELECT COALESCE(ROUND(AVG(stars), 2), 0)
			FROM reviews WHERE reviewee_id = ? AND role = 'OWNER'
		`, sitterID).Scan(&avgRating); err != nil {
			return domain.TaskView{}, err
		}
		if _, err := tx.Exec(`UPDATE users SET rating = ?, updated_at = ? WHERE id = ?`, avgRating, timestamp(now), sitterID); err != nil {
			return domain.TaskView{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.TaskView{}, err
	}
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	return s.taskView(task, reviewerID, role == "OWNER", true, now)
}

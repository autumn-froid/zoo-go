package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/geo"
)

const taskColumns = `
	id, owner_id, pet_id, pet_ids_json, pet_snapshot, pets_snapshot, service_category, mode, status, budget_fen, price_fen,
	service_date, service_date_text, visit_days, time_window, start_at, services_json,
	walk_duration_min, dog_weight_kg, target_sitter_id,
	community, location_name, latitude, longitude, address_masked, address_detail, note, checklist_json,
	bid_deadline_at, pay_deadline_at, winner_bid_id, order_id, photos_json,
	rated, version, created_at
`

type taskScanner interface {
	Scan(...any) error
}

func (s *Store) scanTask(scanner taskScanner) (domain.Task, error) {
	var task domain.Task
	var petIDsJSON, petJSON, petsJSON, servicesJSON, checklistJSON, photosJSON string
	var locationName, addressDetail string
	var payDeadline sql.NullString
	var startAt, bidDeadline, createdAt string
	var rated int
	err := scanner.Scan(
		&task.ID, &task.OwnerID, &task.PetID, &petIDsJSON, &petJSON, &petsJSON, &task.ServiceCategory, &task.Mode, &task.Status,
		&task.BudgetFen, &task.PriceFen, &task.ServiceDate, &task.ServiceDateText, &task.VisitDays,
		&task.TimeWindow, &startAt, &servicesJSON, &task.WalkDurationMin, &task.DogWeightKG, &task.TargetSitterID,
		&task.Community, &locationName,
		&task.Latitude, &task.Longitude, &task.AddressMasked,
		&addressDetail, &task.Note, &checklistJSON, &bidDeadline, &payDeadline,
		&task.WinnerBidID, &task.OrderID, &photosJSON, &rated, &task.Version, &createdAt,
	)
	if err != nil {
		return domain.Task{}, err
	}
	if err := json.Unmarshal([]byte(petJSON), &task.Pet); err != nil {
		return domain.Task{}, fmt.Errorf("decode pet snapshot: %w", err)
	}
	task.PetIDs = decodeStrings(petIDsJSON)
	if len(task.PetIDs) == 0 && task.PetID != "" {
		task.PetIDs = []string{task.PetID}
	}
	if petsJSON != "" && petsJSON != "[]" {
		_ = json.Unmarshal([]byte(petsJSON), &task.Pets)
	}
	if len(task.Pets) == 0 {
		task.Pets = []domain.PetSnapshot{task.Pet}
	}
	task.ServiceCategory = normalizeServiceCategory(task.ServiceCategory)
	if task.VisitDays < 1 {
		task.VisitDays = 1
	}
	task.Services = decodeStrings(servicesJSON)
	task.Checklist = decodeStrings(checklistJSON)
	task.Photos = decodeStrings(photosJSON)
	task.StartAt = parseTimestamp(startAt)
	task.BidDeadlineAt = parseTimestamp(bidDeadline)
	task.CreatedAt = parseTimestamp(createdAt)
	task.PayDeadlineAt = nullableTimestamp(payDeadline)
	task.Rated = rated == 1
	if task.LocationName, err = s.decryptPII(piiScopeTaskLocation, locationName); err != nil {
		return domain.Task{}, err
	}
	if task.AddressDetail, err = s.decryptPII(piiScopeTaskAddress, addressDetail); err != nil {
		return domain.Task{}, err
	}
	return task, nil
}

func (s *Store) taskByID(taskID string) (domain.Task, error) {
	task, err := s.scanTask(s.db.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Task{}, notFound("任务不存在")
	}
	return task, err
}

func (s *Store) queryTasks(query string, args ...any) ([]domain.Task, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []domain.Task{}
	for rows.Next() {
		task, err := s.scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (s *Store) OwnerHome(ownerID string) (domain.OwnerHome, error) {
	user, err := s.userByID(ownerID)
	if err != nil {
		return domain.OwnerHome{}, err
	}
	profile, err := s.profileFromUser(user)
	if err != nil {
		return domain.OwnerHome{}, err
	}
	address, err := s.defaultAddress(ownerID)
	if err != nil {
		return domain.OwnerHome{}, err
	}
	pets, err := s.Pets(ownerID)
	if err != nil {
		return domain.OwnerHome{}, err
	}
	tasks, err := s.queryTasks(`
		SELECT `+taskColumns+` FROM tasks
		WHERE owner_id = ? AND status NOT IN ('COMPLETED', 'SETTLED', 'CANCELLED', 'EXPIRED')
		ORDER BY created_at DESC
	`, ownerID)
	if err != nil {
		return domain.OwnerHome{}, err
	}
	now := time.Now()
	taskViews := make([]domain.TaskView, 0, len(tasks))
	for _, task := range tasks {
		view, err := s.taskView(task, ownerID, true, false, now)
		if err != nil {
			return domain.OwnerHome{}, err
		}
		taskViews = append(taskViews, view)
	}
	summary, err := s.communitySummary(ownerID, 2)
	if err != nil {
		return domain.OwnerHome{}, err
	}
	dailyTip, dailyTips := buildDailyPetTips(address, pets, now)
	if cached, cacheErr := s.cachedDailyPetTips(ownerID, now.Format("2006-01-02")); cacheErr == nil && len(cached) > 0 && len(dailyTips) > 0 {
		for idx, item := range dailyTips {
			if aiTip, ok := cached[item.PetID]; ok {
				dailyTips[idx] = aiTip
			}
		}
		first := dailyTips[0]
		dailyTip = &first
	}
	activeTrack := s.activeServiceTrack(taskViews, address)
	area := domain.Area{Name: "", District: "", Enabled: true}
	if address != nil {
		if address.LocationName != "" {
			area.Name = address.LocationName
		} else {
			area.Name = address.Community
		}
	}
	return domain.OwnerHome{
		Profile:     profile,
		Area:        area,
		Tasks:       taskViews,
		Pets:        pets,
		Address:     address,
		DailyTip:    dailyTip,
		DailyTips:   dailyTips,
		ActiveTrack: activeTrack,
		Steps: []domain.Step{
			{Title: "选择宠护师", Description: "5km→10km 智能匹配", Icon: "bid"},
			{Title: "预约下单", Description: "设时段与照护清单", Icon: "edit"},
			{Title: "资金托管", Description: "微信托管保障", Icon: "pay"},
			{Title: "凭证验收", Description: "实时定位与照片", Icon: "camera"},
		},
		Guarantees: []domain.Guarantee{
			{Title: "18+ 实名与口碑核验", Description: "每位宠护师均通过实名核验，真实评分与评价公开透明", Icon: "shield"},
			{Title: "成交前隐藏详细门牌", Description: "匹配阶段仅算距离，确认预约后才短期展示门牌", Icon: "eye"},
			{Title: "资金托管与异常冻结", Description: "服务验收后结算，遇异常可一键冻结并由客服介入", Icon: "snow"},
		},
		Community: summary,
	}, nil
}

func (s *Store) OwnerTasks(ownerID, filter string) ([]domain.TaskView, error) {
	if _, err := s.userByID(ownerID); err != nil {
		return nil, err
	}
	condition := ""
	switch filter {
	case "", "all":
	case "bidding":
		condition = "AND status IN ('BIDDING', 'PENDING_PAYMENT')"
	case "fulfilling":
		condition = "AND status IN ('BOOKED', 'IN_SERVICE', 'PENDING_CONFIRM')"
	case "completed":
		condition = "AND status IN ('COMPLETED', 'SETTLED')"
	default:
		return nil, validation("订单筛选条件无效")
	}
	tasks, err := s.queryTasks(`SELECT `+taskColumns+` FROM tasks WHERE owner_id = ? `+condition+` ORDER BY created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]domain.TaskView, 0, len(tasks))
	for _, task := range tasks {
		view, err := s.taskView(task, ownerID, true, false, now)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Store) Task(taskID, viewerID, role string) (domain.TaskView, error) {
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	now := time.Now()
	if role == "owner" {
		if task.OwnerID != viewerID {
			return domain.TaskView{}, forbidden("无权查看该任务")
		}
		return s.taskView(task, viewerID, true, true, now)
	}
	viewer, err := s.userByID(viewerID)
	if err != nil {
		return domain.TaskView{}, err
	}
	if task.Status == domain.TaskBidding {
		var hasBid int
		if err := s.db.QueryRow(`
			SELECT EXISTS(
				SELECT 1 FROM bids WHERE task_id = ? AND student_id = ? AND status IN ('ACTIVE', 'WON')
			)
		`, task.ID, viewerID).Scan(&hasBid); err != nil {
			return domain.TaskView{}, err
		}
		if hasBid == 0 {
			studentPoint := geo.Point{Latitude: viewer.ServiceLatitude, Longitude: viewer.ServiceLongitude}
			if !geo.Valid(studentPoint) {
				return domain.TaskView{}, locationRequired("请先开启定位，系统只会展示 5 公里内的任务")
			}
			taskPoint := geo.Point{Latitude: task.Latitude, Longitude: task.Longitude}
			radius := viewer.ServiceRadiusKM
			if radius <= 0 || radius > geo.MaxDispatchRadiusKM {
				radius = geo.DefaultDispatchRadius
			}
			if !geo.Valid(taskPoint) || geo.DistanceKM(studentPoint, taskPoint) > radius {
				return domain.TaskView{}, forbidden("任务距离超过接单范围，仅可查看 5 公里内任务")
			}
		}
	} else {
		allowed, err := s.canViewClosedTaskAsStudent(task, viewerID)
		if err != nil {
			return domain.TaskView{}, err
		}
		if !allowed {
			return domain.TaskView{}, forbidden("无权查看该任务")
		}
	}
	view, err := s.taskView(task, viewerID, false, true, now)
	if err != nil {
		return domain.TaskView{}, err
	}
	setTaskDistance(&view, task, viewer)
	return view, nil
}

// canViewClosedTaskAsStudent reports whether a non-owner caller may read a task
// that is no longer BIDDING. Participants keep access: the owner previewing as a
// student, anyone who ever placed a bid on the task (cancelled bids are kept as
// INVALIDATED and expired awards as EXPIRED), and the student holding the order
// (belt-and-braces for rows whose bid record is missing).
func (s *Store) canViewClosedTaskAsStudent(task domain.Task, viewerID string) (bool, error) {
	if task.OwnerID == viewerID {
		return true, nil
	}
	var hasBid int
	if err := s.db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM bids WHERE task_id = ? AND student_id = ?)
	`, task.ID, viewerID).Scan(&hasBid); err != nil {
		return false, err
	}
	if hasBid == 1 {
		return true, nil
	}
	if task.OrderID == "" {
		return false, nil
	}
	var orderStudentID string
	err := s.db.QueryRow(`SELECT student_id FROM orders WHERE id = ? AND task_id = ?`, task.OrderID, task.ID).Scan(&orderStudentID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return orderStudentID == viewerID, nil
}

func (s *Store) AvailableTasks(studentID string) ([]domain.TaskView, error) {
	student, err := s.userByID(studentID)
	if err != nil {
		return nil, err
	}
	studentPoint := geo.Point{Latitude: student.ServiceLatitude, Longitude: student.ServiceLongitude}
	if !geo.Valid(studentPoint) {
		return nil, locationRequired("请先开启定位，系统只会展示 5 公里内的任务")
	}
	radius := student.ServiceRadiusKM
	if radius <= 0 || radius > geo.MaxDispatchRadiusKM {
		radius = geo.DefaultDispatchRadius
	}
	now := time.Now()
	tasks, err := s.queryTasks(`
		SELECT `+taskColumns+` FROM tasks
		WHERE status = 'BIDDING' AND bid_deadline_at > ?
		ORDER BY start_at ASC, created_at DESC
	`, timestamp(now))
	if err != nil {
		return nil, err
	}
	out := make([]domain.TaskView, 0, len(tasks))
	for _, task := range tasks {
		if task.OwnerID == studentID {
			continue
		}
		if task.Mode == domain.ModeDirect && task.TargetSitterID != "" && task.TargetSitterID != studentID {
			continue
		}
		if !contains(student.AcceptedCategories, task.ServiceCategory) {
			continue
		}
		if task.ServiceCategory == domain.ServiceCategoryWalking && task.DogWeightKG > student.MaxDogWeightKG {
			continue
		}
		taskPoint := geo.Point{Latitude: task.Latitude, Longitude: task.Longitude}
		if !geo.Valid(taskPoint) {
			continue
		}
		distance := geo.DistanceKM(studentPoint, taskPoint)
		if distance > radius {
			continue
		}
		view, err := s.taskView(task, studentID, false, false, now)
		if err != nil {
			return nil, err
		}
		view.DistanceKM = geo.RoundKM(distance)
		out = append(out, view)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DistanceKM == out[j].DistanceKM {
			return out[i].StartAt.Before(out[j].StartAt)
		}
		return out[i].DistanceKM < out[j].DistanceKM
	})
	return out, nil
}

func (s *Store) StudentTasks(studentID string) ([]domain.TaskView, error) {
	if _, err := s.userByID(studentID); err != nil {
		return nil, err
	}
	now := time.Now()
	tasks, err := s.queryTasks(`
		SELECT `+taskColumns+` FROM tasks
		WHERE id IN (SELECT task_id FROM bids WHERE student_id = ?)
		ORDER BY start_at ASC
	`, studentID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.TaskView, 0, len(tasks))
	for _, task := range tasks {
		view, err := s.taskView(task, studentID, false, true, now)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Store) Order(orderID, viewerID, role string) (domain.TaskView, error) {
	var taskID string
	err := s.db.QueryRow(`SELECT task_id FROM orders WHERE id = ?`, orderID).Scan(&taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, notFound("订单不存在")
	}
	if err != nil {
		return domain.TaskView{}, err
	}
	task, err := s.taskByID(taskID)
	if err != nil {
		return domain.TaskView{}, err
	}
	if role == "owner" {
		if task.OwnerID != viewerID {
			return domain.TaskView{}, forbidden("无权查看该订单")
		}
		return s.taskViewWithOrder(task, orderID, viewerID, true, true, time.Now())
	}
	var studentID string
	if err := s.db.QueryRow(`SELECT student_id FROM orders WHERE id = ?`, orderID).Scan(&studentID); err != nil {
		return domain.TaskView{}, err
	}
	if studentID != viewerID {
		return domain.TaskView{}, forbidden("无权查看该订单")
	}
	return s.taskViewWithOrder(task, orderID, viewerID, false, true, time.Now())
}

func (s *Store) StudentEarnings(studentID string) (domain.Earnings, error) {
	return s.StudentEarningsAt(studentID, time.Now())
}

func (s *Store) StudentEarningsAt(studentID string, now time.Time) (domain.Earnings, error) {
	if _, err := s.userByID(studentID); err != nil {
		return domain.Earnings{}, err
	}
	rows, err := s.db.Query(`
		SELECT o.id, o.task_id, t.pet_snapshot, o.amount_fen, o.fee_fen, o.student_fen,
		       o.status, t.service_date_text, t.time_window, o.completed_at,
		       COALESCE(sr.status, ''), sr.eligible_at, COALESCE(sr.withdrawal_id, '')
		FROM orders o
		JOIN tasks t ON t.id = o.task_id
		LEFT JOIN settlement_records sr ON sr.order_id = o.id
		WHERE o.student_id = ?
		ORDER BY o.created_at DESC
	`, studentID)
	if err != nil {
		return domain.Earnings{}, err
	}
	cooling, _, _, _ := s.effectiveWithdrawalLimits()
	result := domain.Earnings{
		StudentID:   studentID,
		Records:     []domain.EarningRecord{},
		Withdrawals: []domain.WithdrawalRecord{},
	}
	for rows.Next() {
		var record domain.EarningRecord
		var petJSON, settleStatus, withdrawalID string
		var completedAt, eligibleAt sql.NullString
		if err := rows.Scan(&record.OrderID, &record.TaskID, &petJSON, &record.AmountFen,
			&record.FeeFen, &record.StudentFen, &record.Status, &record.ServiceDate,
			&record.TimeWindow, &completedAt, &settleStatus, &eligibleAt, &withdrawalID); err != nil {
			rows.Close()
			return domain.Earnings{}, err
		}
		var pet domain.PetSnapshot
		if err := json.Unmarshal([]byte(petJSON), &pet); err != nil {
			rows.Close()
			return domain.Earnings{}, err
		}
		record.PetName = pet.Name
		record.CompletedAt = nullableTimestamp(completedAt)
		switch record.Status {
		case domain.OrderPaid, domain.OrderInService, domain.OrderPendingConfirm, domain.OrderDisputed:
			result.PendingFen += record.StudentFen
		case domain.OrderCompleted:
			result.CompletedOrders++
			switch {
			case settleStatus == domain.SettlementOnHold:
				result.PendingFen += record.StudentFen
			case settleStatus == domain.SettlementProcessing || withdrawalID != "":
				result.WithdrawingFen += record.StudentFen
			case settleStatus == domain.SettlementSettled:
				result.WithdrawnFen += record.StudentFen
			default:
				eligTime := nullableTimestamp(eligibleAt)
				if cooling > 0 && eligTime != nil && now.Before(eligTime.Add(cooling)) {
					result.CoolingFen += record.StudentFen
				} else {
					result.AvailableFen += record.StudentFen
				}
			}
		case domain.OrderSettled:
			result.CompletedOrders++
			result.WithdrawnFen += record.StudentFen
		default:
			continue
		}
		result.TotalFen += record.StudentFen
		result.Records = append(result.Records, record)
	}
	if err := rows.Close(); err != nil {
		return domain.Earnings{}, err
	}
	policy, err := s.withdrawalPolicyForSitter(studentID, now)
	if err != nil {
		return domain.Earnings{}, err
	}
	withdrawals, err := s.ListSitterWithdrawals(studentID, 20)
	if err != nil {
		return domain.Earnings{}, err
	}
	result.Policy = policy
	result.Withdrawals = withdrawals
	return result, nil
}

func (s *Store) taskView(task domain.Task, viewerID string, ownerView, detail bool, now time.Time) (domain.TaskView, error) {
	return s.taskViewWithOrder(task, task.OrderID, viewerID, ownerView, detail, now)
}

func (s *Store) taskViewWithOrder(task domain.Task, viewOrderID, viewerID string, ownerView, detail bool, now time.Time) (domain.TaskView, error) {
	// Order, refund, winner, photos and the awarded price are participant-only
	// fields. Non-participants (e.g. a losing bidder or an unrelated student)
	// must not learn who won, for how much, or see the fulfilment evidence.
	view := domain.TaskView{
		ID: task.ID, OwnerID: task.OwnerID, Pet: task.Pet, Pets: append([]domain.PetSnapshot(nil), task.Pets...),
		ServiceCategory: task.ServiceCategory, Mode: task.Mode, Status: task.Status,
		BudgetFen: task.BudgetFen, ServiceDate: task.ServiceDate,
		ServiceDateText: task.ServiceDateText, VisitDays: task.VisitDays, TimeWindow: task.TimeWindow, StartAt: task.StartAt,
		Services: append([]string(nil), task.Services...), WalkDurationMin: task.WalkDurationMin,
		DogWeightKG: task.DogWeightKG, TargetSitterID: task.TargetSitterID, Community: task.Community,
		LocationName: task.LocationName,
		AddressMasked: task.AddressMasked, Note: task.Note, Checklist: append([]string(nil), task.Checklist...),
		BidDeadlineAt: task.BidDeadlineAt, PayDeadlineAt: task.PayDeadlineAt, Rated: task.Rated,
		Version: task.Version, CreatedAt: task.CreatedAt,
	}
	if detail {
		visits, err := s.taskVisits(task.ID)
		if err != nil {
			return domain.TaskView{}, err
		}
		view.Visits = visits
	}
	if task.BidDeadlineAt.After(now) {
		view.RemainingSec = int64(task.BidDeadlineAt.Sub(now).Seconds())
	}
	if task.PayDeadlineAt != nil && task.PayDeadlineAt.After(now) {
		view.PayRemainingSec = int64(task.PayDeadlineAt.Sub(now).Seconds())
	}
	if ownerView {
		view.AddressDetail = task.AddressDetail
		view.LocationName = task.LocationName
	} else {
		view.LocationName = ""
	}
	order, err := s.orderByTaskID(task.ID, viewOrderID)
	if err != nil {
		return domain.TaskView{}, err
	}
	participant := ownerView || (order != nil && order.StudentID == viewerID)
	if participant {
		view.PriceFen = task.PriceFen
		view.WinnerBidID = task.WinnerBidID
		view.OrderID = task.OrderID
		view.Photos = append([]string(nil), task.Photos...)
		if detail {
			if proof, err := s.fulfillmentProofForTask(task, order, now); err == nil && proof != nil {
				view.Fulfillment = proof
			}
		}
	}
	if order != nil {
		if participant {
			view.Order = order
			refund, err := s.latestRefundByOrder(order.ID)
			if err != nil {
				return domain.TaskView{}, err
			}
			view.Refund = refund
		}
		if participant && detail {
			settlement, err := s.SettlementByOrder(order.ID)
			if err != nil {
				return domain.TaskView{}, err
			}
			view.Settlement = settlement
			dispute, err := s.latestDisputeByOrder(order.ID)
			if err != nil {
				return domain.TaskView{}, err
			}
			view.Dispute = dispute
			if order.FeeRuleSnapshot != "" {
				var pricing domain.PricingBreakdown
				if json.Unmarshal([]byte(order.FeeRuleSnapshot), &pricing) == nil {
					view.Pricing = &pricing
				}
			}
		}
		if !ownerView && order.StudentID == viewerID &&
			order.Status != domain.OrderUnpaid && order.Status != domain.OrderCancelled &&
			order.Status != domain.OrderRefunding && order.Status != domain.OrderRefunded {
			view.AddressDetail = task.AddressDetail
			view.LocationName = task.LocationName
		}
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM bids WHERE task_id = ? AND status = 'ACTIVE'`, task.ID).Scan(&view.BidCount); err != nil {
		return domain.TaskView{}, err
	}
	rows, err := s.db.Query(`
		SELECT b.id, b.task_id, b.student_id, u.name, u.avatar, u.student_verified,
		       u.rating, u.done_count, u.school, u.service_latitude, u.service_longitude,
		       b.price_fen, b.message, b.revision,
		       b.status, b.created_at
		FROM bids b JOIN users u ON u.id = b.student_id
		WHERE b.task_id = ?
		ORDER BY b.price_fen ASC, b.created_at ASC
	`, task.ID)
	if err != nil {
		return domain.TaskView{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var bid domain.BidView
		var verified int
		var studentLatitude, studentLongitude float64
		var createdAt string
		if err := rows.Scan(&bid.ID, &bid.TaskID, &bid.Student.ID, &bid.Student.Name, &bid.Student.Avatar,
			&verified, &bid.Student.Rating, &bid.Student.DoneCount, &bid.Student.School,
			&studentLatitude, &studentLongitude,
			&bid.PriceFen, &bid.Message, &bid.Revision, &bid.Status, &createdAt); err != nil {
			return domain.TaskView{}, err
		}
		bid.Student.Verified = verified == 1
		bid.Student.Verification = "实名+在校核验"
		taskPoint := geo.Point{Latitude: task.Latitude, Longitude: task.Longitude}
		studentPoint := geo.Point{Latitude: studentLatitude, Longitude: studentLongitude}
		if geo.Valid(taskPoint) && geo.Valid(studentPoint) {
			bid.Student.DistanceKM = geo.RoundKM(geo.DistanceKM(taskPoint, studentPoint))
		}
		bid.CreatedAt = parseTimestamp(createdAt)
		if ownerView && detail {
			view.Bids = append(view.Bids, bid)
		} else if !ownerView && bid.Student.ID == viewerID {
			// The caller always sees their own bid, including INVALIDATED /
			// EXPIRED ones, so the client can tell "lost" from "not bid".
			copy := bid
			view.MyBid = &copy
		}
		if participant && bid.ID == task.WinnerBidID {
			copy := bid.Student
			view.Winner = &copy
		}
	}
	if err := rows.Err(); err != nil {
		return domain.TaskView{}, err
	}
	sort.Slice(view.Bids, func(i, j int) bool {
		if view.Bids[i].PriceFen == view.Bids[j].PriceFen {
			return view.Bids[i].CreatedAt.Before(view.Bids[j].CreatedAt)
		}
		return view.Bids[i].PriceFen < view.Bids[j].PriceFen
	})
	if participant && order != nil && order.ID != task.OrderID {
		view.Status = taskStatusForOrder(order.Status, task.Status)
		view.PriceFen = order.AmountFen
		view.OrderID = order.ID
		view.WinnerBidID = order.BidID
		view.PayRemainingSec = 0
		student, err := s.StudentProfile(order.StudentID)
		if err != nil {
			return domain.TaskView{}, err
		}
		view.Winner = &student
	}
	return view, nil
}

func setTaskDistance(view *domain.TaskView, task domain.Task, student dbUser) {
	taskPoint := geo.Point{Latitude: task.Latitude, Longitude: task.Longitude}
	studentPoint := geo.Point{Latitude: student.ServiceLatitude, Longitude: student.ServiceLongitude}
	if geo.Valid(taskPoint) && geo.Valid(studentPoint) {
		view.DistanceKM = geo.RoundKM(geo.DistanceKM(studentPoint, taskPoint))
	}
}

func taskStatusForOrder(orderStatus, fallback string) string {
	switch orderStatus {
	case domain.OrderUnpaid:
		return domain.TaskPendingPayment
	case domain.OrderPaid:
		return domain.TaskBooked
	case domain.OrderInService:
		return domain.TaskInService
	case domain.OrderPendingConfirm:
		return domain.TaskPendingConfirm
	case domain.OrderCompleted:
		return domain.TaskCompleted
	case domain.OrderSettled:
		return domain.TaskSettled
	case domain.OrderDisputed:
		return domain.TaskDisputed
	case domain.OrderRefunding:
		return domain.TaskRefunding
	case domain.OrderCancelled, domain.OrderRefunded:
		return domain.TaskCancelled
	default:
		return fallback
	}
}

func (s *Store) taskVisits(taskID string) ([]domain.TaskVisit, error) {
	rows, err := s.db.Query(`
		SELECT id, task_id, order_id, day_index, visit_date, time_window, status,
		       check_in_at, check_in_lat, check_in_lng, completed_at, photos_json, checklist_done_json, notes
		FROM task_visits WHERE task_id = ? ORDER BY day_index ASC
	`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	visits := []domain.TaskVisit{}
	for rows.Next() {
		var v domain.TaskVisit
		var checkInAt, completedAt sql.NullString
		var photosJSON, checklistJSON string
		if err := rows.Scan(
			&v.ID, &v.TaskID, &v.OrderID, &v.DayIndex, &v.VisitDate, &v.TimeWindow, &v.Status,
			&checkInAt, &v.CheckInLat, &v.CheckInLng, &completedAt, &photosJSON, &checklistJSON, &v.Notes,
		); err != nil {
			return nil, err
		}
		v.CheckInAt = nullableTimestamp(checkInAt)
		v.CompletedAt = nullableTimestamp(completedAt)
		v.Photos = decodeStrings(photosJSON)
		v.ChecklistDone = decodeStrings(checklistJSON)
		visits = append(visits, v)
	}
	return visits, rows.Err()
}

func (s *Store) fulfillmentProofForTask(task domain.Task, order *domain.Order, now time.Time) (*domain.FulfillmentProof, error) {
	proof := &domain.FulfillmentProof{
		MinDurationSeconds: s.minServiceDurationSeconds(task.ServiceCategory, task.WalkDurationMin),
		ChecklistDone:      []string{},
		ProcessPhotos:      append([]string(nil), task.Photos...),
		StrictVerified:     s.strictFulfillment,
	}
	if proof.ProcessPhotos == nil {
		proof.ProcessPhotos = []string{}
	}
	var checkInAt, completedAt sql.NullString
	var arrivePhoto, leavePhoto, photosJSON, checklistJSON string
	var arriveDistM, leaveDistM, durationSec int
	err := s.db.QueryRow(`
		SELECT check_in_at, arrive_photo, arrive_distance_m,
		       completed_at, leave_photo, leave_distance_m,
		       duration_seconds, checklist_done_json, photos_json
		FROM task_visits
		WHERE task_id = ? AND day_index = 1
		LIMIT 1
	`, task.ID).Scan(
		&checkInAt, &arrivePhoto, &arriveDistM,
		&completedAt, &leavePhoto, &leaveDistM,
		&durationSec, &checklistJSON, &photosJSON,
	)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		proof.ArrivedAt = nullableTimestamp(checkInAt)
		proof.ArrivePhoto = arrivePhoto
		proof.ArriveDistanceM = arriveDistM
		proof.LeftAt = nullableTimestamp(completedAt)
		proof.LeavePhoto = leavePhoto
		proof.LeaveDistanceM = leaveDistM
		proof.DurationSeconds = durationSec
		if done := decodeStrings(checklistJSON); len(done) > 0 {
			proof.ChecklistDone = done
		}
		if photos := decodeStrings(photosJSON); len(photos) > 0 {
			proof.ProcessPhotos = photos
		}
	}
	if proof.ArrivedAt == nil && order != nil && order.CheckInAt != nil {
		t := *order.CheckInAt
		proof.ArrivedAt = &t
	}
	if proof.LeftAt == nil && order != nil && order.CompletedAt != nil {
		t := *order.CompletedAt
		proof.LeftAt = &t
	}
	if proof.DurationSeconds <= 0 && proof.ArrivedAt != nil {
		if proof.LeftAt != nil && proof.LeftAt.After(*proof.ArrivedAt) {
			proof.DurationSeconds = int(proof.LeftAt.Sub(*proof.ArrivedAt).Seconds())
		} else if task.Status == domain.TaskInService && now.After(*proof.ArrivedAt) {
			proof.DurationSeconds = int(now.Sub(*proof.ArrivedAt).Seconds())
		}
	}
	return proof, nil
}

func (s *Store) orderByTaskID(taskID, orderID string) (*domain.Order, error) {
	if orderID == "" {
		return nil, nil
	}
	var order domain.Order
	var createdAt string
	var paymentStatus, outTradeNo string
	var paidAt, checkInAt, completedAt, confirmedAt sql.NullString
	err := s.db.QueryRow(`
		SELECT o.id, o.task_id, o.bid_id, o.owner_id, o.student_id, o.service_category,
		       o.base_amount_fen, o.owner_fee_fen, o.sitter_fee_fen,
		       o.amount_fen, o.fee_fen, o.student_fen, o.fee_rule_snapshot,
		       o.status, o.payment_key, o.version, COALESCE(p.status, ''), COALESCE(p.out_trade_no, ''),
		       o.created_at, o.paid_at, o.check_in_at, o.completed_at, o.confirmed_at, o.rating_stars
		FROM orders o LEFT JOIN payments p ON p.order_id = o.id
		WHERE o.task_id = ? AND o.id = ?
	`, taskID, orderID).Scan(
		&order.ID, &order.TaskID, &order.BidID, &order.OwnerID, &order.StudentID, &order.ServiceCategory,
		&order.BaseAmountFen, &order.OwnerFeeFen, &order.SitterFeeFen,
		&order.AmountFen, &order.FeeFen, &order.StudentFen, &order.FeeRuleSnapshot,
		&order.Status, &order.PaymentKey, &order.Version,
		&paymentStatus, &outTradeNo,
		&createdAt, &paidAt, &checkInAt, &completedAt, &confirmedAt, &order.RatingStars,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	order.CreatedAt = parseTimestamp(createdAt)
	order.PaymentStatus = paymentStatus
	order.OutTradeNo = outTradeNo
	order.PaidAt = nullableTimestamp(paidAt)
	order.CheckInAt = nullableTimestamp(checkInAt)
	order.CompletedAt = nullableTimestamp(completedAt)
	order.ConfirmedAt = nullableTimestamp(confirmedAt)
	return &order, nil
}

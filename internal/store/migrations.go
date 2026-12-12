package store

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

func (s *Store) migrateStudentVerificationSchema() error {
	rows, err := s.db.Query(`PRAGMA table_info(users)`)
	if err != nil {
		return err
	}
	hasExpiry := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "verification_expires_at" {
			hasExpiry = true
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	now := time.Now()
	nowText := timestamp(now)
	if !hasExpiry {
		if _, err := s.db.Exec(`ALTER TABLE users ADD COLUMN verification_expires_at TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
		if _, err := s.db.Exec(`
			UPDATE users SET verification_expires_at = ?
			WHERE student_verified = 1 AND student_status = 'VERIFIED'
		`, timestamp(now.AddDate(1, 0, 0))); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(`
		UPDATE users SET student_status = 'UNVERIFIED', student_verified = 0, updated_at = ?
		WHERE student_status = 'PENDING'
		  AND NOT EXISTS (SELECT 1 FROM student_verifications v WHERE v.user_id = users.id)
	`, nowText)
	return err
}

func (s *Store) migrateAdminSchema() error {
	columns := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(users)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		columns[name] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for name, definition := range map[string]string{
		"account_status":  `ALTER TABLE users ADD COLUMN account_status TEXT NOT NULL DEFAULT 'ACTIVE'`,
		"disabled_reason": `ALTER TABLE users ADD COLUMN disabled_reason TEXT NOT NULL DEFAULT ''`,
		"disabled_at":     `ALTER TABLE users ADD COLUMN disabled_at TEXT NOT NULL DEFAULT ''`,
	} {
		if columns[name] {
			continue
		}
		if _, err := s.db.Exec(definition); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) migrateLocationSchema() error {
	columns := []struct {
		table      string
		name       string
		definition string
	}{
		{"users", "service_latitude", `ALTER TABLE users ADD COLUMN service_latitude REAL NOT NULL DEFAULT 0`},
		{"users", "service_longitude", `ALTER TABLE users ADD COLUMN service_longitude REAL NOT NULL DEFAULT 0`},
		{"users", "location_updated_at", `ALTER TABLE users ADD COLUMN location_updated_at TEXT NOT NULL DEFAULT ''`},
		{"owner_addresses", "location_name", `ALTER TABLE owner_addresses ADD COLUMN location_name TEXT NOT NULL DEFAULT ''`},
		{"owner_addresses", "latitude", `ALTER TABLE owner_addresses ADD COLUMN latitude REAL NOT NULL DEFAULT 0`},
		{"owner_addresses", "longitude", `ALTER TABLE owner_addresses ADD COLUMN longitude REAL NOT NULL DEFAULT 0`},
		{"tasks", "location_name", `ALTER TABLE tasks ADD COLUMN location_name TEXT NOT NULL DEFAULT ''`},
		{"tasks", "latitude", `ALTER TABLE tasks ADD COLUMN latitude REAL NOT NULL DEFAULT 0`},
		{"tasks", "longitude", `ALTER TABLE tasks ADD COLUMN longitude REAL NOT NULL DEFAULT 0`},
	}
	for _, column := range columns {
		exists, err := tableHasColumn(s.db, column.table, column.name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := s.db.Exec(column.definition); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) migrateMarketplaceV2Schema() error {
	columns := []struct {
		table      string
		name       string
		definition string
	}{
		{"users", "intro", `ALTER TABLE users ADD COLUMN intro TEXT NOT NULL DEFAULT ''`},
		{"users", "early_bird", `ALTER TABLE users ADD COLUMN early_bird INTEGER NOT NULL DEFAULT 0`},
		{"users", "early_bird_quota", `ALTER TABLE users ADD COLUMN early_bird_quota INTEGER NOT NULL DEFAULT 10`},
		{"users", "early_bird_used", `ALTER TABLE users ADD COLUMN early_bird_used INTEGER NOT NULL DEFAULT 0`},
		{"users", "accepted_categories_json", `ALTER TABLE users ADD COLUMN accepted_categories_json TEXT NOT NULL DEFAULT '["FEEDING","WALKING"]'`},
		{"users", "max_dog_weight_kg", `ALTER TABLE users ADD COLUMN max_dog_weight_kg REAL NOT NULL DEFAULT 15`},
		{"tasks", "pet_ids_json", `ALTER TABLE tasks ADD COLUMN pet_ids_json TEXT NOT NULL DEFAULT '[]'`},
		{"tasks", "pets_snapshot", `ALTER TABLE tasks ADD COLUMN pets_snapshot TEXT NOT NULL DEFAULT '[]'`},
		{"tasks", "service_category", `ALTER TABLE tasks ADD COLUMN service_category TEXT NOT NULL DEFAULT 'FEEDING'`},
		{"tasks", "visit_days", `ALTER TABLE tasks ADD COLUMN visit_days INTEGER NOT NULL DEFAULT 1`},
		{"tasks", "walk_duration_min", `ALTER TABLE tasks ADD COLUMN walk_duration_min INTEGER NOT NULL DEFAULT 0`},
		{"tasks", "dog_weight_kg", `ALTER TABLE tasks ADD COLUMN dog_weight_kg REAL NOT NULL DEFAULT 0`},
		{"tasks", "target_sitter_id", `ALTER TABLE tasks ADD COLUMN target_sitter_id TEXT NOT NULL DEFAULT ''`},
		{"orders", "service_category", `ALTER TABLE orders ADD COLUMN service_category TEXT NOT NULL DEFAULT 'FEEDING'`},
		{"orders", "base_amount_fen", `ALTER TABLE orders ADD COLUMN base_amount_fen INTEGER NOT NULL DEFAULT 0`},
		{"orders", "owner_fee_fen", `ALTER TABLE orders ADD COLUMN owner_fee_fen INTEGER NOT NULL DEFAULT 0`},
		{"orders", "sitter_fee_fen", `ALTER TABLE orders ADD COLUMN sitter_fee_fen INTEGER NOT NULL DEFAULT 0`},
		{"orders", "fee_rule_snapshot", `ALTER TABLE orders ADD COLUMN fee_rule_snapshot TEXT NOT NULL DEFAULT ''`},
		{"orders", "version", `ALTER TABLE orders ADD COLUMN version INTEGER NOT NULL DEFAULT 1`},
		{"task_visits", "arrive_photo", `ALTER TABLE task_visits ADD COLUMN arrive_photo TEXT NOT NULL DEFAULT ''`},
		{"task_visits", "leave_photo", `ALTER TABLE task_visits ADD COLUMN leave_photo TEXT NOT NULL DEFAULT ''`},
		{"task_visits", "leave_lat", `ALTER TABLE task_visits ADD COLUMN leave_lat REAL NOT NULL DEFAULT 0`},
		{"task_visits", "leave_lng", `ALTER TABLE task_visits ADD COLUMN leave_lng REAL NOT NULL DEFAULT 0`},
		{"task_visits", "arrive_distance_m", `ALTER TABLE task_visits ADD COLUMN arrive_distance_m INTEGER NOT NULL DEFAULT 0`},
		{"task_visits", "leave_distance_m", `ALTER TABLE task_visits ADD COLUMN leave_distance_m INTEGER NOT NULL DEFAULT 0`},
		{"task_visits", "duration_seconds", `ALTER TABLE task_visits ADD COLUMN duration_seconds INTEGER NOT NULL DEFAULT 0`},
		{"settlement_records", "withdrawal_id", `ALTER TABLE settlement_records ADD COLUMN withdrawal_id TEXT NOT NULL DEFAULT ''`},
		{"identity_verifications", "biz_token", `ALTER TABLE identity_verifications ADD COLUMN biz_token TEXT NOT NULL DEFAULT ''`},
		{"identity_verifications", "face_verify_url", `ALTER TABLE identity_verifications ADD COLUMN face_verify_url TEXT NOT NULL DEFAULT ''`},
		{"identity_verifications", "provider_result_json", `ALTER TABLE identity_verifications ADD COLUMN provider_result_json TEXT NOT NULL DEFAULT ''`},
	}
	for _, column := range columns {
		exists, err := tableHasColumn(s.db, column.table, column.name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := s.db.Exec(column.definition); err != nil {
			return err
		}
	}
	// Backfill legacy orders so accounting invariants hold across upgraded databases.
	if _, err := s.db.Exec(`
		UPDATE orders
		SET base_amount_fen = amount_fen,
		    owner_fee_fen = 0,
		    sitter_fee_fen = fee_fen
		WHERE base_amount_fen = 0 AND amount_fen > 0
	`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_orders_pair_status ON orders(owner_id, student_id, status)`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS withdrawal_requests (
			id TEXT PRIMARY KEY,
			sitter_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			amount_fen INTEGER NOT NULL CHECK (amount_fen > 0),
			fee_fen INTEGER NOT NULL DEFAULT 0 CHECK (fee_fen >= 0),
			net_amount_fen INTEGER NOT NULL CHECK (net_amount_fen > 0),
			channel TEXT NOT NULL DEFAULT 'WECHAT_CHANGE',
			status TEXT NOT NULL DEFAULT 'PENDING',
			settlement_ids_json TEXT NOT NULL DEFAULT '[]',
			channel_order_id TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			processed_at TEXT,
			updated_at TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_withdrawals_sitter ON withdrawal_requests(sitter_id, created_at DESC);
		CREATE TABLE IF NOT EXISTS payment_smoke_orders (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			out_trade_no TEXT NOT NULL UNIQUE,
			amount_fen INTEGER NOT NULL CHECK (amount_fen > 0),
			status TEXT NOT NULL DEFAULT 'PREPARING',
			prepay_id TEXT NOT NULL DEFAULT '',
			wechat_transaction_id TEXT NOT NULL DEFAULT '',
			notify_verified INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			paid_at TEXT,
			notified_at TEXT,
			updated_at TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_smoke_orders_user ON payment_smoke_orders(user_id, created_at DESC);
	`); err != nil {
		return err
	}
	return nil
}

func (s *Store) migrateCommunitySchema() error {
	columns := []struct {
		name       string
		definition string
		addStatus  bool
	}{
		{"moderation_status", `ALTER TABLE community_posts ADD COLUMN moderation_status TEXT NOT NULL DEFAULT 'PENDING'`, true},
		{"moderation_reason", `ALTER TABLE community_posts ADD COLUMN moderation_reason TEXT NOT NULL DEFAULT ''`, false},
		{"moderation_risk", `ALTER TABLE community_posts ADD COLUMN moderation_risk TEXT NOT NULL DEFAULT 'LOW'`, false},
		{"review_note", `ALTER TABLE community_posts ADD COLUMN review_note TEXT NOT NULL DEFAULT ''`, false},
		{"reviewed_by", `ALTER TABLE community_posts ADD COLUMN reviewed_by TEXT NOT NULL DEFAULT ''`, false},
		{"reviewed_at", `ALTER TABLE community_posts ADD COLUMN reviewed_at TEXT NOT NULL DEFAULT ''`, false},
		{"mood", `ALTER TABLE community_posts ADD COLUMN mood TEXT NOT NULL DEFAULT 'DAILY'`, false},
		{"pet_id", `ALTER TABLE community_posts ADD COLUMN pet_id TEXT NOT NULL DEFAULT ''`, false},
		{"pet_name", `ALTER TABLE community_posts ADD COLUMN pet_name TEXT NOT NULL DEFAULT ''`, false},
		{"pet_breed", `ALTER TABLE community_posts ADD COLUMN pet_breed TEXT NOT NULL DEFAULT ''`, false},
		{"milestone_text", `ALTER TABLE community_posts ADD COLUMN milestone_text TEXT NOT NULL DEFAULT ''`, false},
		{"visibility", `ALTER TABLE community_posts ADD COLUMN visibility TEXT NOT NULL DEFAULT 'PUBLIC'`, false},
		{"hug_count", `ALTER TABLE community_posts ADD COLUMN hug_count INTEGER NOT NULL DEFAULT 0`, false},
	}
	addedStatus := false
	for _, column := range columns {
		exists, err := tableHasColumn(s.db, "community_posts", column.name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := s.db.Exec(column.definition); err != nil {
			return err
		}
		if column.addStatus {
			addedStatus = true
		}
	}
	if addedStatus {
		if _, err := s.db.Exec(`UPDATE community_posts SET moderation_status = 'APPROVED'`); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_community_moderation
		ON community_posts(moderation_status, created_at DESC, id DESC)
	`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_community_author_created
		ON community_posts(author_id, created_at)
	`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		CREATE TABLE IF NOT EXISTS community_post_hugs (
			post_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY (post_id, user_id)
		)
	`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		CREATE TABLE IF NOT EXISTS pet_daily_tips (
			pet_id TEXT NOT NULL,
			tip_date TEXT NOT NULL,
			owner_id TEXT NOT NULL,
			pet_name TEXT NOT NULL DEFAULT '',
			species TEXT NOT NULL DEFAULT '',
			weather TEXT NOT NULL DEFAULT '',
			temperature_c INTEGER NOT NULL DEFAULT 0,
			humidity_pct INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL,
			tip TEXT NOT NULL,
			tags_json TEXT NOT NULL DEFAULT '[]',
			model TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (pet_id, tip_date)
		)
	`)
	return err
}

func tableHasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) migrateOrdersTaskUniqueness() error {
	hasConstraint, err := hasUniqueTaskConstraint(s.db)
	if err != nil || !hasConstraint {
		return err
	}
	if _, err := s.db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer func() { _, _ = s.db.Exec(`PRAGMA foreign_keys = ON`) }()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`
		CREATE TABLE orders_migrated (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			bid_id TEXT NOT NULL,
			owner_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			student_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			amount_fen INTEGER NOT NULL CHECK (amount_fen >= 0),
			fee_fen INTEGER NOT NULL CHECK (fee_fen >= 0),
			student_fen INTEGER NOT NULL CHECK (student_fen >= 0),
			status TEXT NOT NULL,
			payment_key TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			paid_at TEXT,
			check_in_at TEXT,
			completed_at TEXT,
			confirmed_at TEXT,
			rating_stars INTEGER NOT NULL DEFAULT 0
		)
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO orders_migrated(
			id, task_id, bid_id, owner_id, student_id, amount_fen, fee_fen, student_fen,
			status, payment_key, created_at, paid_at, check_in_at, completed_at, confirmed_at, rating_stars
		)
		SELECT id, task_id, bid_id, owner_id, student_id, amount_fen, fee_fen, student_fen,
		       status, payment_key, created_at, paid_at, check_in_at, completed_at, confirmed_at, rating_stars
		FROM orders
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DROP TABLE orders`); err != nil {
		return err
	}
	if _, err := tx.Exec(`ALTER TABLE orders_migrated RENAME TO orders`); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		CREATE UNIQUE INDEX ux_orders_payment_key
		ON orders(payment_key) WHERE payment_key <> '';
		CREATE UNIQUE INDEX ux_orders_active_task
		ON orders(task_id) WHERE status IN ('UNPAID', 'PAID', 'IN_SERVICE', 'PENDING_CONFIRM');
		CREATE INDEX idx_orders_student ON orders(student_id, created_at DESC);
	`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	rows, err := s.db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("orders migration left inconsistent foreign keys")
	}
	return rows.Err()
}

func hasUniqueTaskConstraint(db *sql.DB) (bool, error) {
	rows, err := db.Query(`PRAGMA index_list('orders')`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	indexes := []string{}
	for rows.Next() {
		var seq, unique, partial int
		var name, origin string
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			return false, err
		}
		if unique == 1 && origin == "u" {
			indexes = append(indexes, name)
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, name := range indexes {
		info, err := db.Query(`PRAGMA index_info(` + quoteSQLiteIdentifier(name) + `)`)
		if err != nil {
			return false, err
		}
		columns := []string{}
		for info.Next() {
			var seq, cid int
			var column string
			if err := info.Scan(&seq, &cid, &column); err != nil {
				info.Close()
				return false, err
			}
			columns = append(columns, column)
		}
		if err := info.Close(); err != nil {
			return false, err
		}
		if len(columns) == 1 && columns[0] == "task_id" {
			return true, nil
		}
	}
	return false, nil
}

func quoteSQLiteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

// liveSlotOrderPredicate is the canonical "this order still owns its student
// slot" predicate, shared by rebuildStudentSlots and SubmitBid's conflict
// pre-check so the two cannot drift. A REFUNDING order only keeps its slot when
// it is still the task's current order: superseded PAID_LATE orders (the task
// was reopened/re-awarded after their payment timeout) must neither reserve
// slots nor block new bids.
const liveSlotOrderPredicate = `o.status IN ('UNPAID', 'PAID', 'IN_SERVICE', 'PENDING_CONFIRM') OR (o.status = 'REFUNDING' AND t.order_id = o.id)`

// rebuildStudentSlots reconciles the student_slots projection from orders on
// every Open. Deliberately no one-time "already rebuilt" marker: there is no
// marker infrastructure, student_slots is never read at runtime (it is rebuilt
// from orders), and a marker would freeze whatever drift/duplicates were present
// on the first run. Instead the rebuild stays idempotent (DELETE + re-INSERT),
// orders live reservations first so they win slots, and conflicting reservations
// are cleaned up (partial inserts removed), classified (stale/superseded -> warn,
// live-vs-live invariant violation -> error) and skipped so one corrupt row can
// never abort startup.
func (s *Store) rebuildStudentSlots() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM student_slots`); err != nil {
		return err
	}
	rows, err := tx.Query(`
		SELECT o.id, o.student_id, t.start_at, t.time_window, t.visit_days, t.order_id
		FROM orders o JOIN tasks t ON t.id = o.task_id
		WHERE (` + liveSlotOrderPredicate + `) OR (o.status = 'DISPUTED' AND t.order_id = o.id)
		ORDER BY CASE WHEN o.status = 'REFUNDING' THEN 1 ELSE 0 END, t.start_at ASC, o.created_at ASC
	`)
	if err != nil {
		return err
	}
	type reservation struct {
		orderID     string
		studentID   string
		startAt     string
		timeWindow  string
		visitDays   int
		taskOrderID string
	}
	reservations := []reservation{}
	for rows.Next() {
		var item reservation
		if err := rows.Scan(&item.orderID, &item.studentID, &item.startAt, &item.timeWindow, &item.visitDays, &item.taskOrderID); err != nil {
			rows.Close()
			return err
		}
		reservations = append(reservations, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	now := timestamp(time.Now())
	for _, item := range reservations {
		if err := reserveStudentSlotsMultiDayTx(tx, item.orderID, item.studentID, parseTimestamp(item.startAt), item.timeWindow, item.visitDays, now); err != nil {
			var appErr *AppError
			if !errors.As(err, &appErr) || appErr.Code != "STATE_CONFLICT" {
				return fmt.Errorf("rebuild student slots for order %s: %w", item.orderID, err)
			}
			// reserveStudentSlotsMultiDayTx inserts slot-by-slot and returns on the first
			// UNIQUE conflict, so remove this order's partial inserts before
			// skipping it; a skipped order must leave zero rows behind.
			if _, deleteErr := tx.Exec(`DELETE FROM student_slots WHERE order_id = ?`, item.orderID); deleteErr != nil {
				return fmt.Errorf("rebuild student slots: remove partial reservation for order %s: %w", item.orderID, deleteErr)
			}
			slotAt, slotOrderID := conflictingSlotTx(tx, item.studentID, parseTimestamp(item.startAt), item.timeWindow, item.visitDays)
			if item.taskOrderID != item.orderID {
				// The order is no longer its task's current order: a superseded
				// reservation (e.g. a PAID_LATE refund racing a re-award) raced a
				// live order. Expected drift; warn and keep the live order.
				slog.Warn("rebuild student slots: skipping superseded conflicting reservation",
					"order_id", item.orderID,
					"student_id", item.studentID,
					"task_order_id", item.taskOrderID,
					"slot_at", slotAt,
					"slot_order_id", slotOrderID,
					"error", err)
				continue
			}
			// Two live orders claim the same student slot: an invariant violation
			// that consistent data should never produce. Fail-fast (abort Open)
			// was rejected because one corrupt row would brick the whole API on
			// every boot; skipping the slot only degrades scheduling for that
			// slot and leaves the rest of the data usable.
			slog.Error("rebuild student slots: skipping live/live slot conflict (invariant violation)",
				"order_id", item.orderID,
				"student_id", item.studentID,
				"task_order_id", item.taskOrderID,
				"slot_at", slotAt,
				"slot_order_id", slotOrderID,
				"error", err)
			continue
		}
	}
	return tx.Commit()
}

// conflictingSlotTx returns the first slot in the reservation range that is
// already held by another order, for diagnostic logging in rebuildStudentSlots.
func conflictingSlotTx(tx *sql.Tx, studentID string, startAt time.Time, timeWindow string, visitDays int) (slotAt, slotOrderID string) {
	if visitDays < 1 {
		visitDays = 1
	}
	for day := 0; day < visitDays; day++ {
		slots, err := reservationSlots(startAt.AddDate(0, 0, day), timeWindow)
		if err != nil {
			return "", ""
		}
		for _, slot := range slots {
			var heldBy string
			if err := tx.QueryRow(`SELECT order_id FROM student_slots WHERE student_id = ? AND slot_at = ?`, studentID, slot).Scan(&heldBy); err == nil {
				return slot, heldBy
			}
		}
	}
	return "", ""
}

func reserveStudentSlotsMultiDayTx(tx *sql.Tx, orderID, studentID string, startAt time.Time, timeWindow string, visitDays int, now string) error {
	if visitDays < 1 {
		visitDays = 1
	}
	for day := 0; day < visitDays; day++ {
		dayStart := startAt.AddDate(0, 0, day)
		slots, err := reservationSlots(dayStart, timeWindow)
		if err != nil {
			return err
		}
		for _, slot := range slots {
			if _, err := tx.Exec(`
				INSERT INTO student_slots(student_id, slot_at, order_id, created_at)
				VALUES(?, ?, ?, ?)
			`, studentID, slot, orderID, now); err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "unique") {
					return conflict("该宠护师在预约时段内已有其他有效订单")
				}
				return err
			}
		}
	}
	return nil
}

func releaseStudentSlotsTx(tx *sql.Tx, orderID string) error {
	_, err := tx.Exec(`DELETE FROM student_slots WHERE order_id = ?`, orderID)
	return err
}

func reservationSlots(startAt time.Time, timeWindow string) ([]string, error) {
	parts := strings.Split(timeWindow, "-")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid time window %q", timeWindow)
	}
	startClock, err := time.Parse("15:04", strings.TrimSpace(parts[0]))
	if err != nil {
		return nil, err
	}
	endClock, err := time.Parse("15:04", strings.TrimSpace(parts[1]))
	if err != nil {
		return nil, err
	}
	startDelta := time.Duration(startClock.Hour())*time.Hour + time.Duration(startClock.Minute())*time.Minute
	endDelta := time.Duration(endClock.Hour())*time.Hour + time.Duration(endClock.Minute())*time.Minute
	if endDelta <= startDelta {
		endDelta += 24 * time.Hour
	}
	slots := []string{}
	for slot := startAt; slot.Before(startAt.Add(endDelta - startDelta)); slot = slot.Add(30 * time.Minute) {
		slots = append(slots, timestamp(slot))
	}
	return slots, nil
}

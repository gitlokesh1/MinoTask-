package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const taskCols = `t.id::text, t.title, t.to_phone, t.message, t.country,
	t.reward_minor, t.currency, t.max_claims, t.status, t.expires_at,
	t.created_at, t.updated_at,
	(SELECT count(*) FROM claims c WHERE c.task_id = t.id
		AND c.status IN ('claimed','sent_pending','completed'))`

func scanTask(row pgx.Row) (*Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.Title, &t.ToPhone, &t.Message, &t.Country,
		&t.RewardMinor, &t.Currency, &t.MaxClaims, &t.Status, &t.ExpiresAt,
		&t.CreatedAt, &t.UpdatedAt, &t.Claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.ClaimsCount = t.Claimed
	t.Active = t.Status == "active"
	return &t, nil
}

func (d *DB) CreateTask(ctx context.Context, t *Task) (*Task, error) {
	return scanTask(d.pool.QueryRow(ctx, `
		INSERT INTO tasks (title, to_phone, message, country, reward_minor,
			currency, max_claims, status, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'active',$8)
		RETURNING id::text, title, to_phone, message, country, reward_minor,
			currency, max_claims, status, expires_at, created_at, updated_at, 0`,
		t.Title, t.ToPhone, t.Message, t.Country, t.RewardMinor,
		t.Currency, t.MaxClaims, t.ExpiresAt))
}

func (d *DB) TaskByID(ctx context.Context, id string) (*Task, error) {
	return scanTask(d.pool.QueryRow(ctx,
		`SELECT `+taskCols+` FROM tasks t WHERE t.id = $1::uuid`, id))
}

// ListTasks admin suchi (sab) ya user ke uplabdh task deta hai.
func (d *DB) ListTasks(ctx context.Context, limit int) ([]Task, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := d.pool.Query(ctx,
		`SELECT `+taskCols+` FROM tasks t ORDER BY t.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// AvailableTasks user ko mil sakne wale task: chalu, samay bacha,
// desh mel, sthan bacha, aur user ne pehle na liya ho.
func (d *DB) AvailableTasks(ctx context.Context, user *User, limit int) ([]Task, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := d.pool.Query(ctx, `
		SELECT `+taskCols+` FROM tasks t
		WHERE t.status = 'active'
			AND (t.expires_at IS NULL OR t.expires_at > now())
			AND (t.country = '' OR t.country = $1)
			AND NOT EXISTS (SELECT 1 FROM claims c WHERE c.task_id = t.id
				AND c.user_id = $2::uuid
				AND c.status IN ('claimed','sent_pending','completed'))
			AND (SELECT count(*) FROM claims c WHERE c.task_id = t.id
				AND c.status IN ('claimed','sent_pending','completed')) < t.max_claims
		ORDER BY t.created_at DESC LIMIT $3`, user.Country, user.ID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// UpdateTask admin ke diye khetr badalta hai; nil khetr waisa hi rahega.
type TaskPatch struct {
	Title       *string
	ToPhone     *string
	Message     *string
	Country     *string
	RewardMinor *int64
	Currency    *string
	MaxClaims   *int
	Status      *string
	ExpiresAt   *time.Time
	ClearExpiry bool
}

func (d *DB) UpdateTask(ctx context.Context, id string, p TaskPatch) (*Task, error) {
	_, err := d.pool.Exec(ctx, `
		UPDATE tasks SET
			title = COALESCE($2, title),
			to_phone = COALESCE($3, to_phone),
			message = COALESCE($4, message),
			country = COALESCE($5, country),
			reward_minor = COALESCE($6, reward_minor),
			currency = COALESCE($7, currency),
			max_claims = COALESCE($8, max_claims),
			status = COALESCE($9, status),
			expires_at = CASE WHEN $11 THEN NULL ELSE COALESCE($10, expires_at) END,
			updated_at = now()
		WHERE id = $1::uuid`,
		id, p.Title, p.ToPhone, p.Message, p.Country, p.RewardMinor,
		p.Currency, p.MaxClaims, p.Status, p.ExpiresAt, p.ClearExpiry)
	if err != nil {
		return nil, err
	}
	return d.TaskByID(ctx, id)
}

// expireStaleClaims samay beet chuke 'claimed' claim wapas kholta hai.
// sent_pending nahi chhuta: uska faisla webhook karega.
func expireStaleClaims(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		UPDATE claims SET status = 'expired'
		WHERE status = 'claimed' AND expires_at <= now()`)
	return err
}

const claimCols = `c.id::text, c.task_id::text, c.user_id::text, c.status,
	COALESCE(c.wapix_message_id,''), c.wa_message_id, c.fail_reason,
	c.claimed_at, c.expires_at, c.sent_at, c.completed_at`

func scanClaim(row pgx.Row) (*Claim, error) {
	var c Claim
	err := row.Scan(&c.ID, &c.TaskID, &c.UserID, &c.Status, &c.WapixMessageID,
		&c.WAMessageID, &c.FailReason, &c.ClaimedAt, &c.ExpiresAt,
		&c.SentAt, &c.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ClaimTask ek transaction me saare niyam jaanchkar claim banata hai:
// khata chalu, number connected, task chalu/desh/sthan, dohra nahi,
// ghanta/din gati seema setting se.
func (d *DB) ClaimTask(ctx context.Context, user *User, taskID string, s Settings) (*Claim, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := expireStaleClaims(ctx, tx); err != nil {
		return nil, err
	}
	// User + number taaza padho (band/restricted turant lage).
	var status, numberState string
	err = tx.QueryRow(ctx, `
		SELECT u.status, COALESCE(n.state, '')
		FROM users u LEFT JOIN numbers n ON n.user_id = u.id
		WHERE u.id = $1::uuid FOR UPDATE OF u`, user.ID).Scan(&status, &numberState)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "active" || numberState != NumberConnected {
		return nil, ErrNotEligible
	}
	// Task row lock: sthan ki ginti daud me galat na ho.
	var taskStatus, taskCountry string
	var maxClaims int
	var expiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT status, country, max_claims, expires_at FROM tasks
		WHERE id = $1::uuid FOR UPDATE`, taskID).
		Scan(&taskStatus, &taskCountry, &maxClaims, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if taskStatus != "active" || (expiresAt != nil && !expiresAt.After(time.Now())) {
		return nil, ErrTaskClosed
	}
	if taskCountry != "" && taskCountry != user.Country {
		return nil, ErrTaskClosed
	}
	var mine, taken int
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE user_id = $2::uuid),
			count(*)
		FROM claims WHERE task_id = $1::uuid
			AND status IN ('claimed','sent_pending','completed')`,
		taskID, user.ID).Scan(&mine, &taken); err != nil {
		return nil, err
	}
	if mine > 0 {
		return nil, ErrAlreadyClaimed
	}
	if taken >= maxClaims {
		return nil, ErrTaskFull
	}
	// Gati seema: pichhle ghante/din me liye gaye sakriya/poore claim.
	if s.HourlyTaskLimit != nil || s.DailyTaskLimit != nil {
		var lastHour, lastDay int
		if err := tx.QueryRow(ctx, `
			SELECT
				count(*) FILTER (WHERE claimed_at > now() - interval '1 hour'),
				count(*) FILTER (WHERE claimed_at > now() - interval '24 hours')
			FROM claims WHERE user_id = $1::uuid
				AND status IN ('claimed','sent_pending','completed')`,
			user.ID).Scan(&lastHour, &lastDay); err != nil {
			return nil, err
		}
		if s.HourlyTaskLimit != nil && lastHour >= *s.HourlyTaskLimit {
			return nil, ErrRateLimited
		}
		if s.DailyTaskLimit != nil && lastDay >= *s.DailyTaskLimit {
			return nil, ErrRateLimited
		}
	}
	claim, err := scanClaim(tx.QueryRow(ctx, `
		INSERT INTO claims (task_id, user_id, status, expires_at)
		VALUES ($1::uuid, $2::uuid, 'claimed', now() + $3::interval)
		RETURNING id::text, task_id::text, user_id::text, status,
			COALESCE(wapix_message_id,''), wa_message_id, fail_reason,
			claimed_at, expires_at, sent_at, completed_at`,
		taskID, user.ID, s.ClaimTTL().String()))
	if isUniqueViolation(err) {
		return nil, ErrAlreadyClaimed
	}
	if err != nil {
		return nil, fmt.Errorf("store: claim: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return claim, nil
}

// ClaimForSend bhejne se pehle claim + task + number deta hai aur
// niyam dobara jaanchta hai (restricted ho gaya ho to rukega).
func (d *DB) ClaimForSend(ctx context.Context, userID, taskID string) (*Claim, *Task, *Number, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	defer tx.Rollback(ctx)
	if err := expireStaleClaims(ctx, tx); err != nil {
		return nil, nil, nil, err
	}
	claim, err := scanClaim(tx.QueryRow(ctx, `
		SELECT `+claimCols+` FROM claims c
		WHERE c.task_id = $1::uuid AND c.user_id = $2::uuid
			AND c.status IN ('claimed','sent_pending')
		ORDER BY c.claimed_at DESC LIMIT 1`, taskID, userID))
	if err != nil {
		return nil, nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, nil, err
	}
	task, err := d.TaskByID(ctx, taskID)
	if err != nil {
		return nil, nil, nil, err
	}
	number, err := d.NumberByUser(ctx, userID)
	if err != nil {
		return nil, nil, nil, ErrNotEligible
	}
	return claim, task, number, nil
}

// MarkClaimSent WapiX ke 202 ke baad message_id darj karta hai.
// Dohri koshish par wahi message_id (idempotency key = claim id).
func (d *DB) MarkClaimSent(ctx context.Context, claimID, messageID string) (*Claim, error) {
	claim, err := scanClaim(d.pool.QueryRow(ctx, `
		UPDATE claims SET status = 'sent_pending', wapix_message_id = $2,
			sent_at = COALESCE(sent_at, now())
		WHERE id = $1::uuid AND status IN ('claimed','sent_pending')
		RETURNING id::text, task_id::text, user_id::text, status,
			COALESCE(wapix_message_id,''), wa_message_id, fail_reason,
			claimed_at, expires_at, sent_at, completed_at`, claimID, messageID))
	if errors.Is(err, ErrNotFound) {
		return nil, ErrBadState
	}
	return claim, err
}

// MyClaims user ke claim task sahit, naye pehle.
func (d *DB) MyClaims(ctx context.Context, userID string, limit int) ([]Claim, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	// Beet chuke claim suchi me bhi sahi dikhein.
	if _, err := d.pool.Exec(ctx, `
		UPDATE claims SET status = 'expired'
		WHERE user_id = $1::uuid AND status = 'claimed' AND expires_at <= now()`,
		userID); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `
		SELECT `+claimCols+`, `+taskCols+`
		FROM claims c JOIN tasks t ON t.id = c.task_id
		WHERE c.user_id = $1::uuid
		ORDER BY c.claimed_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Claim{}
	for rows.Next() {
		var c Claim
		var t Task
		if err := rows.Scan(&c.ID, &c.TaskID, &c.UserID, &c.Status,
			&c.WapixMessageID, &c.WAMessageID, &c.FailReason, &c.ClaimedAt,
			&c.ExpiresAt, &c.SentAt, &c.CompletedAt,
			&t.ID, &t.Title, &t.ToPhone, &t.Message, &t.Country, &t.RewardMinor,
			&t.Currency, &t.MaxClaims, &t.Status, &t.ExpiresAt, &t.CreatedAt,
			&t.UpdatedAt, &t.Claimed); err != nil {
			return nil, err
		}
		t.ClaimsCount = t.Claimed
		t.Active = t.Status == "active"
		c.Task = &t
		out = append(out, c)
	}
	return out, rows.Err()
}

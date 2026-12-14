package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const userCols = `id::text, name, email, country, status, wallet_frozen, created_at, password_hash`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Country, &u.Status,
		&u.WalletFrozen, &u.CreatedAt, &u.passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Suspended = u.Status != "active"
	return &u, nil
}

func (u *User) PasswordHash() string { return u.passwordHash }

func (d *DB) CreateUser(ctx context.Context, name, email, passwordHash, country string) (*User, error) {
	u, err := scanUser(d.pool.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, country)
		VALUES ($1, $2, $3, $4) RETURNING `+userCols,
		name, strings.ToLower(strings.TrimSpace(email)), passwordHash, country))
	if isUniqueViolation(err) {
		return nil, ErrEmailTaken
	}
	return u, err
}

func (d *DB) UserByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(d.pool.QueryRow(ctx,
		`SELECT `+userCols+` FROM users WHERE lower(email) = lower($1)`, email))
}

func (d *DB) UserByID(ctx context.Context, id string) (*User, error) {
	return scanUser(d.pool.QueryRow(ctx,
		`SELECT `+userCols+` FROM users WHERE id = $1::uuid`, id))
}

// --- Session (token ka hash hi DB me; asal token sirf grahak ke paas) ---

func (d *DB) CreateSession(ctx context.Context, tokenHash, kind, userID string, ttl time.Duration) error {
	var uid any
	if userID != "" {
		uid = userID
	}
	_, err := d.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, kind, user_id, expires_at)
		VALUES ($1, $2, $3::uuid, now() + $4::interval)`,
		tokenHash, kind, uid, ttl.String())
	return err
}

// SessionUser token hash se user deta hai; admin session par user nil
// aur kind 'admin' aata hai.
func (d *DB) SessionLookup(ctx context.Context, tokenHash string) (kind string, user *User, err error) {
	var userID *string
	err = d.pool.QueryRow(ctx, `
		SELECT kind, user_id::text FROM sessions
		WHERE token_hash = $1 AND expires_at > now()`, tokenHash).Scan(&kind, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	if kind == "user" && userID != nil {
		user, err = d.UserByID(ctx, *userID)
		if err != nil {
			return "", nil, err
		}
	}
	return kind, user, nil
}

func (d *DB) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := d.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// --- Number ---

const numberCols = `id::text, user_id::text, wapix_instance_id, COALESCE(phone,''), state, detail, linked_at, created_at, updated_at`

func scanNumber(row pgx.Row) (*Number, error) {
	var n Number
	err := row.Scan(&n.ID, &n.UserID, &n.WapixInstanceID, &n.Phone, &n.State,
		&n.Detail, &n.LinkedAt, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (d *DB) NumberByUser(ctx context.Context, userID string) (*Number, error) {
	return scanNumber(d.pool.QueryRow(ctx,
		`SELECT `+numberCols+` FROM numbers WHERE user_id = $1::uuid`, userID))
}

func (d *DB) NumberByInstance(ctx context.Context, instanceID string) (*Number, error) {
	return scanNumber(d.pool.QueryRow(ctx,
		`SELECT `+numberCols+` FROM numbers WHERE wapix_instance_id = $1`, instanceID))
}

// PhoneOwner phone kisi aur khate se juda hai ya nahi, ye batata hai.
func (d *DB) PhoneOwner(ctx context.Context, phone string) (string, error) {
	var userID string
	err := d.pool.QueryRow(ctx,
		`SELECT user_id::text FROM numbers WHERE phone = $1`, phone).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return userID, err
}

// SaveNumberInstance user ke liye WapiX instance darj karta hai.
// Pehle se row ho to wahi instance lautata hai (naya nahi banega).
func (d *DB) SaveNumberInstance(ctx context.Context, userID, instanceID, phone string) (*Number, error) {
	var phoneArg any
	if phone != "" {
		phoneArg = phone
	}
	n, err := scanNumber(d.pool.QueryRow(ctx, `
		INSERT INTO numbers (user_id, wapix_instance_id, phone, state)
		VALUES ($1::uuid, $2, $3, 'link_pending')
		ON CONFLICT (user_id) DO UPDATE SET updated_at = now()
		RETURNING `+numberCols, userID, instanceID, phoneArg))
	if isUniqueViolation(err) {
		if constraintName(err) == "numbers_phone_idx" {
			return nil, ErrPhoneTaken
		}
		return nil, fmt.Errorf("store: number darj: %w", err)
	}
	return n, err
}

// SetNumberLinkPending link shuru hone par sthiti aur (pairing wala)
// phone darj karta hai. Phone kisi aur ka ho to ErrPhoneTaken.
func (d *DB) SetNumberLinkPending(ctx context.Context, userID, phone string) error {
	var phoneArg any
	if phone != "" {
		phoneArg = phone
	}
	_, err := d.pool.Exec(ctx, `
		UPDATE numbers SET state = 'link_pending', detail = '',
			phone = COALESCE($2, phone), updated_at = now()
		WHERE user_id = $1::uuid`, userID, phoneArg)
	if isUniqueViolation(err) {
		return ErrPhoneTaken
	}
	return err
}

// --- Settings / ghoshna ---

func (d *DB) GetSettings(ctx context.Context) (Settings, error) {
	s := defaultSettings()
	var raw []byte
	err := d.pool.QueryRow(ctx,
		`SELECT value FROM settings WHERE key = 'platform'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("store: settings padhna: %w", err)
	}
	s.Maintenance = s.Maintenance || s.MaintenanceMode
	s.MaintenanceMode = s.Maintenance
	return s, nil
}

func (d *DB) PutSettings(ctx context.Context, s Settings) error {
	s.Maintenance = s.Maintenance || s.MaintenanceMode
	s.MaintenanceMode = s.Maintenance
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = d.pool.Exec(ctx, `
		INSERT INTO settings (key, value) VALUES ('platform', $1::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, string(raw))
	return err
}

func (d *DB) GetAnnouncement(ctx context.Context) (*Announcement, error) {
	var a Announcement
	err := d.pool.QueryRow(ctx,
		`SELECT title, body, active, updated_at FROM announcement WHERE id = 1`).
		Scan(&a.Title, &a.Body, &a.Active, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return &Announcement{}, nil
	}
	if err != nil {
		return nil, err
	}
	// Panel 'text' padhta hai; title+body dono hon to jodkar do.
	a.Text = a.Body
	if a.Title != "" && a.Body != "" {
		a.Text = a.Title + "\n" + a.Body
	} else if a.Title != "" {
		a.Text = a.Title
	}
	return &a, nil
}

func (d *DB) PutAnnouncement(ctx context.Context, title, body string, active bool) (*Announcement, error) {
	_, err := d.pool.Exec(ctx, `
		INSERT INTO announcement (id, title, body, active, updated_at)
		VALUES (1, $1, $2, $3, now())
		ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title,
			body = EXCLUDED.body, active = EXCLUDED.active, updated_at = now()`,
		title, body, active)
	if err != nil {
		return nil, err
	}
	return d.GetAnnouncement(ctx)
}

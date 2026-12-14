// Package store PostgreSQL par platform ka saara data rakhta hai.
//
// Niyam jo yahin pakke hote hain:
//   - wallet sirf ledger entry se banta hai, shesh kabhi haath se nahi;
//   - ek number ek khata (phone unique), ek user ek task ek baar
//     (completed/active claim par partial unique index);
//   - webhook event_id dohra nahi ginna jaata;
//   - message.sent par task poora + wallet entry ek hi transaction me.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound       = errors.New("store: nahi mila")
	ErrEmailTaken     = errors.New("store: email pehle se hai")
	ErrPhoneTaken     = errors.New("store: number pehle se juda hai")
	ErrAlreadyClaimed = errors.New("store: task pehle se liya hua hai")
	ErrTaskFull       = errors.New("store: task ke sthan bhar gaye")
	ErrTaskClosed     = errors.New("store: task band ya samay beet gaya")
	ErrRateLimited    = errors.New("store: gati seema poori")
	ErrNotEligible    = errors.New("store: number task ke liye taiyaar nahi")
	ErrInsufficient   = errors.New("store: wallet me rakam kam hai")
	ErrWalletFrozen   = errors.New("store: wallet roka hua hai")
	ErrBadState       = errors.New("store: sthiti is kaam ke liye sahi nahi")
)

type DB struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*DB, error) {
	if databaseURL == "" {
		return nil, errors.New("store: DATABASE_URL khali hai")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("store: pool: %w", err)
	}
	db := &DB{pool: pool}
	if err := db.Migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return db, nil
}

func (d *DB) Close() { d.pool.Close() }

// Pool test aur khaas jaanch ke liye hai; aam kaam upar ke tareekon se.
func (d *DB) Pool() *pgxpool.Pool { return d.pool }

func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

// schema boot par apne aap lagta hai; har kadam idempotent hai taaki
// dobara boot par kuch na toote. gen_random_uuid() PostgreSQL 13+ me
// bina extension ke milta hai.
const schema = `
CREATE TABLE IF NOT EXISTS users (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name TEXT NOT NULL,
	email TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	country TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
	wallet_frozen BOOLEAN NOT NULL DEFAULT FALSE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_idx ON users (lower(email));

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('user','admin')),
	user_id UUID REFERENCES users(id) ON DELETE CASCADE,
	expires_at TIMESTAMPTZ NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS sessions_user_idx ON sessions (user_id);

CREATE TABLE IF NOT EXISTS numbers (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
	wapix_instance_id TEXT NOT NULL UNIQUE,
	phone TEXT,
	state TEXT NOT NULL DEFAULT 'link_pending',
	detail TEXT NOT NULL DEFAULT '',
	linked_at TIMESTAMPTZ,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Ek number ek khata: phone bhara ho to duniya me ek hi baar.
CREATE UNIQUE INDEX IF NOT EXISTS numbers_phone_idx ON numbers (phone) WHERE phone IS NOT NULL AND phone <> '';

CREATE TABLE IF NOT EXISTS tasks (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	title TEXT NOT NULL,
	to_phone TEXT NOT NULL,
	message TEXT NOT NULL,
	country TEXT NOT NULL DEFAULT '',
	reward_minor BIGINT NOT NULL DEFAULT 0 CHECK (reward_minor >= 0),
	currency TEXT NOT NULL DEFAULT '',
	max_claims INTEGER NOT NULL DEFAULT 1 CHECK (max_claims >= 1),
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
	expires_at TIMESTAMPTZ,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS claims (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	status TEXT NOT NULL DEFAULT 'claimed'
		CHECK (status IN ('claimed','sent_pending','completed','failed','expired')),
	wapix_message_id TEXT,
	wa_message_id TEXT NOT NULL DEFAULT '',
	fail_reason TEXT NOT NULL DEFAULT '',
	claimed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL,
	sent_at TIMESTAMPTZ,
	completed_at TIMESTAMPTZ
);
-- Dohra task nahi: active ya poora claim ek user ka ek task par ek hi.
-- Fail/beeta claim naya prayas rokta nahi.
CREATE UNIQUE INDEX IF NOT EXISTS claims_once_idx ON claims (task_id, user_id)
	WHERE status IN ('claimed','sent_pending','completed');
CREATE UNIQUE INDEX IF NOT EXISTS claims_message_idx ON claims (wapix_message_id)
	WHERE wapix_message_id IS NOT NULL AND wapix_message_id <> '';
CREATE INDEX IF NOT EXISTS claims_user_idx ON claims (user_id, claimed_at DESC);
CREATE INDEX IF NOT EXISTS claims_task_idx ON claims (task_id, status);

CREATE TABLE IF NOT EXISTS wallet_entries (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN
		('task_reward','withdrawal_hold','withdrawal_payout','withdrawal_release')),
	amount_minor BIGINT NOT NULL,
	currency TEXT NOT NULL DEFAULT '',
	ref_type TEXT NOT NULL DEFAULT '',
	ref_id TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Ek sandarbh par ek hi entry: dohra webhook dohra paisa nahi dega.
CREATE UNIQUE INDEX IF NOT EXISTS wallet_ref_idx ON wallet_entries (kind, ref_id)
	WHERE ref_id <> '';
CREATE INDEX IF NOT EXISTS wallet_user_idx ON wallet_entries (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS withdrawals (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
	currency TEXT NOT NULL DEFAULT '',
	method TEXT NOT NULL,
	details TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	decided_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS withdrawals_status_idx ON withdrawals (status, created_at DESC);

CREATE TABLE IF NOT EXISTS webhook_events (
	event_id TEXT PRIMARY KEY,
	event TEXT NOT NULL,
	instance_id TEXT NOT NULL DEFAULT '',
	payload JSONB NOT NULL DEFAULT '{}'::jsonb,
	received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS announcement (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	title TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	active BOOLEAN NOT NULL DEFAULT FALSE,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO announcement (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
`

func (d *DB) Migrate(ctx context.Context) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: migration tx: %w", err)
	}
	defer tx.Rollback(ctx)
	// Do server ek saath boot hon to migration ek hi baar chale.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727271)`); err != nil {
		return fmt.Errorf("store: migration lock: %w", err)
	}
	if _, err := tx.Exec(ctx, schema); err != nil {
		return fmt.Errorf("store: migration: %w", err)
	}
	return tx.Commit(ctx)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func constraintName(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// --- Model ---

type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Country      string    `json:"country"`
	Status       string    `json:"status"`
	Suspended    bool      `json:"suspended"`
	WalletFrozen bool      `json:"wallet_frozen"`
	CreatedAt    time.Time `json:"created_at"`
	passwordHash string
}

type Number struct {
	ID              string     `json:"id"`
	UserID          string     `json:"user_id"`
	WapixInstanceID string     `json:"wapix_instance_id"`
	Phone           string     `json:"phone"`
	State           string     `json:"state"`
	Detail          string     `json:"detail,omitempty"`
	LinkedAt        *time.Time `json:"linked_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Number ki sthitiyan. Sirf 'connected' par task milta hai.
const (
	NumberLinkPending  = "link_pending"
	NumberConnected    = "connected"
	NumberDisconnected = "disconnected"
	NumberRestricted   = "restricted"
	NumberLoggedOut    = "logged_out"
	NumberLinkFailed   = "link_failed"
	NumberDuplicate    = "duplicate"
	NumberClosed       = "closed"
)

type Task struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	ToPhone     string     `json:"to_phone"`
	Message     string     `json:"message"`
	Country     string     `json:"country"`
	RewardMinor int64      `json:"reward_minor"`
	Currency    string     `json:"currency"`
	MaxClaims   int        `json:"max_claims"`
	Claimed     int        `json:"claimed"`
	ClaimsCount int        `json:"claims_count"`
	Active      bool       `json:"active"`
	Status      string     `json:"status"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Claim struct {
	ID             string     `json:"id"`
	TaskID         string     `json:"task_id"`
	UserID         string     `json:"user_id"`
	Status         string     `json:"status"`
	WapixMessageID string     `json:"wapix_message_id,omitempty"`
	WAMessageID    string     `json:"wa_message_id,omitempty"`
	FailReason     string     `json:"fail_reason,omitempty"`
	ClaimedAt      time.Time  `json:"claimed_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	Task           *Task      `json:"task,omitempty"`
}

type WalletEntry struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Kind        string    `json:"kind"`
	AmountMinor int64     `json:"amount_minor"`
	Currency    string    `json:"currency"`
	RefType     string    `json:"ref_type,omitempty"`
	RefID       string    `json:"ref_id,omitempty"`
	Note        string    `json:"note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type Balance struct {
	Currency     string `json:"currency"`
	BalanceMinor int64  `json:"balance_minor"`
}

type Withdrawal struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	AmountMinor int64      `json:"amount_minor"`
	Currency    string     `json:"currency"`
	Method      string     `json:"method"`
	Details     string     `json:"details"`
	Status      string     `json:"status"`
	Note        string     `json:"note,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	UserName    string     `json:"user_name,omitempty"`
	UserEmail   string     `json:"user_email,omitempty"`
}

type Announcement struct {
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Text      string    `json:"text"`
	Active    bool      `json:"active"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Settings admin ke tay ank hain. Ank wale khetr pointer hain:
// nil = abhi tay nahi (khali). Dar/keemat ka koi ank code me nahi.
type Settings struct {
	DailyTaskLimit     *int   `json:"daily_task_limit"`
	HourlyTaskLimit    *int   `json:"hourly_task_limit"`
	MinWithdrawalMinor *int64 `json:"min_withdrawal_minor"`
	ClaimTTLMinutes    *int   `json:"claim_ttl_minutes"`
	SignupEnabled      bool   `json:"signup_enabled"`
	Maintenance        bool   `json:"maintenance"`
	MaintenanceMode    bool   `json:"maintenance_mode"`
}

// ClaimTTL claim ki samay-seema hai; setting khali ho to ek surakshit
// kaamkaaji default (ye dar ka ank nahi, samay ka hai).
func (s Settings) ClaimTTL() time.Duration {
	if s.ClaimTTLMinutes != nil && *s.ClaimTTLMinutes > 0 {
		return time.Duration(*s.ClaimTTLMinutes) * time.Minute
	}
	return 30 * time.Minute
}

func defaultSettings() Settings {
	return Settings{SignupEnabled: true, Maintenance: false}
}

var _ = pgx.ErrNoRows

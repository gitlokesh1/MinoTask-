package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Wallet sirf ledger hai: shesh = entryon ka yog, mudra ke hisaab se.
// Nikaasi par hold entry rakam rokti hai; manzoori par payout entry
// (rakam pehle hi ruki hai, isliye 0), mana par release entry wapas.

func (d *DB) Balances(ctx context.Context, userID string) ([]Balance, error) {
	rows, err := d.pool.Query(ctx, `
		SELECT currency, COALESCE(sum(amount_minor),0) FROM wallet_entries
		WHERE user_id = $1::uuid GROUP BY currency ORDER BY currency`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Balance{}
	for rows.Next() {
		var b Balance
		if err := rows.Scan(&b.Currency, &b.BalanceMinor); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (d *DB) WalletEntries(ctx context.Context, userID string, limit int) ([]WalletEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.pool.Query(ctx, `
		SELECT id::text, user_id::text, kind, amount_minor, currency,
			ref_type, ref_id, note, created_at
		FROM wallet_entries WHERE user_id = $1::uuid
		ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WalletEntry{}
	for rows.Next() {
		var e WalletEntry
		if err := rows.Scan(&e.ID, &e.UserID, &e.Kind, &e.AmountMinor,
			&e.Currency, &e.RefType, &e.RefID, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

const withdrawalCols = `w.id::text, w.user_id::text, w.amount_minor, w.currency,
	w.method, w.details, w.status, w.note, w.created_at, w.decided_at`

func scanWithdrawal(row pgx.Row, withUser bool) (*Withdrawal, error) {
	var w Withdrawal
	var err error
	if withUser {
		err = row.Scan(&w.ID, &w.UserID, &w.AmountMinor, &w.Currency, &w.Method,
			&w.Details, &w.Status, &w.Note, &w.CreatedAt, &w.DecidedAt,
			&w.UserName, &w.UserEmail)
	} else {
		err = row.Scan(&w.ID, &w.UserID, &w.AmountMinor, &w.Currency, &w.Method,
			&w.Details, &w.Status, &w.Note, &w.CreatedAt, &w.DecidedAt)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

// CreateWithdrawal rakam rokkar (hold entry) nikaasi maang banata hai.
// Mudra khali ho to sabse bade shesh wali mudra chuni jaati hai.
func (d *DB) CreateWithdrawal(ctx context.Context, user *User, amountMinor int64, currency, method, details string, s Settings) (*Withdrawal, error) {
	if s.MinWithdrawalMinor != nil && amountMinor < *s.MinWithdrawalMinor {
		return nil, ErrInsufficient
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// User row lock: do maang ek saath shesh se zyada na rok lein.
	var status string
	var frozen bool
	err = tx.QueryRow(ctx,
		`SELECT status, wallet_frozen FROM users WHERE id = $1::uuid FOR UPDATE`,
		user.ID).Scan(&status, &frozen)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, ErrNotEligible
	}
	if frozen {
		return nil, ErrWalletFrozen
	}
	if currency == "" {
		err = tx.QueryRow(ctx, `
			SELECT currency FROM wallet_entries WHERE user_id = $1::uuid
			GROUP BY currency HAVING sum(amount_minor) > 0
			ORDER BY sum(amount_minor) DESC LIMIT 1`, user.ID).Scan(&currency)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInsufficient
		}
		if err != nil {
			return nil, err
		}
	}
	var balance int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(sum(amount_minor),0) FROM wallet_entries
		WHERE user_id = $1::uuid AND currency = $2`,
		user.ID, currency).Scan(&balance); err != nil {
		return nil, err
	}
	if balance < amountMinor {
		return nil, ErrInsufficient
	}
	w, err := scanWithdrawal(tx.QueryRow(ctx, `
		INSERT INTO withdrawals (user_id, amount_minor, currency, method, details)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, user_id::text, amount_minor, currency, method,
			details, status, note, created_at, decided_at`,
		user.ID, amountMinor, currency, method, details), false)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_entries (user_id, kind, amount_minor, currency, ref_type, ref_id)
		VALUES ($1::uuid, 'withdrawal_hold', $2, $3, 'withdrawal', $4)`,
		user.ID, -amountMinor, currency, w.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return w, nil
}

func (d *DB) MyWithdrawals(ctx context.Context, userID string, limit int) ([]Withdrawal, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := d.pool.Query(ctx, `
		SELECT `+withdrawalCols+` FROM withdrawals w
		WHERE w.user_id = $1::uuid ORDER BY w.created_at DESC LIMIT $2`,
		userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Withdrawal{}
	for rows.Next() {
		w, err := scanWithdrawal(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// DecideWithdrawal admin ka faisla: approve par payout entry,
// reject par release entry se rakam wallet me wapas. Ek hi baar.
func (d *DB) DecideWithdrawal(ctx context.Context, id string, approve bool, note string) (*Withdrawal, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	w, err := scanWithdrawal(tx.QueryRow(ctx, `
		SELECT `+withdrawalCols+` FROM withdrawals w
		WHERE w.id = $1::uuid FOR UPDATE`, id), false)
	if err != nil {
		return nil, err
	}
	if w.Status != "pending" {
		return nil, ErrBadState
	}
	newStatus, kind, amount := "approved", "withdrawal_payout", int64(0)
	if !approve {
		newStatus, kind, amount = "rejected", "withdrawal_release", w.AmountMinor
	}
	if _, err := tx.Exec(ctx, `
		UPDATE withdrawals SET status = $2, note = $3, decided_at = now()
		WHERE id = $1::uuid`, id, newStatus, note); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_entries (user_id, kind, amount_minor, currency, ref_type, ref_id, note)
		VALUES ($1::uuid, $2, $3, $4, 'withdrawal', $5, $6)
		ON CONFLICT (kind, ref_id) WHERE ref_id <> '' DO NOTHING`,
		w.UserID, kind, amount, w.Currency, w.ID, note); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	w.Status = newStatus
	w.Note = note
	return w, nil
}

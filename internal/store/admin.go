package store

import (
	"context"
	"errors"
	"strings"
)

type Overview struct {
	TotalUsers          int64     `json:"total_users"`
	LinkedNumbers       int64     `json:"linked_numbers"`
	ConnectedNumbers    int64     `json:"connected_numbers"`
	RestrictedNumbers   int64     `json:"restricted_numbers"`
	TodayCompleted      int64     `json:"today_completed"`
	TodayFailed         int64     `json:"today_failed"`
	RunningClaims       int64     `json:"running_claims"`
	WalletLiability     []Balance `json:"wallet_liability"`
	PendingWithdrawals  int64     `json:"pending_withdrawals"`
	PendingWithdrawalIn []Balance `json:"pending_withdrawal_amounts"`
	ActiveTasks         int64     `json:"active_tasks"`
	// Panel ke naam (upar walon ke dusre roop).
	TasksCompletedToday   int64  `json:"tasks_completed_today"`
	TasksFailedToday      int64  `json:"tasks_failed_today"`
	TasksInProgress       int64  `json:"tasks_in_progress"`
	PendingWithdrawalsCnt int64  `json:"pending_withdrawals_count"`
	WalletLiabilityMinor  int64  `json:"wallet_liability_minor"`
	Currency              string `json:"currency"`
}

func (d *DB) Overview(ctx context.Context) (*Overview, error) {
	var o Overview
	err := d.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM numbers WHERE linked_at IS NOT NULL),
			(SELECT count(*) FROM numbers WHERE state = 'connected'),
			(SELECT count(*) FROM numbers WHERE state = 'restricted'),
			(SELECT count(*) FROM claims WHERE status = 'completed'
				AND completed_at >= date_trunc('day', now())),
			(SELECT count(*) FROM claims WHERE status = 'failed'
				AND claimed_at >= date_trunc('day', now())),
			(SELECT count(*) FROM claims WHERE status IN ('claimed','sent_pending')),
			(SELECT count(*) FROM withdrawals WHERE status = 'pending'),
			(SELECT count(*) FROM tasks WHERE status = 'active')`).
		Scan(&o.TotalUsers, &o.LinkedNumbers, &o.ConnectedNumbers,
			&o.RestrictedNumbers, &o.TodayCompleted, &o.TodayFailed,
			&o.RunningClaims, &o.PendingWithdrawals, &o.ActiveTasks)
	if err != nil {
		return nil, err
	}
	// Kul denaari = wallet shesh + lambit nikaasi (hold kata hua hai,
	// par paisa abhi dena hai).
	o.WalletLiability, err = d.sumByCurrency(ctx, `
		SELECT currency, COALESCE(sum(amount_minor),0) FROM wallet_entries
		GROUP BY currency ORDER BY currency`)
	if err != nil {
		return nil, err
	}
	o.PendingWithdrawalIn, err = d.sumByCurrency(ctx, `
		SELECT currency, COALESCE(sum(amount_minor),0) FROM withdrawals
		WHERE status = 'pending' GROUP BY currency ORDER BY currency`)
	if err != nil {
		return nil, err
	}
	// Denaari me lambit rakam jodo.
	merged := map[string]int64{}
	order := []string{}
	for _, b := range o.WalletLiability {
		merged[b.Currency] += b.BalanceMinor
		order = append(order, b.Currency)
	}
	for _, b := range o.PendingWithdrawalIn {
		if _, ok := merged[b.Currency]; !ok {
			order = append(order, b.Currency)
		}
		merged[b.Currency] += b.BalanceMinor
	}
	o.WalletLiability = []Balance{}
	for _, cur := range order {
		o.WalletLiability = append(o.WalletLiability,
			Balance{Currency: cur, BalanceMinor: merged[cur]})
	}
	if o.PendingWithdrawalIn == nil {
		o.PendingWithdrawalIn = []Balance{}
	}
	o.TasksCompletedToday = o.TodayCompleted
	o.TasksFailedToday = o.TodayFailed
	o.TasksInProgress = o.RunningClaims
	o.PendingWithdrawalsCnt = o.PendingWithdrawals
	if len(o.WalletLiability) > 0 {
		// Ek-mudra wala saral roop panel ke liye; poori suchi upar hai.
		o.WalletLiabilityMinor = o.WalletLiability[0].BalanceMinor
		o.Currency = o.WalletLiability[0].Currency
	}
	return &o, nil
}

func (d *DB) sumByCurrency(ctx context.Context, query string) ([]Balance, error) {
	rows, err := d.pool.Query(ctx, query)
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

// AdminUser suchi ke liye user + number sthiti + shesh.
type AdminUser struct {
	User
	Phone              string    `json:"phone"`
	NumberState        string    `json:"number_state"`
	Balances           []Balance `json:"balances"`
	WalletBalanceMinor int64     `json:"wallet_balance_minor"`
	Currency           string    `json:"currency"`
	TasksDone          int64     `json:"tasks_done"`
	TasksRunning       int64     `json:"tasks_running"`
}

func (d *DB) ListUsers(ctx context.Context, q, status string, limit int) ([]AdminUser, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if status == "suspended" {
		status = "disabled"
	}
	rows, err := d.pool.Query(ctx, `
		SELECT u.id::text, u.name, u.email, u.country, u.status, u.wallet_frozen,
			u.created_at, COALESCE(n.phone,''), COALESCE(n.state,''),
			(SELECT count(*) FROM claims c WHERE c.user_id = u.id AND c.status = 'completed'),
			(SELECT count(*) FROM claims c WHERE c.user_id = u.id AND c.status IN ('claimed','sent_pending'))
		FROM users u LEFT JOIN numbers n ON n.user_id = u.id
		WHERE ($1 = '' OR u.name ILIKE '%' || $1 || '%' OR u.email ILIKE '%' || $1 || '%'
				OR COALESCE(n.phone,'') LIKE '%' || $1 || '%')
			AND ($2 = '' OR u.status = $2)
		ORDER BY u.created_at DESC LIMIT $3`,
		strings.TrimSpace(q), status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminUser{}
	for rows.Next() {
		var au AdminUser
		if err := rows.Scan(&au.ID, &au.Name, &au.Email, &au.Country, &au.Status,
			&au.WalletFrozen, &au.CreatedAt, &au.Phone, &au.NumberState,
			&au.TasksDone, &au.TasksRunning); err != nil {
			return nil, err
		}
		au.Suspended = au.Status != "active"
		au.Balances = []Balance{}
		out = append(out, au)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		bal, err := d.Balances(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Balances = bal
		if len(bal) > 0 {
			out[i].WalletBalanceMinor = bal[0].BalanceMinor
			out[i].Currency = bal[0].Currency
		}
	}
	return out, nil
}

type AdminUserDetail struct {
	AdminUser
	Number      *Number       `json:"number,omitempty"`
	Claims      []Claim       `json:"claims"`
	Entries     []WalletEntry `json:"wallet_entries"`
	Withdrawals []Withdrawal  `json:"withdrawals"`
}

func (d *DB) UserDetail(ctx context.Context, id string) (*AdminUserDetail, error) {
	u, err := d.UserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	detail := &AdminUserDetail{Claims: []Claim{}, Entries: []WalletEntry{},
		Withdrawals: []Withdrawal{}}
	detail.User = *u
	if n, err := d.NumberByUser(ctx, id); err == nil {
		detail.Number = n
		detail.Phone = n.Phone
		detail.NumberState = n.State
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if detail.Balances, err = d.Balances(ctx, id); err != nil {
		return nil, err
	}
	if len(detail.Balances) > 0 {
		detail.WalletBalanceMinor = detail.Balances[0].BalanceMinor
		detail.Currency = detail.Balances[0].Currency
	}
	if detail.Claims, err = d.MyClaims(ctx, id, 100); err != nil {
		return nil, err
	}
	if detail.Entries, err = d.WalletEntries(ctx, id, 100); err != nil {
		return nil, err
	}
	if detail.Withdrawals, err = d.MyWithdrawals(ctx, id, 100); err != nil {
		return nil, err
	}
	for _, c := range detail.Claims {
		if c.Status == "completed" {
			detail.TasksDone++
		}
		if c.Status == "claimed" || c.Status == "sent_pending" {
			detail.TasksRunning++
		}
	}
	return detail, nil
}

// PatchUser admin ka band/chalu aur wallet rok.
func (d *DB) PatchUser(ctx context.Context, id string, status *string, walletFrozen *bool) (*User, error) {
	_, err := d.pool.Exec(ctx, `
		UPDATE users SET status = COALESCE($2, status),
			wallet_frozen = COALESCE($3, wallet_frozen)
		WHERE id = $1::uuid`, id, status, walletFrozen)
	if err != nil {
		return nil, err
	}
	return d.UserByID(ctx, id)
}

func (d *DB) ListWithdrawals(ctx context.Context, status string, limit int) ([]Withdrawal, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := d.pool.Query(ctx, `
		SELECT `+withdrawalCols+`, u.name, u.email
		FROM withdrawals w JOIN users u ON u.id = w.user_id
		WHERE ($1 = '' OR w.status = $1)
		ORDER BY w.created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Withdrawal{}
	for rows.Next() {
		w, err := scanWithdrawal(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

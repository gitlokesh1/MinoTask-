package api

import (
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"taskplatform/internal/store"
)

const adminSessionTTL = 12 * time.Hour

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if !s.limiter.allow("admin-login:" + clientIP(r) + ":" + email) {
		writeError(w, r, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	if email != s.cfg.AdminEmail ||
		bcrypt.CompareHashAndPassword([]byte(s.adminPassHash), []byte(body.Password)) != nil {
		writeError(w, r, http.StatusUnauthorized, "invalid_login")
		return
	}
	token, hash, err := newToken()
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	if err := s.db.CreateSession(r.Context(), hash, "admin", "", adminSessionTTL); err != nil {
		s.storeError(w, r, err)
		return
	}
	setSessionCookie(w, adminCookie, token, adminSessionTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"admin": map[string]string{"email": s.cfg.AdminEmail}, "token": token,
	})
}

func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	if token := requestToken(r, adminCookie); token != "" {
		_ = s.db.DeleteSession(r.Context(), tokenHash(token))
	}
	clearSessionCookie(w, adminCookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"admin": map[string]string{"email": s.cfg.AdminEmail},
	})
}

func (s *Server) adminOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.db.Overview(r.Context())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) adminListTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.db.ListTasks(r.Context(), 200)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

type taskBody struct {
	Title       *string    `json:"title"`
	ToPhone     *string    `json:"to_phone"`
	Message     *string    `json:"message"`
	Country     *string    `json:"country"`
	RewardMinor *int64     `json:"reward_minor"`
	Currency    *string    `json:"currency"`
	MaxClaims   *int       `json:"max_claims"`
	Status      *string    `json:"status"`
	Active      *bool      `json:"active"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

func (s *Server) adminCreateTask(w http.ResponseWriter, r *http.Request) {
	var body taskBody
	if !decodeJSON(w, r, &body) {
		return
	}
	task := &store.Task{MaxClaims: 1}
	if body.Title != nil {
		task.Title = strings.TrimSpace(*body.Title)
	}
	if body.ToPhone != nil {
		task.ToPhone = normalizePhone(*body.ToPhone)
	}
	if body.Message != nil {
		task.Message = strings.TrimSpace(*body.Message)
	}
	if body.Country != nil {
		task.Country = strings.ToUpper(strings.TrimSpace(*body.Country))
	}
	if body.RewardMinor != nil {
		task.RewardMinor = *body.RewardMinor
	}
	if body.Currency != nil {
		task.Currency = strings.ToUpper(strings.TrimSpace(*body.Currency))
	}
	if body.MaxClaims != nil {
		task.MaxClaims = *body.MaxClaims
	}
	task.ExpiresAt = body.ExpiresAt
	if task.Title == "" || task.Message == "" || task.RewardMinor < 0 || task.MaxClaims < 1 {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if !validPhone(task.ToPhone) {
		writeError(w, r, http.StatusBadRequest, "invalid_phone")
		return
	}
	created, err := s.db.CreateTask(r.Context(), task)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"task": created})
}

func (s *Server) adminPatchTask(w http.ResponseWriter, r *http.Request) {
	var body taskBody
	if !decodeJSON(w, r, &body) {
		return
	}
	patch := store.TaskPatch{
		Title: body.Title, Message: body.Message,
		RewardMinor: body.RewardMinor, MaxClaims: body.MaxClaims,
		Status: body.Status, ExpiresAt: body.ExpiresAt,
	}
	if body.ToPhone != nil {
		phone := normalizePhone(*body.ToPhone)
		if !validPhone(phone) {
			writeError(w, r, http.StatusBadRequest, "invalid_phone")
			return
		}
		patch.ToPhone = &phone
	}
	if body.Country != nil {
		country := strings.ToUpper(strings.TrimSpace(*body.Country))
		patch.Country = &country
	}
	if body.Currency != nil {
		currency := strings.ToUpper(strings.TrimSpace(*body.Currency))
		patch.Currency = &currency
	}
	if body.Active != nil && patch.Status == nil {
		status := "disabled"
		if *body.Active {
			status = "active"
		}
		patch.Status = &status
	}
	if patch.Status != nil && *patch.Status != "active" && *patch.Status != "disabled" {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if patch.RewardMinor != nil && *patch.RewardMinor < 0 {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if patch.MaxClaims != nil && *patch.MaxClaims < 1 {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	task, err := s.db.UpdateTask(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) adminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.db.ListUsers(r.Context(),
		r.URL.Query().Get("q"), r.URL.Query().Get("status"), 200)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) adminUserDetail(w http.ResponseWriter, r *http.Request) {
	detail, err := s.db.UserDetail(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	// Panel wala roop: {user, number, tasks, wallet}; vivaran ke
	// baaki khetr user ke andar bhi rehte hain.
	writeJSON(w, http.StatusOK, map[string]any{
		"user":   detail,
		"number": detail.Number,
		"tasks":  detail.Claims,
		"wallet": map[string]any{
			"balance_minor": detail.WalletBalanceMinor,
			"currency":      detail.Currency,
			"balances":      detail.Balances,
			"entries":       detail.Entries,
		},
		"withdrawals": detail.Withdrawals,
	})
}

func (s *Server) adminPatchUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status       *string `json:"status"`
		Suspended    *bool   `json:"suspended"`
		WalletFrozen *bool   `json:"wallet_frozen"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Suspended != nil && body.Status == nil {
		status := "active"
		if *body.Suspended {
			status = "disabled"
		}
		body.Status = &status
	}
	if body.Status != nil && *body.Status == "suspended" {
		status := "disabled"
		body.Status = &status
	}
	if body.Status != nil && *body.Status != "active" && *body.Status != "disabled" {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	user, err := s.db.PatchUser(r.Context(), r.PathValue("id"), body.Status, body.WalletFrozen)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) adminListWithdrawals(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.ListWithdrawals(r.Context(), r.URL.Query().Get("status"), 200)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"withdrawals": list})
}

func (s *Server) decideWithdrawal(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Note string `json:"note"`
		}
		if r.ContentLength > 0 && !decodeJSON(w, r, &body) {
			return
		}
		withdrawal, err := s.db.DecideWithdrawal(r.Context(),
			r.PathValue("id"), approve, strings.TrimSpace(body.Note))
		if err != nil {
			s.storeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"withdrawal": withdrawal})
	}
}

func (s *Server) adminApproveWithdrawal(w http.ResponseWriter, r *http.Request) {
	s.decideWithdrawal(true)(w, r)
}

func (s *Server) adminRejectWithdrawal(w http.ResponseWriter, r *http.Request) {
	s.decideWithdrawal(false)(w, r)
}

func (s *Server) adminGetAnnouncement(w http.ResponseWriter, r *http.Request) {
	a, err := s.db.GetAnnouncement(r.Context())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcement": a})
}

func (s *Server) adminPutAnnouncement(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title  string `json:"title"`
		Body   string `json:"body"`
		Text   string `json:"text"`
		Active bool   `json:"active"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Body) == "" {
		body.Body = body.Text
	}
	a, err := s.db.PutAnnouncement(r.Context(),
		strings.TrimSpace(body.Title), strings.TrimSpace(body.Body), body.Active)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcement": a})
}

func (s *Server) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.db.GetSettings(r.Context())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

func (s *Server) adminPutSettings(w http.ResponseWriter, r *http.Request) {
	var settings store.Settings
	if !decodeJSON(w, r, &settings) {
		return
	}
	// Ank khali (null) chalega; bhara ho to sakaratmak hona chahiye.
	for _, v := range []*int{settings.DailyTaskLimit, settings.HourlyTaskLimit, settings.ClaimTTLMinutes} {
		if v != nil && *v < 0 {
			writeError(w, r, http.StatusBadRequest, "bad_request")
			return
		}
	}
	if settings.MinWithdrawalMinor != nil && *settings.MinWithdrawalMinor < 0 {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if err := s.db.PutSettings(r.Context(), settings); err != nil {
		s.storeError(w, r, err)
		return
	}
	settings.Maintenance = settings.Maintenance || settings.MaintenanceMode
	settings.MaintenanceMode = settings.Maintenance
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

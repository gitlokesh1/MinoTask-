package api

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"taskplatform/internal/store"
	"taskplatform/internal/wapix"
)

const userSessionTTL = 30 * 24 * time.Hour

func (s *Server) settingsOr500(w http.ResponseWriter, r *http.Request) (store.Settings, bool) {
	settings, err := s.db.GetSettings(r.Context())
	if err != nil {
		log.Printf("api: settings: %v", err)
		writeError(w, r, http.StatusInternalServerError, "server_error")
		return settings, false
	}
	return settings, true
}

// maintenanceGuard dekhbhal ke samay user ke likhne wale kaam rokta hai.
func (s *Server) maintenanceGuard(w http.ResponseWriter, r *http.Request) bool {
	settings, ok := s.settingsOr500(w, r)
	if !ok {
		return false
	}
	if settings.Maintenance {
		writeError(w, r, http.StatusServiceUnavailable, "maintenance")
		return false
	}
	return true
}

func (s *Server) issueUserSession(w http.ResponseWriter, r *http.Request, user *store.User, status int) {
	token, hash, err := newToken()
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	if err := s.db.CreateSession(r.Context(), hash, "user", user.ID, userSessionTTL); err != nil {
		log.Printf("api: session banana: %v", err)
		writeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	setSessionCookie(w, userCookie, token, userSessionTTL)
	writeJSON(w, status, map[string]any{"user": user, "token": token})
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Country  string `json:"country"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	body.Country = strings.ToUpper(strings.TrimSpace(body.Country))
	if body.Name == "" || !strings.Contains(body.Email, "@") || len(body.Country) > 8 {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if len(body.Password) < 8 {
		writeError(w, r, http.StatusBadRequest, "weak_password")
		return
	}
	if !s.limiter.allow("signup:" + clientIP(r) + ":" + body.Email) {
		writeError(w, r, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	settings, ok := s.settingsOr500(w, r)
	if !ok {
		return
	}
	if settings.Maintenance {
		writeError(w, r, http.StatusServiceUnavailable, "maintenance")
		return
	}
	if !settings.SignupEnabled {
		writeError(w, r, http.StatusForbidden, "signup_closed")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	user, err := s.db.CreateUser(r.Context(), body.Name, body.Email, string(hash), body.Country)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	s.issueUserSession(w, r, user, http.StatusCreated)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	if !s.limiter.allow("login:" + clientIP(r) + ":" + body.Email) {
		writeError(w, r, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	user, err := s.db.UserByEmail(r.Context(), body.Email)
	if err != nil {
		// Samay ka antar pehchan na khole: nakli jaanch bhi karo.
		_ = bcrypt.CompareHashAndPassword(
			[]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"),
			[]byte(body.Password))
		writeError(w, r, http.StatusUnauthorized, "invalid_login")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash()), []byte(body.Password)) != nil {
		writeError(w, r, http.StatusUnauthorized, "invalid_login")
		return
	}
	if user.Status != "active" {
		writeError(w, r, http.StatusForbidden, "account_disabled")
		return
	}
	s.issueUserSession(w, r, user, http.StatusOK)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token := requestToken(r, userCookie); token != "" {
		_ = s.db.DeleteSession(r.Context(), tokenHash(token))
	}
	clearSessionCookie(w, userCookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"user": userFrom(r)})
}

// linkNumber WapiX me instance banakar (ya purana lekar) link shuru
// karta hai. Phone bhara = pairing code, khali = QR.
func (s *Server) linkNumber(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	var body struct {
		Phone string `json:"phone"`
	}
	if r.ContentLength > 0 && !decodeJSON(w, r, &body) {
		return
	}
	phone := normalizePhone(body.Phone)
	if body.Phone != "" && !validPhone(phone) {
		writeError(w, r, http.StatusBadRequest, "invalid_phone")
		return
	}
	if !s.maintenanceGuard(w, r) {
		return
	}
	if !s.wapix.Configured() {
		writeError(w, r, http.StatusServiceUnavailable, "gateway_not_set")
		return
	}
	// Ek number ek khata — WapiX ko bulane se pehle hi jaanch.
	if phone != "" {
		owner, err := s.db.PhoneOwner(r.Context(), phone)
		if err != nil {
			s.storeError(w, r, err)
			return
		}
		if owner != "" && owner != user.ID {
			writeError(w, r, http.StatusConflict, "phone_taken")
			return
		}
	}
	number, err := s.db.NumberByUser(r.Context(), user.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.storeError(w, r, err)
		return
	}
	if number != nil && number.State == store.NumberConnected {
		writeError(w, r, http.StatusConflict, "already_linked")
		return
	}
	if number != nil && number.State == store.NumberDuplicate {
		writeError(w, r, http.StatusConflict, "phone_taken")
		return
	}
	if number == nil {
		inst, err := s.wapix.CreateInstance(r.Context(), "user-"+user.ID[:8])
		if err != nil {
			s.gatewayError(w, r, err)
			return
		}
		number, err = s.db.SaveNumberInstance(r.Context(), user.ID, inst.ID, phone)
		if err != nil {
			s.storeError(w, r, err)
			return
		}
	}
	res, err := s.wapix.Link(r.Context(), number.WapixInstanceID, phone)
	if err != nil {
		var werr *wapix.Error
		if errors.As(err, &werr) && werr.Status == http.StatusConflict {
			writeError(w, r, http.StatusConflict, "already_linked")
			return
		}
		s.gatewayError(w, r, err)
		return
	}
	if err := s.db.SetNumberLinkPending(r.Context(), user.ID, phone); err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"qr":           res.QR,
		"pairing_code": res.PairingCode,
		"state":        store.NumberLinkPending,
		"phone":        phone,
	})
}

func (s *Server) gatewayError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, wapix.ErrNotConfigured) {
		writeError(w, r, http.StatusServiceUnavailable, "gateway_not_set")
		return
	}
	log.Printf("api: wapix %s: %v", r.URL.Path, err)
	writeError(w, r, http.StatusBadGateway, "gateway_error")
}

func (s *Server) getNumber(w http.ResponseWriter, r *http.Request) {
	number, err := s.db.NumberByUser(r.Context(), userFrom(r).ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"state": "not_linked", "phone": ""})
		return
	}
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, number)
}

// eligibility task milne ki shart batata hai (number juda ho).
func (s *Server) eligibility(r *http.Request, user *store.User) (bool, string) {
	number, err := s.db.NumberByUser(r.Context(), user.ID)
	if err != nil {
		return false, "number_not_ready"
	}
	switch number.State {
	case store.NumberConnected:
		return true, ""
	case store.NumberRestricted:
		return false, "number_restricted"
	default:
		return false, "number_not_ready"
	}
}

func (s *Server) availableTasks(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	eligible, reason := s.eligibility(r, user)
	if !eligible {
		writeJSON(w, http.StatusOK, map[string]any{
			"tasks": []store.Task{}, "eligible": false, "reason": reason,
		})
		return
	}
	tasks, err := s.db.AvailableTasks(r.Context(), user, 100)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tasks": tasks, "eligible": true, "reason": "",
	})
}

func (s *Server) claimTask(w http.ResponseWriter, r *http.Request) {
	if !s.maintenanceGuard(w, r) {
		return
	}
	settings, ok := s.settingsOr500(w, r)
	if !ok {
		return
	}
	claim, err := s.db.ClaimTask(r.Context(), userFrom(r), r.PathValue("id"), settings)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"claim": claim})
}

// sendTask tay message WapiX se bhejta hai. Pushti webhook se aayegi;
// yahan sirf kataar me dalna hai (202). Idempotency-Key = claim id,
// isliye dohra dabana dohra message nahi bhejega.
func (s *Server) sendTask(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	if !s.maintenanceGuard(w, r) {
		return
	}
	if !s.wapix.Configured() {
		writeError(w, r, http.StatusServiceUnavailable, "gateway_not_set")
		return
	}
	claim, task, number, err := s.db.ClaimForSend(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if number.State != store.NumberConnected {
		code := "number_not_ready"
		if number.State == store.NumberRestricted {
			code = "number_restricted"
		}
		writeError(w, r, http.StatusForbidden, code)
		return
	}
	res, err := s.wapix.SendText(r.Context(), number.WapixInstanceID,
		task.ToPhone, task.Message, claim.ID)
	if err != nil {
		s.gatewayError(w, r, err)
		return
	}
	updated, err := s.db.MarkClaimSent(r.Context(), claim.ID, res.MessageID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"claim": updated, "message_id": res.MessageID, "status": "sent_pending",
	})
}

func (s *Server) myTasks(w http.ResponseWriter, r *http.Request) {
	claims, err := s.db.MyClaims(r.Context(), userFrom(r).ID, 100)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"claims": claims})
}

func (s *Server) wallet(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	balances, err := s.db.Balances(r.Context(), user.ID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	entries, err := s.db.WalletEntries(r.Context(), user.ID, 100)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"balances": balances, "entries": entries,
		"wallet_frozen": user.WalletFrozen,
	})
}

func (s *Server) createWithdrawal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AmountMinor int64  `json:"amount_minor"`
		Amount      int64  `json:"amount"` // purana naam bhi chalega
		Currency    string `json:"currency"`
		Method      string `json:"method"`
		Details     string `json:"details"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	amount := body.AmountMinor
	if amount == 0 {
		amount = body.Amount
	}
	body.Method = strings.TrimSpace(body.Method)
	body.Details = strings.TrimSpace(body.Details)
	body.Currency = strings.ToUpper(strings.TrimSpace(body.Currency))
	if amount <= 0 || body.Method == "" || body.Details == "" {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if !s.maintenanceGuard(w, r) {
		return
	}
	settings, ok := s.settingsOr500(w, r)
	if !ok {
		return
	}
	if settings.MinWithdrawalMinor != nil && amount < *settings.MinWithdrawalMinor {
		writeError(w, r, http.StatusBadRequest, "below_minimum")
		return
	}
	withdrawal, err := s.db.CreateWithdrawal(r.Context(), userFrom(r),
		amount, body.Currency, body.Method, body.Details, settings)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"withdrawal": withdrawal})
}

func (s *Server) myWithdrawals(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.MyWithdrawals(r.Context(), userFrom(r).ID, 100)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"withdrawals": list})
}

func (s *Server) announcement(w http.ResponseWriter, r *http.Request) {
	a, err := s.db.GetAnnouncement(r.Context())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if !a.Active {
		writeJSON(w, http.StatusOK, map[string]any{"announcement": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcement": a})
}

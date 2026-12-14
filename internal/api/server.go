// Package api platform ka HTTP darwaza hai.
//
// Admin sirf gupt raaste ke neeche hai: panel GET /<ADMIN_PATH>,
// API /api/<ADMIN_PATH>/... Gupt raasta set na ho ya galat ho to
// sab 404 — public satah par admin ka koi nishan nahi.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"taskplatform/internal/config"
	"taskplatform/internal/store"
	"taskplatform/internal/wapix"
)

type Server struct {
	cfg   config.Config
	db    *store.DB
	wapix *wapix.Client

	adminPassHash string
	limiter       *rateLimiter
}

func New(cfg config.Config, db *store.DB, wx *wapix.Client) (*Server, error) {
	s := &Server{cfg: cfg, db: db, wapix: wx, limiter: newRateLimiter()}
	s.adminPassHash = cfg.AdminPassHash
	if s.adminPassHash == "" && cfg.AdminPassword != "" {
		// Pehle boot par hash karke sirf yaad me rakho.
		hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		s.adminPassHash = string(hash)
	}
	return s, nil
}

// Handler saare raaste jodta hai. Admin raaste sirf tab bante hain
// jab gupt raasta aur admin pehchan dono set hon.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /{$}", s.publicHome)
	mux.HandleFunc("POST /webhooks/wapix", s.webhook)

	// User API (page baad me; API abhi se hai).
	mux.HandleFunc("POST /api/auth/signup", s.signup)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.requireUser(s.logout))
	mux.HandleFunc("GET /api/auth/me", s.requireUser(s.me))
	mux.HandleFunc("POST /api/number/link", s.requireUser(s.linkNumber))
	mux.HandleFunc("GET /api/number", s.requireUser(s.getNumber))
	mux.HandleFunc("GET /api/tasks/available", s.requireUser(s.availableTasks))
	mux.HandleFunc("POST /api/tasks/{id}/claim", s.requireUser(s.claimTask))
	mux.HandleFunc("POST /api/tasks/{id}/send", s.requireUser(s.sendTask))
	mux.HandleFunc("GET /api/tasks/mine", s.requireUser(s.myTasks))
	mux.HandleFunc("GET /api/wallet", s.requireUser(s.wallet))
	mux.HandleFunc("POST /api/withdrawals", s.requireUser(s.createWithdrawal))
	mux.HandleFunc("GET /api/withdrawals", s.requireUser(s.myWithdrawals))
	mux.HandleFunc("GET /api/announcement", s.announcement)

	if s.cfg.AdminEnabled() {
		p := s.cfg.AdminPath
		api := "/api/" + p
		mux.HandleFunc("POST "+api+"/auth/login", s.adminLogin)
		mux.HandleFunc("POST "+api+"/auth/logout", s.requireAdmin(s.adminLogout))
		mux.HandleFunc("GET "+api+"/auth/me", s.requireAdmin(s.adminMe))
		mux.HandleFunc("GET "+api+"/overview", s.requireAdmin(s.adminOverview))
		mux.HandleFunc("GET "+api+"/tasks", s.requireAdmin(s.adminListTasks))
		mux.HandleFunc("POST "+api+"/tasks", s.requireAdmin(s.adminCreateTask))
		mux.HandleFunc("PATCH "+api+"/tasks/{id}", s.requireAdmin(s.adminPatchTask))
		mux.HandleFunc("GET "+api+"/users", s.requireAdmin(s.adminListUsers))
		mux.HandleFunc("GET "+api+"/users/{id}", s.requireAdmin(s.adminUserDetail))
		mux.HandleFunc("PATCH "+api+"/users/{id}", s.requireAdmin(s.adminPatchUser))
		mux.HandleFunc("GET "+api+"/withdrawals", s.requireAdmin(s.adminListWithdrawals))
		mux.HandleFunc("POST "+api+"/withdrawals/{id}/approve", s.requireAdmin(s.adminApproveWithdrawal))
		mux.HandleFunc("POST "+api+"/withdrawals/{id}/reject", s.requireAdmin(s.adminRejectWithdrawal))
		mux.HandleFunc("GET "+api+"/announcement", s.requireAdmin(s.adminGetAnnouncement))
		mux.HandleFunc("PUT "+api+"/announcement", s.requireAdmin(s.adminPutAnnouncement))
		mux.HandleFunc("GET "+api+"/settings", s.requireAdmin(s.adminGetSettings))
		mux.HandleFunc("PUT "+api+"/settings", s.requireAdmin(s.adminPutSettings))
		// Panel: gupt raaste ke neeche hi static + SPA fallback.
		mux.HandleFunc("GET /"+p, s.servePanel)
		mux.HandleFunc("GET /"+p+"/", s.servePanel)
	}

	// Baaki sab 404 — admin ka koi sanket nahi.
	mux.HandleFunc("/", s.notFound)
	return recoverMiddleware(mux)
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("api: panic %s %s: %v", r.Method, r.URL.Path, rec)
				writeError(w, r, http.StatusInternalServerError, "server_error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// publicHome saada page hai — admin/panel ka koi nishan nahi.
func (s *Server) publicHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Task Platform</title>
<style>body{font-family:system-ui,sans-serif;margin:0;min-height:100vh;
display:grid;place-items:center;background:#eef2ff;color:#1e1b4b}
main{text-align:center;padding:24px}h1{color:#3730a3;font-size:28px}
p{color:#475569}</style></head>
<body><main><h1>Task Platform</h1><p>Service is running.</p></main></body></html>`))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	http.NotFound(w, r)
}

// servePanel web/dist ko gupt raaste ke neeche deta hai.
// index.html me asset raaste gupt raaste se jod diye jaate hain taaki
// build ka base jo bhi ho, panel yahin se khule.
func (s *Server) servePanel(w http.ResponseWriter, r *http.Request) {
	prefix := "/" + s.cfg.AdminPath
	rel := strings.TrimPrefix(r.URL.Path, prefix)
	rel = strings.TrimPrefix(rel, "/")
	if rel != "" {
		clean := filepath.Clean("/" + rel)
		full := filepath.Join(s.cfg.WebDir, clean)
		if strings.HasPrefix(full, filepath.Clean(s.cfg.WebDir)+string(os.PathSeparator)) {
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				http.ServeFile(w, r, full)
				return
			}
		}
		// Asset jaisa raasta (extension wala) na mile to 404,
		// baaki SPA raaste index par.
		if strings.Contains(filepath.Base(rel), ".") {
			http.NotFound(w, r)
			return
		}
	}
	indexPath := filepath.Join(s.cfg.WebDir, "index.html")
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	html := string(raw)
	html = strings.ReplaceAll(html, `"/assets/`, `"`+prefix+`/assets/`)
	html = strings.ReplaceAll(html, `'./assets/`, `'`+prefix+`/assets/`)
	html = strings.ReplaceAll(html, `"./assets/`, `"`+prefix+`/assets/`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(html))
}

// --- Sahayak ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code string) {
	writeJSON(w, status, map[string]string{"error": errorText(r, code), "code": code})
}

// storeError store ki galti ko sahi HTTP jawab me badalta hai.
func (s *Server) storeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrEmailTaken):
		writeError(w, r, http.StatusConflict, "email_taken")
	case errors.Is(err, store.ErrPhoneTaken):
		writeError(w, r, http.StatusConflict, "phone_taken")
	case errors.Is(err, store.ErrAlreadyClaimed):
		writeError(w, r, http.StatusConflict, "already_claimed")
	case errors.Is(err, store.ErrTaskFull):
		writeError(w, r, http.StatusConflict, "task_full")
	case errors.Is(err, store.ErrTaskClosed):
		writeError(w, r, http.StatusConflict, "task_closed")
	case errors.Is(err, store.ErrRateLimited):
		writeError(w, r, http.StatusTooManyRequests, "rate_limited")
	case errors.Is(err, store.ErrNotEligible):
		writeError(w, r, http.StatusForbidden, "number_not_ready")
	case errors.Is(err, store.ErrInsufficient):
		writeError(w, r, http.StatusBadRequest, "insufficient")
	case errors.Is(err, store.ErrWalletFrozen):
		writeError(w, r, http.StatusForbidden, "wallet_frozen")
	case errors.Is(err, store.ErrBadState):
		writeError(w, r, http.StatusConflict, "bad_state")
	default:
		log.Printf("api: %s %s: %v", r.Method, r.URL.Path, err)
		writeError(w, r, http.StatusInternalServerError, "server_error")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

// --- Session ---

const (
	userCookie  = "platform_session"
	adminCookie = "platform_admin"
)

func newToken() (token, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(buf)
	return token, tokenHash(token), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func requestToken(r *http.Request, cookieName string) string {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func setSessionCookie(w http.ResponseWriter, name, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

type ctxKey int

const userCtxKey ctxKey = iota

func userFrom(r *http.Request) *store.User {
	u, _ := r.Context().Value(userCtxKey).(*store.User)
	return u
}

func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := requestToken(r, userCookie)
		if token == "" {
			writeError(w, r, http.StatusUnauthorized, "unauthorized")
			return
		}
		kind, user, err := s.db.SessionLookup(r.Context(), tokenHash(token))
		if err != nil || kind != "user" || user == nil {
			writeError(w, r, http.StatusUnauthorized, "unauthorized")
			return
		}
		if user.Status != "active" {
			writeError(w, r, http.StatusForbidden, "account_disabled")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userCtxKey, user)))
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := requestToken(r, adminCookie)
		if token == "" {
			writeError(w, r, http.StatusUnauthorized, "unauthorized")
			return
		}
		kind, _, err := s.db.SessionLookup(r.Context(), tokenHash(token))
		if err != nil || kind != "admin" {
			writeError(w, r, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

// --- Login rate-limit (yaad me, IP + pehchan par) ---

type rateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]time.Time{}, limit: 10, window: 10 * time.Minute}
}

// allow koshish darj karke batata hai ki seema ke andar hai ya nahi.
func (l *rateLimiter) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	if len(l.hits) > 10000 {
		// Yaad phoolne na paaye: purani pravishtiyan saaf karo.
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
}

func validPhone(phone string) bool {
	if len(phone) < 7 || len(phone) > 15 {
		return false
	}
	for _, c := range phone {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// normalizePhone +, space, dash hatakar sirf ank rakhta hai.
func normalizePhone(raw string) string {
	var b strings.Builder
	for _, c := range strings.TrimSpace(raw) {
		if c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

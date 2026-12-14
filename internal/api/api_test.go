package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"taskplatform/internal/config"
	"taskplatform/internal/store"
	"taskplatform/internal/wapix"
)

// --- Unit test (bina DB) ---

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"event":"message.sent"}`)
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))
	if !verifySignature("test-secret", body, sig) {
		t.Fatal("sahi dastakhat nakaar diya")
	}
	if verifySignature("test-secret", body, strings.Repeat("0", 64)) {
		t.Fatal("galat dastakhat maan liya")
	}
	if verifySignature("dusra-secret", body, sig) {
		t.Fatal("dusre secret ka dastakhat maan liya")
	}
}

func TestAdminPathNormalize(t *testing.T) {
	if got := config.NormalizeAdminPath("/gupt-raasta-123/"); got != "gupt-raasta-123" {
		t.Fatalf("normalize: %q", got)
	}
	for _, bad := range []string{"", "admin", "api", "a/b", "ab", "raasta space", "health"} {
		if got := config.NormalizeAdminPath(bad); got != "" {
			t.Fatalf("%q ko %q maan liya, admin band hona chahiye tha", bad, got)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	l := newRateLimiter()
	for i := 0; i < l.limit; i++ {
		if !l.allow("k") {
			t.Fatalf("koshish %d roki gayi", i)
		}
	}
	if l.allow("k") {
		t.Fatal("seema ke baad bhi koshish chali")
	}
	if !l.allow("dusri") {
		t.Fatal("dusri pehchan bhi ruk gayi")
	}
}

func TestErrorI18n(t *testing.T) {
	for code, texts := range errorTexts {
		for i, text := range texts {
			if text == "" {
				t.Fatalf("code %s bhasha %d khali hai", code, i)
			}
		}
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Accept-Language", "hi-IN")
	if langOf(req) != 1 {
		t.Fatal("hi pehchan nahi hui")
	}
	req.Header.Set("X-Platform-Language", "zh")
	if langOf(req) != 2 {
		t.Fatal("zh pehchan nahi hui")
	}
}

// --- Integration test (asal PostgreSQL + nakli WapiX) ---
// TEST_DATABASE_URL set ho tabhi chalta hai.

type fakeWapix struct {
	mu        sync.Mutex
	instances int
	messages  map[string]string // idempotency-key -> message_id
	counter   int
}

func (f *fakeWapix) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/instances", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.instances++
		id := fmt.Sprintf("inst-%d", f.instances)
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": id, "name": "x", "phone": "", "state": "link_pending"})
	})
	mux.HandleFunc("POST /api/v1/instances/{id}/link", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"instance_id": r.PathValue("id"), "qr": "", "pairing_code": "12345678",
			"state": "link_pending"})
	})
	mux.HandleFunc("POST /api/v1/instances/{id}/messages/text", func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.messages == nil {
			f.messages = map[string]string{}
		}
		msgID, ok := f.messages[key]
		if !ok {
			f.counter++
			msgID = fmt.Sprintf("msg-%d", f.counter)
			f.messages[key] = msgID
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message_id": msgID, "instance_id": r.PathValue("id"), "status": "queued"})
	})
	return mux
}

type testEnv struct {
	t       *testing.T
	base    string
	admin   string // gupt raaste wala API aadhaar
	secret  string
	adminTk string
}

func setupIntegration(t *testing.T) *testEnv {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL set nahi — integration test chhoda")
	}
	ctx := context.Background()
	db, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(db.Close)
	// Saaf suthri shuruaat.
	if _, err := db.Pool().Exec(ctx, `
		TRUNCATE users, sessions, numbers, tasks, claims, wallet_entries,
			withdrawals, webhook_events, settings RESTART IDENTITY CASCADE;
		UPDATE announcement SET title='', body='', active=false WHERE id=1`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	fake := &fakeWapix{}
	wxServer := httptest.NewServer(fake.handler())
	t.Cleanup(wxServer.Close)

	cfg := config.Config{
		AdminPath:     "test-gupt-raasta",
		AdminEmail:    "admin@example.com",
		AdminPassword: "test-admin-password",
		WebhookSecret: "test-webhook-secret",
		WebDir:        t.TempDir(),
	}
	server, err := New(cfg, db, wapix.New(wxServer.URL, "test-api-key"))
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	env := &testEnv{t: t, base: httpServer.URL,
		admin: httpServer.URL + "/api/test-gupt-raasta", secret: cfg.WebhookSecret}
	// Admin login karke token rakho.
	status, out := env.call("POST", env.admin+"/auth/login", "",
		map[string]string{"email": "admin@example.com", "password": "test-admin-password"})
	if status != http.StatusOK {
		t.Fatalf("admin login: %d %v", status, out)
	}
	env.adminTk = out["token"].(string)
	return env
}

func (e *testEnv) call(method, url, token string, body any) (int, map[string]any) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (e *testEnv) webhook(event, eventID, instanceID string, data map[string]any, sign bool) (int, map[string]any) {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{
		"event": event, "event_id": eventID, "instance_id": instanceID, "data": data})
	req, _ := http.NewRequest("POST", e.base+"/webhooks/wapix", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-WapiX-Event", event)
	req.Header.Set("X-WapiX-Event-ID", eventID)
	if sign {
		mac := hmac.New(sha256.New, []byte(e.secret))
		mac.Write(body)
		req.Header.Set("X-WapiX-Signature", hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// signupLinkUser khata banakar number jodta hai aur webhook se
// connected kar deta hai. Instance id fake kram se milti hai.
func (e *testEnv) signupLinkUser(email, phone string, instanceSeq int) string {
	e.t.Helper()
	status, out := e.call("POST", e.base+"/api/auth/signup", "", map[string]string{
		"name": "Test User", "email": email, "password": "test-password-1", "country": "IN"})
	if status != http.StatusCreated {
		e.t.Fatalf("signup %s: %d %v", email, status, out)
	}
	token := out["token"].(string)
	status, out = e.call("POST", e.base+"/api/number/link", token,
		map[string]string{"phone": phone})
	if status != http.StatusOK || out["pairing_code"] == "" {
		e.t.Fatalf("link %s: %d %v", email, status, out)
	}
	inst := fmt.Sprintf("inst-%d", instanceSeq)
	if status, out := e.webhook("instance.pair_success", "evt-pair-"+inst, inst,
		map[string]any{"instance_id": inst, "state": "disconnected", "phone": phone}, true); status != 200 {
		e.t.Fatalf("pair webhook: %d %v", status, out)
	}
	if status, out := e.webhook("instance.connected", "evt-conn-"+inst, inst,
		map[string]any{"instance_id": inst, "phone": phone}, true); status != 200 {
		e.t.Fatalf("connected webhook: %d %v", status, out)
	}
	return token
}

func (e *testEnv) createTask(reward int64, maxClaims int) string {
	e.t.Helper()
	status, out := e.call("POST", e.admin+"/tasks", e.adminTk, map[string]any{
		"title": "Test task", "to_phone": "919999999999", "message": "Namaste",
		"country": "IN", "reward_minor": reward, "currency": "INR",
		"max_claims": maxClaims})
	if status != http.StatusCreated {
		e.t.Fatalf("task banana: %d %v", status, out)
	}
	return out["task"].(map[string]any)["id"].(string)
}

func (e *testEnv) balance(token string) int64 {
	e.t.Helper()
	status, out := e.call("GET", e.base+"/api/wallet", token, nil)
	if status != http.StatusOK {
		e.t.Fatalf("wallet: %d %v", status, out)
	}
	for _, b := range out["balances"].([]any) {
		bal := b.(map[string]any)
		if bal["currency"] == "INR" {
			return int64(bal["balance_minor"].(float64))
		}
	}
	return 0
}

func TestAdminRaasta404(t *testing.T) {
	env := setupIntegration(t)
	for _, path := range []string{
		"/admin", "/api/admin/overview", "/api/galal-raasta/overview",
		"/api/test-gupt-raasta-galti/overview", "/login",
	} {
		status, _ := env.call("GET", env.base+path, env.adminTk, nil)
		if status != http.StatusNotFound {
			t.Fatalf("%s par %d aaya, 404 chahiye tha", path, status)
		}
	}
	// Sahi raaste par bina login 401, login ke saath 200.
	if status, _ := env.call("GET", env.admin+"/overview", "", nil); status != 401 {
		t.Fatalf("bina login overview: %d", status)
	}
	if status, out := env.call("GET", env.admin+"/overview", env.adminTk, nil); status != 200 {
		t.Fatalf("overview: %d %v", status, out)
	}
	// Settings ke ank khali (null) aane chahiye.
	_, out := env.call("GET", env.admin+"/settings", env.adminTk, nil)
	settings := out["settings"].(map[string]any)
	if settings["daily_task_limit"] != nil || settings["min_withdrawal_minor"] != nil {
		t.Fatalf("settings ank pehle se bhare hain: %v", settings)
	}
}

func TestPooraPravahWalletAurNikaasi(t *testing.T) {
	env := setupIntegration(t)
	user1 := env.signupLinkUser("u1@example.com", "911111111111", 1)
	user2 := env.signupLinkUser("u2@example.com", "912222222222", 2)
	taskID := env.createTask(500, 1)

	// Claim niyam: pehla chalega, dohra nahi, dusre ko sthan nahi.
	if status, out := env.call("POST", env.base+"/api/tasks/"+taskID+"/claim", user1, nil); status != 201 {
		t.Fatalf("claim: %d %v", status, out)
	}
	if status, out := env.call("POST", env.base+"/api/tasks/"+taskID+"/claim", user1, nil); status != 409 || out["code"] != "already_claimed" {
		t.Fatalf("dohra claim: %d %v", status, out)
	}
	if status, out := env.call("POST", env.base+"/api/tasks/"+taskID+"/claim", user2, nil); status != 409 || out["code"] != "task_full" {
		t.Fatalf("bhara task claim: %d %v", status, out)
	}

	// Bhejo -> 202, message_id mile.
	status, out := env.call("POST", env.base+"/api/tasks/"+taskID+"/send", user1, nil)
	if status != http.StatusAccepted {
		t.Fatalf("send: %d %v", status, out)
	}
	msgID := out["message_id"].(string)

	// Galat dastakhat wala webhook nakaara jaye, paisa na jude.
	if status, _ := env.webhook("message.sent", "evt-sent-1", "inst-1",
		map[string]any{"message_id": msgID, "instance_id": "inst-1"}, false); status != 401 {
		t.Fatalf("bina dastakhat webhook: %d", status)
	}
	if got := env.balance(user1); got != 0 {
		t.Fatalf("bina pushti paisa jud gaya: %d", got)
	}

	// Sahi webhook: task poora + wallet entry.
	if status, out := env.webhook("message.sent", "evt-sent-1", "inst-1",
		map[string]any{"message_id": msgID, "instance_id": "inst-1",
			"to": "919999999999", "kind": "text", "wa_message_id": "WA1"}, true); status != 200 {
		t.Fatalf("sent webhook: %d %v", status, out)
	}
	if got := env.balance(user1); got != 500 {
		t.Fatalf("wallet shesh %d, 500 chahiye tha", got)
	}
	// Dohra event: duplicate, paisa dobara nahi.
	status, out = env.webhook("message.sent", "evt-sent-1", "inst-1",
		map[string]any{"message_id": msgID, "instance_id": "inst-1"}, true)
	if status != 200 || out["duplicate"] != true {
		t.Fatalf("dohra event: %d %v", status, out)
	}
	// Naya event_id par wahi message: bhi dohra paisa nahi.
	if status, _ := env.webhook("message.sent", "evt-sent-2", "inst-1",
		map[string]any{"message_id": msgID, "instance_id": "inst-1"}, true); status != 200 {
		t.Fatalf("dusra sent webhook: %d", status)
	}
	if got := env.balance(user1); got != 500 {
		t.Fatalf("dohra paisa jud gaya: %d", got)
	}

	// Nikaasi hold: 200 roko, shesh 300; 400 ki maang nakaari.
	status, out = env.call("POST", env.base+"/api/withdrawals", user1, map[string]any{
		"amount_minor": 200, "method": "upi", "details": "test@upi"})
	if status != 201 {
		t.Fatalf("nikaasi: %d %v", status, out)
	}
	wd1 := out["withdrawal"].(map[string]any)["id"].(string)
	if got := env.balance(user1); got != 300 {
		t.Fatalf("hold ke baad shesh %d, 300 chahiye tha", got)
	}
	if status, out := env.call("POST", env.base+"/api/withdrawals", user1, map[string]any{
		"amount_minor": 400, "method": "upi", "details": "test@upi"}); status != 400 {
		t.Fatalf("zyada nikaasi: %d %v", status, out)
	}
	// Mana karo: rakam wapas.
	if status, out := env.call("POST", env.admin+"/withdrawals/"+wd1+"/reject",
		env.adminTk, map[string]string{"note": "test"}); status != 200 {
		t.Fatalf("reject: %d %v", status, out)
	}
	if got := env.balance(user1); got != 500 {
		t.Fatalf("mana ke baad shesh %d, 500 chahiye tha", got)
	}
	// Poori rakam nikaalo, manzoori do; dobara faisla nakaara jaye.
	status, out = env.call("POST", env.base+"/api/withdrawals", user1, map[string]any{
		"amount_minor": 500, "method": "upi", "details": "test@upi"})
	if status != 201 {
		t.Fatalf("nikaasi 2: %d %v", status, out)
	}
	wd2 := out["withdrawal"].(map[string]any)["id"].(string)
	if status, out := env.call("POST", env.admin+"/withdrawals/"+wd2+"/approve",
		env.adminTk, map[string]string{"note": "bhej diya"}); status != 200 {
		t.Fatalf("approve: %d %v", status, out)
	}
	if got := env.balance(user1); got != 0 {
		t.Fatalf("manzoori ke baad shesh %d, 0 chahiye tha", got)
	}
	if status, _ := env.call("POST", env.admin+"/withdrawals/"+wd2+"/approve",
		env.adminTk, nil); status != 409 {
		t.Fatalf("dohra faisla: %d", status)
	}
}

func TestMessageFailedAurRestricted(t *testing.T) {
	env := setupIntegration(t)
	user1 := env.signupLinkUser("f1@example.com", "913333333333", 1)
	taskID := env.createTask(300, 1)

	if status, _ := env.call("POST", env.base+"/api/tasks/"+taskID+"/claim", user1, nil); status != 201 {
		t.Fatalf("claim: %d", status)
	}
	status, out := env.call("POST", env.base+"/api/tasks/"+taskID+"/send", user1, nil)
	if status != 202 {
		t.Fatalf("send: %d %v", status, out)
	}
	msgID := out["message_id"].(string)
	// Fail khabar: claim band, task wapas uplabdh, paisa nahi.
	if status, _ := env.webhook("message.failed", "evt-fail-1", "inst-1",
		map[string]any{"message_id": msgID, "instance_id": "inst-1",
			"to": "919999999999", "kind": "text", "reason": "test fail", "attempts": 3}, true); status != 200 {
		t.Fatalf("failed webhook: %d", status)
	}
	if got := env.balance(user1); got != 0 {
		t.Fatalf("fail par paisa: %d", got)
	}
	if status, out := env.call("POST", env.base+"/api/tasks/"+taskID+"/claim", user1, nil); status != 201 {
		t.Fatalf("fail ke baad dobara claim: %d %v", status, out)
	}

	// Restricted: task band.
	if status, _ := env.webhook("instance.restricted", "evt-restr-1", "inst-1",
		map[string]any{"instance_id": "inst-1", "detail": "rok"}, true); status != 200 {
		t.Fatalf("restricted webhook: %d", status)
	}
	_, out = env.call("GET", env.base+"/api/tasks/available", user1, nil)
	if out["eligible"] != false || out["reason"] != "number_restricted" {
		t.Fatalf("restricted par uplabdhata: %v", out)
	}
	task2 := env.createTask(100, 5)
	if status, out := env.call("POST", env.base+"/api/tasks/"+task2+"/claim", user1, nil); status != 403 {
		t.Fatalf("restricted claim: %d %v", status, out)
	}
	// Logout par bhi rok.
	if status, _ := env.webhook("instance.logged_out", "evt-out-1", "inst-1",
		map[string]any{"instance_id": "inst-1"}, true); status != 200 {
		t.Fatalf("logout webhook: %d", status)
	}
	if status, _ := env.call("POST", env.base+"/api/tasks/"+task2+"/claim", user1, nil); status != 403 {
		t.Fatalf("logout claim: %d", status)
	}
}

func TestGatiSeemaSettingSe(t *testing.T) {
	env := setupIntegration(t)
	user1 := env.signupLinkUser("g1@example.com", "914444444444", 1)
	// Ghante ki seema 1 tay karo.
	if status, out := env.call("PUT", env.admin+"/settings", env.adminTk, map[string]any{
		"hourly_task_limit": 1, "daily_task_limit": nil,
		"min_withdrawal_minor": nil, "claim_ttl_minutes": nil,
		"signup_enabled": true, "maintenance": false}); status != 200 {
		t.Fatalf("settings: %d %v", status, out)
	}
	task1 := env.createTask(100, 5)
	task2 := env.createTask(100, 5)
	if status, _ := env.call("POST", env.base+"/api/tasks/"+task1+"/claim", user1, nil); status != 201 {
		t.Fatalf("pehla claim: %d", status)
	}
	if status, out := env.call("POST", env.base+"/api/tasks/"+task2+"/claim", user1, nil); status != 429 || out["code"] != "rate_limited" {
		t.Fatalf("seema ke baad claim: %d %v", status, out)
	}
}

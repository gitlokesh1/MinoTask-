package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"taskplatform/internal/store"
)

// verifySignature WapiX ke X-WapiX-Signature ki jaanch hai:
// body ka HMAC-SHA256 hex, secret se.
func verifySignature(secret string, body []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(signature))))
}

// webhook POST /webhooks/wapix — dastakhat jaanch (secret set ho to
// anivarya), phir store me ek transaction me lagu.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if s.cfg.WebhookSecret != "" &&
		!verifySignature(s.cfg.WebhookSecret, body, r.Header.Get("X-WapiX-Signature")) {
		writeError(w, r, http.StatusUnauthorized, "bad_signature")
		return
	}
	var ev store.WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil || ev.Event == "" {
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	if ev.EventID == "" {
		ev.EventID = r.Header.Get("X-WapiX-Event-ID")
	}
	if ev.EventID == "" {
		// Bina pehchan dohra-rok nahi ho sakta; khabar mat lo.
		writeError(w, r, http.StatusBadRequest, "bad_request")
		return
	}
	duplicate, err := s.db.ProcessWebhook(r.Context(), ev, body)
	if err != nil {
		log.Printf("api: webhook %s lagu nahi hua: %v", ev.Event, err)
		writeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "duplicate": duplicate})
}

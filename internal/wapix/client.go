// Package wapix WapiX gateway ki API ka grahak hai.
// Platform gateway ka ek aam customer hai: Bearer API key, webhook
// se pushti. Field naam WapiX code se pakke kiye gaye hain:
// sendText ka 202 jawab {message_id, instance_id, status:"queued"}.
package wapix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("wapix: base URL ya API key set nahi hai")

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("wapix: HTTP %d: %s", e.Status, e.Message)
}

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) Configured() bool { return c.baseURL != "" && c.apiKey != "" }

func (c *Client) do(ctx context.Context, method, path string, body any, headers map[string]string, out any) error {
	if !c.Configured() {
		return ErrNotConfigured
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("wapix: sampark fail: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &Error{Status: resp.StatusCode, Message: msg}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("wapix: jawab padhna fail: %w", err)
		}
	}
	return nil
}

type Instance struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	State string `json:"state"`
}

// CreateInstance POST /api/v1/instances -> 201
func (c *Client) CreateInstance(ctx context.Context, name string) (*Instance, error) {
	var inst Instance
	if err := c.do(ctx, http.MethodPost, "/api/v1/instances",
		map[string]string{"name": name}, nil, &inst); err != nil {
		return nil, err
	}
	if inst.ID == "" {
		return nil, errors.New("wapix: instance id khali aaya")
	}
	return &inst, nil
}

type LinkResult struct {
	InstanceID  string `json:"instance_id"`
	QR          string `json:"qr"`
	PairingCode string `json:"pairing_code"`
	State       string `json:"state"`
}

// Link POST /api/v1/instances/{id}/link — phone khali = QR,
// phone bhara = pairing code. Pehle se link ho to 409 Error.
func (c *Client) Link(ctx context.Context, instanceID, phone string) (*LinkResult, error) {
	var res LinkResult
	body := map[string]string{}
	if phone != "" {
		body["phone"] = phone
	}
	if err := c.do(ctx, http.MethodPost,
		"/api/v1/instances/"+instanceID+"/link", body, nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

type SendResult struct {
	MessageID  string `json:"message_id"`
	InstanceID string `json:"instance_id"`
	Status     string `json:"status"`
}

// SendText POST /api/v1/instances/{id}/messages/text -> 202
// {message_id, instance_id, status:"queued"}.
// Idempotency-Key se dohra bhejna wahi message_id lautata hai.
func (c *Client) SendText(ctx context.Context, instanceID, to, text, idempotencyKey string) (*SendResult, error) {
	var res SendResult
	headers := map[string]string{}
	if idempotencyKey != "" {
		headers["Idempotency-Key"] = idempotencyKey
	}
	if err := c.do(ctx, http.MethodPost,
		"/api/v1/instances/"+instanceID+"/messages/text",
		map[string]string{"to": to, "text": text}, headers, &res); err != nil {
		return nil, err
	}
	if res.MessageID == "" {
		return nil, errors.New("wapix: message_id khali aaya")
	}
	return &res, nil
}

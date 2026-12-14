package store

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"
)

// WebhookEvent WapiX se aayi khabar hai (dastakhat jaanch API parat me).
type WebhookEvent struct {
	Event      string          `json:"event"`
	EventID    string          `json:"event_id"`
	InstanceID string          `json:"instance_id"`
	Data       json.RawMessage `json:"data"`
}

type webhookData struct {
	InstanceID  string `json:"instance_id"`
	MessageID   string `json:"message_id"`
	WAMessageID string `json:"wa_message_id"`
	Phone       string `json:"phone"`
	State       string `json:"state"`
	Detail      string `json:"detail"`
	Reason      string `json:"reason"`
	To          string `json:"to"`
	Kind        string `json:"kind"`
}

// ProcessWebhook ek transaction me: event_id darj (dohra = chhod do),
// phir event ke hisaab se number/claim/wallet badlo.
// message.sent par task poora + wallet entry usi transaction me.
func (d *DB) ProcessWebhook(ctx context.Context, ev WebhookEvent, rawBody []byte) (duplicate bool, err error) {
	var data webhookData
	if len(ev.Data) > 0 {
		_ = json.Unmarshal(ev.Data, &data)
	}
	instanceID := ev.InstanceID
	if instanceID == "" {
		instanceID = data.InstanceID
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		INSERT INTO webhook_events (event_id, event, instance_id, payload)
		VALUES ($1, $2, $3, $4::jsonb)
		ON CONFLICT (event_id) DO NOTHING`,
		ev.EventID, ev.Event, instanceID, string(rawBody))
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		// Dohra event: pehle wala transaction hi kaafi tha.
		return true, tx.Commit(ctx)
	}

	switch ev.Event {
	case "message.sent":
		err = completeClaim(ctx, tx, data)
	case "message.failed":
		err = failClaim(ctx, tx, data)
	case "instance.pair_success":
		err = pairSuccess(ctx, tx, instanceID, data)
	case "instance.connected":
		err = setNumberState(ctx, tx, instanceID, NumberConnected, data, true)
	case "instance.disconnected", "instance.stream_replaced":
		err = setNumberState(ctx, tx, instanceID, NumberDisconnected, data, false)
	case "instance.restricted":
		err = setNumberState(ctx, tx, instanceID, NumberRestricted, data, false)
		if err == nil {
			err = releaseOpenClaims(ctx, tx, instanceID)
		}
	case "instance.logged_out":
		err = setNumberState(ctx, tx, instanceID, NumberLoggedOut, data, false)
		if err == nil {
			err = releaseOpenClaims(ctx, tx, instanceID)
		}
	case "instance.link_failed":
		err = setNumberState(ctx, tx, instanceID, NumberLinkFailed, data, false)
	default:
		// Anjaan event darj karke chhod do — WapiX aage badh sakta hai.
		log.Printf("webhook: anjaan event %q darj karke chhoda", ev.Event)
	}
	if err != nil {
		return false, err
	}
	return false, tx.Commit(ctx)
}

// completeClaim message.sent ka saboot hai: claim poora, wallet entry.
// Claim na mile ya pehle poora ho to kuch nahi (dohra paisa kabhi nahi).
func completeClaim(ctx context.Context, tx pgx.Tx, data webhookData) error {
	if data.MessageID == "" {
		return nil
	}
	var claimID, userID, status string
	var reward int64
	var currency string
	err := tx.QueryRow(ctx, `
		SELECT c.id::text, c.user_id::text, c.status, t.reward_minor, t.currency
		FROM claims c JOIN tasks t ON t.id = c.task_id
		WHERE c.wapix_message_id = $1 FOR UPDATE OF c`, data.MessageID).
		Scan(&claimID, &userID, &status, &reward, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("webhook: message.sent ka claim nahi mila (message %s)", data.MessageID)
		return nil
	}
	if err != nil {
		return err
	}
	if status == "completed" {
		return nil
	}
	if status == "failed" {
		// Fail ke baad sent ka saboot ajeeb hai; paisa nahi, sirf log.
		log.Printf("webhook: fail claim %s par message.sent aaya, chhoda", claimID)
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE claims SET status = 'completed', completed_at = now(),
			wa_message_id = CASE WHEN $2 <> '' THEN $2 ELSE wa_message_id END
		WHERE id = $1::uuid`, claimID, data.WAMessageID); err != nil {
		if isUniqueViolation(err) {
			// User ne beech me dobara claim karke poora kar liya tha;
			// ek task ka paisa ek hi baar.
			log.Printf("webhook: claim %s poora karna dohra hota, chhoda", claimID)
			return nil
		}
		return err
	}
	if reward > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO wallet_entries (user_id, kind, amount_minor, currency, ref_type, ref_id)
			VALUES ($1::uuid, 'task_reward', $2, $3, 'claim', $4)
			ON CONFLICT (kind, ref_id) WHERE ref_id <> '' DO NOTHING`,
			userID, reward, currency, claimID); err != nil {
			return err
		}
	}
	return nil
}

// failClaim message.failed par claim band karta hai taaki task
// (sthan khali hokar) dobara uplabdh ho jaye.
func failClaim(ctx context.Context, tx pgx.Tx, data webhookData) error {
	if data.MessageID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE claims SET status = 'failed', fail_reason = $2
		WHERE wapix_message_id = $1 AND status IN ('claimed','sent_pending','expired')`,
		data.MessageID, data.Reason)
	return err
}

// pairSuccess number bandhta hai. Phone kisi aur khate ka nikle to
// number 'duplicate' sthiti me rukega — task nahi milega.
func pairSuccess(ctx context.Context, tx pgx.Tx, instanceID string, data webhookData) error {
	if instanceID == "" {
		return nil
	}
	if data.Phone != "" {
		var other string
		err := tx.QueryRow(ctx, `
			SELECT user_id::text FROM numbers
			WHERE phone = $1 AND wapix_instance_id <> $2`,
			data.Phone, instanceID).Scan(&other)
		if err == nil {
			_, err = tx.Exec(ctx, `
				UPDATE numbers SET state = 'duplicate',
					detail = 'ye number dusre khate se juda hai', updated_at = now()
				WHERE wapix_instance_id = $1`, instanceID)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	state := NumberDisconnected // connect ka intezaar; connected event aayega
	if data.State == NumberConnected {
		state = NumberConnected
	}
	_, err := tx.Exec(ctx, `
		UPDATE numbers SET state = $2,
			phone = CASE WHEN $3 <> '' THEN $3 ELSE phone END,
			detail = $4, linked_at = COALESCE(linked_at, now()), updated_at = now()
		WHERE wapix_instance_id = $1`, instanceID, state, data.Phone, data.Detail)
	if isUniqueViolation(err) {
		_, err = tx.Exec(ctx, `
			UPDATE numbers SET state = 'duplicate',
				detail = 'ye number dusre khate se juda hai', updated_at = now()
			WHERE wapix_instance_id = $1`, instanceID)
	}
	return err
}

func setNumberState(ctx context.Context, tx pgx.Tx, instanceID, state string, data webhookData, markLinked bool) error {
	if instanceID == "" {
		return nil
	}
	// duplicate band number connected khabar se nahi khulega.
	_, err := tx.Exec(ctx, `
		UPDATE numbers SET state = $2, detail = $3,
			phone = CASE WHEN $4 <> '' AND (phone IS NULL OR phone = '') THEN $4 ELSE phone END,
			linked_at = CASE WHEN $5 THEN COALESCE(linked_at, now()) ELSE linked_at END,
			updated_at = now()
		WHERE wapix_instance_id = $1 AND state <> 'duplicate'`,
		instanceID, state, data.Detail, data.Phone, markLinked)
	if isUniqueViolation(err) {
		// Phone dusre khate ka hai — duplicate rok lagao.
		_, err = tx.Exec(ctx, `
			UPDATE numbers SET state = 'duplicate',
				detail = 'ye number dusre khate se juda hai', updated_at = now()
			WHERE wapix_instance_id = $1`, instanceID)
	}
	return err
}

// releaseOpenClaims restricted/logout par bina-bheje claim khol deta
// hai taaki task dusron ko mil sake.
func releaseOpenClaims(ctx context.Context, tx pgx.Tx, instanceID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE claims SET status = 'expired'
		WHERE status = 'claimed' AND user_id IN
			(SELECT user_id FROM numbers WHERE wapix_instance_id = $1)`,
		instanceID)
	return err
}

# Task Platform

WhatsApp task platform ka backend + admin panel. Platform WapiX
gateway ka ek aam customer hai: number link, message bhejna aur
pushti — sab WapiX API + webhook se. Gateway ka code yahan nahi hai.

- Backend: Go (`cmd/server`, `internal/`), PostgreSQL (pgx v5).
  Migrations boot par apne aap lagti hain.
- Admin panel: `web/` (React + Ant Design), build hokar `web/dist`,
  backend use sirf gupt raaste ke neeche serve karta hai.
- Ek hi Docker image; `PORT` env ka samman hota hai.

## Chalana

Docker se (server par):

```sh
# .env me neeche wale mulya bharein, phir:
docker compose up -d --build
```

Bina Docker (development):

```sh
cd web && npm ci && npm run build && cd ..
DATABASE_URL='postgres://…' ADMIN_PATH='<gupt-raasta>' \
ADMIN_EMAIL='<admin-email>' ADMIN_PASSWORD='<admin-password>' \
WAPIX_BASE_URL='https://…' WAPIX_API_KEY='<api-key>' \
WAPIX_WEBHOOK_SECRET='<webhook-secret>' \
go run ./cmd/server
```

## Env

| Env | Kaam |
|---|---|
| `PORT` | Sunne ka port (default 8080) |
| `DATABASE_URL` | PostgreSQL connection |
| `ADMIN_PATH` | Admin panel ka gupt raasta, ek hissa (jaise `/<gupt>`). Set na ho to admin poori tarah band (404) |
| `ADMIN_EMAIL` | Admin login email |
| `ADMIN_PASSWORD_HASH` | Admin password ka bcrypt hash (pasandeeda) |
| `ADMIN_PASSWORD` | Ya seedha password — boot par hash karke sirf yaad me rehta hai |
| `WAPIX_BASE_URL` | WapiX gateway ka pata |
| `WAPIX_API_KEY` | WapiX API key (Bearer) |
| `WAPIX_WEBHOOK_SECRET` | Webhook HMAC jaanch ka secret. Set ho to dastakhat anivarya |
| `WEB_DIR` | Panel dist ka raasta (default `web/dist`) |

Gupt raasta aur secret kabhi code, chat ya report me asli mulya ke
roop me nahi likhe jaate — sirf env me rehte hain.

## API

Bhasha: `X-Platform-Language: en|hi|zh` ya `Accept-Language`.
Error jawab `{error, code}` teen bhasha me. Session: `Authorization:
Bearer <token>` ya HttpOnly cookie. Paisa minor unit (paise) integer
me; dar/seema ke ank admin settings me tay hote hain, code me nahi.

User:

- `POST /api/auth/signup` `{name,email,password,country}` ·
  `POST /api/auth/login` · `POST /api/auth/logout` · `GET /api/auth/me`
- `POST /api/number/link` `{phone}` (khali phone = QR, bhara = pairing
  code) → `{qr,pairing_code,state}` · `GET /api/number`
- `GET /api/tasks/available` · `POST /api/tasks/{id}/claim` ·
  `POST /api/tasks/{id}/send` · `GET /api/tasks/mine`
- `GET /api/wallet` · `POST /api/withdrawals`
  `{amount_minor,currency?,method,details}` · `GET /api/withdrawals`
- `GET /api/announcement`

Admin (sirf gupt raaste ke neeche; panel `GET /<ADMIN_PATH>`, API
`/api/<ADMIN_PATH>/…`; galat raasta = 404, public par koi nishan nahi):

- `POST …/auth/login` · `POST …/auth/logout` · `GET …/auth/me`
- `GET …/overview` — kul user, jude/restricted number, aaj ke task
  (poore/fail/chal rahe), kul wallet denaari, lambit nikaasi
- `GET/POST …/tasks` · `PATCH …/tasks/{id}` (band/chalu sahit)
- `GET …/users?q=&status=` · `GET …/users/{id}` ·
  `PATCH …/users/{id}` (band/chalu, wallet rok)
- `GET …/withdrawals?status=` ·
  `POST …/withdrawals/{id}/approve|reject` `{note}`
- `GET/PUT …/announcement` · `GET/PUT …/settings`
  (`daily_task_limit`, `hourly_task_limit`, `min_withdrawal_minor`,
  `claim_ttl_minutes`, `signup_enabled`, `maintenance` — ank khali
  matlab abhi tay nahi)

Webhook: `POST /webhooks/wapix` — WapiX ki khabar yahan aati hai.
Dastakhat (`X-WapiX-Signature`, body ka HMAC-SHA256 hex) jaancha
jaata hai, `event_id` se dohra event rukta hai, `message.sent` par
task poora + wallet entry ek hi transaction me banti hai,
`message.failed` par claim wapas khulta hai, restricted/logged-out
par number ko task milna band ho jaata hai.

## Niyam

- Ek number ek khata; ek user ek task ek baar; claim ki samay-seema
  beetne par task wapas khulta hai.
- Gati seema (ghanta/din) settings se; restricted/logout/band khate
  ko task nahi milta.
- Wallet sirf ledger entry se banta hai. Nikaasi par rakam roki
  (hold) jaati hai, manzoori par katauti pakki, mana par wapas.
- Password bcrypt, session token ka hash DB me, login/signup par
  rate-limit.

## Test

```sh
go build ./... && go vet ./...
go test ./...   # unit test
# Asal PostgreSQL ke saath poora pravah (nakli WapiX server sahit):
TEST_DATABASE_URL='postgres://…' go test ./... -count=1
```

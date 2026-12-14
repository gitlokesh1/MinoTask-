# Task Platform — Backend/Admin Contract (14 Dec 2026)

Charan 1: backend + admin panel pehle. User-facing page baad me; user API abhi backend me rahegi.
Naam abhi tatasth "Task Platform" (Lokesh naam tay karega). Pehchan: **deep indigo (#3730A3 / primary #4F46E5) + coral accent (#F97316)** — WapiX ke teal+amber se alag. Koi emoji sajawat nahi, koi prachar shabd nahi, dar/keemat ke ank kahin hardcode nahi (admin setting me khali).

## Dhancha
- Go backend (module `taskplatform`), PostgreSQL (pgx v5), React+Ant Design admin panel `web/` me, ek hi Docker image, `PORT` env honor.
- Go toolchain: `~/workspace/.tools/go1.27.5/bin/go`. Module cache offline hai — `GOPROXY=off GOFLAGS=-mod=mod` se sirf cache wale version (pgx v5.13.0, x/crypto v0.59.0 uplabdh).
- Panel build hokar `web/dist`, backend use serve karega (`WEB_DIR` env, default `web/dist`). SPA fallback.

## Env
| Env | Kaam |
|---|---|
| `PORT` | sunne ka port (default 8080) |
| `DATABASE_URL` | PostgreSQL |
| `ADMIN_PATH` | admin panel ka gupt raasta (jaise `/<gupt>`); set na ho to admin band (404) |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD_HASH` (bcrypt) ya `ADMIN_PASSWORD` (pehle boot par hash karke) | admin login |
| `WAPIX_BASE_URL`, `WAPIX_API_KEY` | WapiX gateway |
| `WAPIX_WEBHOOK_SECRET` | webhook HMAC jaanch |
| `WEB_DIR` | panel dist |

🔴 Gupt raasta/secret kabhi report, chat, README ke udaharan ya code me asli value ke roop me nahi. Test me nakli value chalegi par report me mat likho.

## WapiX judav (asal contract, wapix code se jaancha)
- Auth: `Authorization: Bearer <WAPIX_API_KEY>`
- `POST /api/v1/instances {name}` → 201 `{id,name,phone,state,...}`
- `POST /api/v1/instances/{id}/link {phone}` (phone khali = QR) → 200 `{qr, pairing_code, ...}`; pehle se link ho to 409
- `POST /api/v1/instances/{id}/messages/text {to, text}` + `Idempotency-Key` header → 202 `{message_id,...}` (field naam wapix code se pakka karke istemal karo)
- Webhook: POST body `{event, event_id, instance_id, time, data}`, header `X-WapiX-Event`, `X-WapiX-Event-ID`, `X-WapiX-Signature` = body ka HMAC-SHA256 hex (secret se). Event: `instance.pair_success` (data: instance_id,state,phone,ad_jid,detail), `instance.connected`, `instance.disconnected`, `instance.restricted`, `instance.logged_out`, `instance.link_failed`, `message.sent` (data: message_id,instance_id,to,kind,wa_message_id), `message.failed`.

## Backend API (platform ki apni)
Bhasha: `Accept-Language: en|hi|zh` ya `X-Platform-Language`; error `{error, code}` teen bhasha me. Session: Bearer token (hash DB me) ya HttpOnly cookie.

User (abhi API roop me; page baad me):
- `POST /api/auth/signup {name,email,password,country}` / `POST /api/auth/login` / `POST /api/auth/logout` / `GET /api/auth/me`
- `POST /api/number/link {phone}` → WapiX instance+link, `{qr,pairing_code,state}`; `GET /api/number` → apna number sthiti
- `GET /api/tasks/available` ; `POST /api/tasks/{id}/claim` ; `POST /api/tasks/{id}/send` (tay message WapiX se) ; `GET /api/tasks/mine`
- `GET /api/wallet` (shesh + entry suchi) ; `POST /api/withdrawals {amount,method,details}` ; `GET /api/withdrawals`
- `GET /api/announcement` (sakriya ghoshna)

Admin (sirf gupt raaste ke neeche: panel `GET /<ADMIN_PATH>` par, API `/api/<ADMIN_PATH>/...`; bina sahi raaste ke sab 404; public login/page par admin ka koi nishan nahi):
- `POST /api/<ADMIN_PATH>/auth/login {email,password}` / logout / me
- `GET .../overview` — ankde: kul user, jude number, restricted, aaj ke task (poore/fail/chal rahe), kul wallet denaari, lambit nikaasi
- `GET/POST .../tasks`, `PATCH .../tasks/{id}` (band/chalu), task: `{title,to_phone,message,country,reward_minor,currency,max_claims,expires_at}`
- `GET .../users?q=&status=` khoj+suchi; `GET .../users/{id}` vivaran (number sthiti, task itihaas, wallet); `PATCH .../users/{id}` (band/chalu, wallet rok)
- `GET .../withdrawals?status=` ; `POST .../withdrawals/{id}/approve|reject {note}`
- `GET/PUT .../announcement` ; `GET/PUT .../settings` (dar/seema: `daily_task_limit`, `hourly_task_limit`, `min_withdrawal_minor`, `claim_ttl_minutes`, signup chalu/band, maintenance) — ank khali/default surakshit, Lokesh bharega

Webhook grahan: `POST /webhooks/wapix` — dastakhat jaanch (secret set ho to anivarya), `event_id` se dohra event roko, `message.sent` par task poora + wallet entry (ek hi transaction), `message.failed` par claim wapas kholo, restricted/logged_out par number roko.

## Niyam (backend me pakke)
- Ek number ek khata (phone unique); dohra task nahi (ek task ek user; ek user ek task ek baar); claim ki samay-seema, beetne par wapas khule.
- Gati seema setting se (ghanta/din); restricted/logout/band khate ko task nahi.
- Wallet sirf entry se bane (ledger), haath se shesh nahi badlega; nikaasi par rakam roki (hold) jaye, manzoori par katauti entry, mana par wapas.
- Password bcrypt; session token hash; rate-limit login/signup par.
- Paisa minor unit (paise) integer me; currency task/setting se.

## Panel (web/)
- Sirf admin panel; gupt raaste par khule (backend wahi serve kare), login page usi raaste ke neeche. Public `/` par sirf saada "service chal rahi hai" page, admin ka nishan nahi.
- ⋮ dropdown nav icon ke saath: Overview, Tasks, Users, Withdrawals, Announcement, Settings, phir Account samooh (Logout). Phone pehle, desktop sidebar.
- Teen bhasha English/हिन्दी/中文, language dropdown (globe icon), pasand localStorage me; API ko language header.
- Indigo+coral pehchan, saaf professional roop, AI-coded jaisa nahi. Dar ke ank pehle se bhare nahi.

# Admin panel — API apeksha (coordinator ke liye)

Panel apna gupt raasta URL ke pehle hisse se leta hai; API base
`/api/<wahi-raasta>` banta hai. Koi gupt shabd code me nahi hai.
Har request me `X-Platform-Language: en|hi|zh` (aur `Accept-Language`)
jaata hai. Session token login jawab ke `token` field se
`localStorage` me rehta hai aur `Authorization: Bearer …` me jaata
hai; cookie session bhi chalega (panel pehle `GET auth/me` jaanchta
hai). 401 aane par panel login page par laut jaata hai.

## Panel jo bhejta hai (canonical roop)

- `POST auth/login` `{email, password}` → jawab me `token` (ya
  `session_token`) aur chaaho to `{email}` / `{admin:{email}}`.
- `POST auth/logout` `{}` · `GET auth/me` → `{email}` ya `{admin:{email}}`.
- `GET overview` → ankde; panel ye naam padhta hai (koi ek chalega):
  `total_users`, `linked_numbers`, `restricted_numbers`,
  `tasks_completed_today`, `tasks_failed_today`, `tasks_in_progress`
  (ya `tasks_today:{completed,failed,in_progress}`),
  `wallet_liability_minor` + `currency`,
  `pending_withdrawals` (ank) ya `pending_withdrawals_count`,
  chaaho to `pending_withdrawals_minor`.
- `GET tasks` → array ya `{tasks:[…]}`; har task:
  `{id,title,to_phone,message,country,reward_minor,currency,
  max_claims,claims_count,active,expires_at,created_at}`
  (`status:"active"|"disabled"` bhi chalega).
- `POST tasks` upar wala roop (`expires_at` ISO ya `null`).
- `PATCH tasks/{id}` `{active: boolean}`.
- `GET users?q=&status=` (`status` = `active`|`suspended`) → array ya
  `{users:[…]}`; har user: `{id,name,email,country,phone,
  number_state,suspended,wallet_frozen,wallet_balance_minor,
  currency,created_at}`.
- `GET users/{id}` → `{user:{…}, number:{phone,state,detail},
  tasks:[{id,title,status,reward_minor,currency,completed_at}],
  wallet:{balance_minor,currency,entries:[{id,kind,amount_minor,
  currency,note,created_at}]}}`.
- `PATCH users/{id}` `{suspended: boolean}` ya `{wallet_frozen: boolean}`.
- `GET withdrawals?status=` (`pending`|`approved`|`rejected`, khali =
  sab) → array ya `{withdrawals:[…]}`; har row: `{id,user_name,
  user_email,amount_minor,currency,method,details,status,note,
  created_at}` (`details` string ya object, dono chalenge).
- `POST withdrawals/{id}/approve|reject` `{note}`.
- `GET announcement` → `{text, active}` · `PUT announcement`
  `{text, active}`.
- `GET settings` → `{daily_task_limit, hourly_task_limit,
  min_withdrawal_minor, claim_ttl_minutes, signup_enabled,
  maintenance_mode}`; ank `null` = tay nahi.
  `PUT settings` wahi roop; khali chhoda ank `null` jaata hai.

## Maanyataein (sandeh)

1. Paisa: 100 minor = 1 major har currency me; form me reward /
   min-withdrawal major unit me liya jaata hai, `*_minor` bhejta hai.
2. Task band/chalu ka field `active`, user band ka `suspended`,
   wallet rok ka `wallet_frozen`, settings switch
   `signup_enabled` / `maintenance_mode` — contract me naam tay
   nahi the, ye chune gaye hain.
3. Error jawab `{error, code}`; `error` seedha dikhaya jaata hai
   (backend teen bhasha me dega).

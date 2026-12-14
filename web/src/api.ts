// Admin API client.
//
// Panel gupt raaste ke neeche serve hota hai (/<ADMIN_PATH>) aur API
// /api/<ADMIN_PATH>/... par hai. Raasta URL ke pehle hisse se liya
// jaata hai — koi gupt shabd code me hardcode nahi hai.
//
// Backend saath-saath ban raha hai, isliye jawab padhte samay kai
// sambhav field-naam sweekar kiye jaate hain; bhejte samay ek saaf
// canonical roop jaata hai (API_NOTES.md me darj).

import { currentLang } from './i18n';

const TOKEN_KEY = 'task_platform_admin_token';

export function adminSegment(): string {
  const parts = window.location.pathname.split('/').filter(Boolean);
  return parts[0] ?? '';
}

function apiBase(): string {
  const seg = adminSegment();
  return seg ? `/api/${seg}` : '/api';
}

export function loadToken(): string {
  try {
    return localStorage.getItem(TOKEN_KEY) ?? '';
  } catch {
    return '';
  }
}

export function saveToken(token: string): void {
  try {
    if (token) localStorage.setItem(TOKEN_KEY, token);
    else localStorage.removeItem(TOKEN_KEY);
  } catch {
    /* ignore */
  }
}

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, message: string, code = '') {
    super(message);
    this.status = status;
    this.code = code;
  }
}

let onUnauthorized: (() => void) | null = null;
export function setUnauthorizedHandler(fn: (() => void) | null): void {
  onUnauthorized = fn;
}

type Json = Record<string, unknown>;

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {
    'X-Platform-Language': currentLang(),
    'Accept-Language': currentLang(),
  };
  const token = loadToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  let payload: string | undefined;
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    payload = JSON.stringify(body);
  }
  const res = await fetch(`${apiBase()}${path}`, {
    method,
    headers,
    body: payload,
    credentials: 'same-origin',
  });
  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }
  if (!res.ok) {
    const obj = (data ?? {}) as Json;
    const message =
      (typeof obj.error === 'string' && obj.error) ||
      (typeof obj.message === 'string' && obj.message) ||
      `HTTP ${res.status}`;
    const code = typeof obj.code === 'string' ? obj.code : '';
    if (res.status === 401 && onUnauthorized) onUnauthorized();
    throw new ApiError(res.status, message, code);
  }
  return data as T;
}

// ---- chhote sahayak: lachila field padhna ----

function asObj(v: unknown): Json {
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Json) : {};
}

function pick(obj: Json, keys: string[]): unknown {
  for (const k of keys) {
    if (obj[k] !== undefined && obj[k] !== null) return obj[k];
  }
  return undefined;
}

function pickNum(obj: Json, keys: string[]): number | null {
  const v = pick(obj, keys);
  if (typeof v === 'number' && Number.isFinite(v)) return v;
  if (typeof v === 'string' && v.trim() !== '' && Number.isFinite(Number(v))) return Number(v);
  return null;
}

function pickStr(obj: Json, keys: string[]): string {
  const v = pick(obj, keys);
  return typeof v === 'string' ? v : v === undefined ? '' : String(v);
}

function pickBool(obj: Json, keys: string[]): boolean | null {
  const v = pick(obj, keys);
  if (typeof v === 'boolean') return v;
  if (typeof v === 'string') {
    if (['true', 'active', 'enabled', 'on', 'yes'].includes(v.toLowerCase())) return true;
    if (['false', 'disabled', 'suspended', 'off', 'no'].includes(v.toLowerCase())) return false;
  }
  return null;
}

function pickList(data: unknown, keys: string[]): Json[] {
  if (Array.isArray(data)) return data.map(asObj);
  const obj = asObj(data);
  for (const k of keys) {
    if (Array.isArray(obj[k])) return (obj[k] as unknown[]).map(asObj);
  }
  return [];
}

// ---- prakar ----

export interface AdminMe {
  email: string;
  name: string;
}

export interface Overview {
  totalUsers: number | null;
  linkedNumbers: number | null;
  restrictedNumbers: number | null;
  tasksCompletedToday: number | null;
  tasksFailedToday: number | null;
  tasksInProgress: number | null;
  walletLiabilityMinor: number | null;
  walletCurrency: string;
  pendingWithdrawals: number | null;
  pendingWithdrawalsMinor: number | null;
}

export interface TaskItem {
  id: string;
  title: string;
  toPhone: string;
  message: string;
  country: string;
  rewardMinor: number | null;
  currency: string;
  maxClaims: number | null;
  claimsCount: number | null;
  active: boolean;
  expiresAt: string;
  createdAt: string;
}

export interface NewTask {
  title: string;
  to_phone: string;
  message: string;
  country: string;
  reward_minor: number;
  currency: string;
  max_claims: number;
  expires_at: string | null;
}

export interface UserItem {
  id: string;
  name: string;
  email: string;
  country: string;
  phone: string;
  numberState: string;
  suspended: boolean;
  walletFrozen: boolean;
  walletBalanceMinor: number | null;
  currency: string;
  createdAt: string;
}

export interface UserTaskEntry {
  id: string;
  title: string;
  status: string;
  rewardMinor: number | null;
  currency: string;
  at: string;
}

export interface WalletEntry {
  id: string;
  kind: string;
  amountMinor: number | null;
  currency: string;
  note: string;
  at: string;
}

export interface UserDetail {
  user: UserItem;
  number: { phone: string; state: string; detail: string } | null;
  tasks: UserTaskEntry[];
  walletBalanceMinor: number | null;
  currency: string;
  entries: WalletEntry[];
}

export interface Withdrawal {
  id: string;
  userName: string;
  userEmail: string;
  amountMinor: number | null;
  currency: string;
  method: string;
  details: string;
  status: string;
  note: string;
  createdAt: string;
}

export interface Announcement {
  text: string;
  active: boolean;
}

export interface Settings {
  dailyTaskLimit: number | null;
  hourlyTaskLimit: number | null;
  minWithdrawalMinor: number | null;
  claimTtlMinutes: number | null;
  signupEnabled: boolean;
  maintenanceMode: boolean;
}

// ---- auth ----

export async function login(email: string, password: string): Promise<AdminMe> {
  const data = await request<unknown>('POST', '/auth/login', { email, password });
  const obj = asObj(data);
  const token = pickStr(obj, ['token', 'session_token', 'access_token']);
  if (token) saveToken(token);
  const meObj = asObj(pick(obj, ['admin', 'user', 'me']) ?? obj);
  return { email: pickStr(meObj, ['email']) || email, name: pickStr(meObj, ['name']) };
}

export async function fetchMe(): Promise<AdminMe> {
  const data = await request<unknown>('GET', '/auth/me');
  const obj = asObj(data);
  const meObj = asObj(pick(obj, ['admin', 'user', 'me']) ?? obj);
  return { email: pickStr(meObj, ['email']), name: pickStr(meObj, ['name']) };
}

export async function logout(): Promise<void> {
  try {
    await request('POST', '/auth/logout', {});
  } catch {
    /* token phir bhi saaf hoga */
  }
  saveToken('');
}

// ---- overview ----

export async function fetchOverview(): Promise<Overview> {
  const data = await request<unknown>('GET', '/overview');
  const o = asObj(data);
  const today = asObj(pick(o, ['tasks_today', 'today', 'tasks']) ?? {});
  const pending = pick(o, ['pending_withdrawals']);
  const pendingObj = asObj(pending ?? {});
  return {
    totalUsers: pickNum(o, ['total_users', 'users', 'user_count', 'users_total']),
    linkedNumbers: pickNum(o, [
      'linked_numbers',
      'connected_numbers',
      'numbers_linked',
      'linked',
      'numbers_connected',
    ]),
    restrictedNumbers: pickNum(o, ['restricted_numbers', 'restricted', 'numbers_restricted']),
    tasksCompletedToday:
      pickNum(o, ['tasks_completed_today', 'completed_today']) ??
      pickNum(today, ['completed', 'complete', 'done', 'success']),
    tasksFailedToday:
      pickNum(o, ['tasks_failed_today', 'failed_today']) ?? pickNum(today, ['failed', 'failure']),
    tasksInProgress:
      pickNum(o, ['tasks_in_progress', 'in_progress', 'tasks_running', 'running']) ??
      pickNum(today, ['in_progress', 'running', 'claimed', 'active']),
    walletLiabilityMinor: pickNum(o, [
      'wallet_liability_minor',
      'total_wallet_minor',
      'wallet_total_minor',
      'wallet_liability',
      'total_wallet_balance_minor',
    ]),
    walletCurrency: pickStr(o, ['wallet_currency', 'currency']),
    pendingWithdrawals:
      (typeof pending === 'number' ? pending : null) ??
      pickNum(o, ['pending_withdrawals_count', 'withdrawals_pending']) ??
      pickNum(pendingObj, ['count', 'total']),
    pendingWithdrawalsMinor:
      pickNum(o, ['pending_withdrawals_minor', 'pending_withdrawal_amount_minor']) ??
      pickNum(pendingObj, ['amount_minor', 'total_minor']),
  };
}

// ---- tasks ----

function mapTask(o: Json): TaskItem {
  const status = pickStr(o, ['status', 'state']).toLowerCase();
  const activeFlag = pickBool(o, ['active', 'enabled', 'is_active']);
  return {
    id: pickStr(o, ['id', 'task_id']),
    title: pickStr(o, ['title', 'name']),
    toPhone: pickStr(o, ['to_phone', 'to', 'phone', 'recipient_phone']),
    message: pickStr(o, ['message', 'text', 'body']),
    country: pickStr(o, ['country', 'country_code']),
    rewardMinor: pickNum(o, ['reward_minor', 'reward']),
    currency: pickStr(o, ['currency']),
    maxClaims: pickNum(o, ['max_claims', 'max_claim']),
    claimsCount: pickNum(o, ['claims_count', 'claimed_count', 'claims', 'claim_count']),
    active: activeFlag ?? (status ? !['disabled', 'inactive', 'closed', 'expired'].includes(status) : true),
    expiresAt: pickStr(o, ['expires_at', 'expiry', 'deadline']),
    createdAt: pickStr(o, ['created_at']),
  };
}

export async function fetchTasks(): Promise<TaskItem[]> {
  const data = await request<unknown>('GET', '/tasks');
  return pickList(data, ['tasks', 'items', 'data']).map(mapTask);
}

export async function createTask(task: NewTask): Promise<void> {
  await request('POST', '/tasks', task);
}

export async function setTaskActive(id: string, active: boolean): Promise<void> {
  await request('PATCH', `/tasks/${encodeURIComponent(id)}`, { active });
}

// ---- users ----

function mapUser(o: Json): UserItem {
  const number = asObj(pick(o, ['number', 'linked_number']) ?? {});
  const wallet = asObj(pick(o, ['wallet']) ?? {});
  const status = pickStr(o, ['status', 'state']).toLowerCase();
  const suspendedFlag = pickBool(o, ['suspended', 'is_suspended', 'disabled', 'blocked']);
  return {
    id: pickStr(o, ['id', 'user_id']),
    name: pickStr(o, ['name', 'full_name']),
    email: pickStr(o, ['email']),
    country: pickStr(o, ['country', 'country_code']),
    phone: pickStr(o, ['phone', 'number_phone']) || pickStr(number, ['phone', 'number']),
    numberState:
      pickStr(o, ['number_state', 'instance_state']) || pickStr(number, ['state', 'status']),
    suspended: suspendedFlag ?? (status === 'suspended' || status === 'disabled' || status === 'blocked'),
    walletFrozen: pickBool(o, ['wallet_frozen', 'wallet_locked']) ?? pickBool(wallet, ['frozen', 'locked']) ?? false,
    walletBalanceMinor:
      pickNum(o, ['wallet_balance_minor', 'balance_minor', 'wallet_minor']) ??
      pickNum(wallet, ['balance_minor', 'balance']),
    currency: pickStr(o, ['currency']) || pickStr(wallet, ['currency']),
    createdAt: pickStr(o, ['created_at', 'joined_at']),
  };
}

export async function fetchUsers(q: string, status: string): Promise<UserItem[]> {
  const params = new URLSearchParams();
  if (q.trim()) params.set('q', q.trim());
  if (status) params.set('status', status);
  const qs = params.toString();
  const data = await request<unknown>('GET', `/users${qs ? `?${qs}` : ''}`);
  return pickList(data, ['users', 'items', 'data']).map(mapUser);
}

export async function fetchUserDetail(id: string): Promise<UserDetail> {
  const data = await request<unknown>('GET', `/users/${encodeURIComponent(id)}`);
  const o = asObj(data);
  const userObj = asObj(pick(o, ['user', 'account']) ?? o);
  const user = mapUser({ ...o, ...userObj });
  const numberRaw = pick(o, ['number', 'linked_number', 'instance']) ?? pick(userObj, ['number']);
  const numberObj = asObj(numberRaw ?? {});
  const phone = pickStr(numberObj, ['phone', 'number']) || user.phone;
  const walletObj = asObj(pick(o, ['wallet']) ?? pick(userObj, ['wallet']) ?? {});
  const taskRows = pickList(
    pick(o, ['tasks', 'task_history', 'history']) ?? pick(userObj, ['tasks']) ?? [],
    ['tasks', 'items'],
  );
  const entryRows = pickList(
    pick(walletObj, ['entries', 'ledger', 'transactions']) ?? pick(o, ['wallet_entries']) ?? [],
    ['entries', 'items'],
  );
  return {
    user,
    number: phone
      ? {
          phone,
          state: pickStr(numberObj, ['state', 'status']) || user.numberState,
          detail: pickStr(numberObj, ['detail', 'reason']),
        }
      : null,
    tasks: taskRows.map((r) => {
      const taskObj = asObj(pick(r, ['task']) ?? {});
      return {
        id: pickStr(r, ['id', 'claim_id', 'task_id']),
        title: pickStr(r, ['title', 'task_title']) || pickStr(taskObj, ['title']),
        status: pickStr(r, ['status', 'state']),
        rewardMinor: pickNum(r, ['reward_minor', 'reward']) ?? pickNum(taskObj, ['reward_minor']),
        currency: pickStr(r, ['currency']) || pickStr(taskObj, ['currency']),
        at: pickStr(r, ['completed_at', 'claimed_at', 'created_at', 'updated_at']),
      };
    }),
    walletBalanceMinor:
      pickNum(walletObj, ['balance_minor', 'balance']) ?? user.walletBalanceMinor,
    currency: pickStr(walletObj, ['currency']) || user.currency,
    entries: entryRows.map((r) => ({
      id: pickStr(r, ['id']),
      kind: pickStr(r, ['kind', 'type', 'entry_type', 'reason']),
      amountMinor: pickNum(r, ['amount_minor', 'amount']),
      currency: pickStr(r, ['currency']),
      note: pickStr(r, ['note', 'description']),
      at: pickStr(r, ['created_at', 'at']),
    })),
  };
}

export async function setUserSuspended(id: string, suspended: boolean): Promise<void> {
  await request('PATCH', `/users/${encodeURIComponent(id)}`, { suspended });
}

export async function setUserWalletFrozen(id: string, walletFrozen: boolean): Promise<void> {
  await request('PATCH', `/users/${encodeURIComponent(id)}`, { wallet_frozen: walletFrozen });
}

// ---- withdrawals ----

function detailsText(v: unknown): string {
  if (typeof v === 'string') return v;
  if (v && typeof v === 'object') {
    return Object.entries(v as Json)
      .filter(([, val]) => val !== null && val !== undefined && val !== '')
      .map(([k, val]) => `${k}: ${String(val)}`)
      .join(' · ');
  }
  return '';
}

export async function fetchWithdrawals(status: string): Promise<Withdrawal[]> {
  const qs = status ? `?status=${encodeURIComponent(status)}` : '';
  const data = await request<unknown>('GET', `/withdrawals${qs}`);
  return pickList(data, ['withdrawals', 'items', 'data']).map((o) => {
    const user = asObj(pick(o, ['user']) ?? {});
    return {
      id: pickStr(o, ['id', 'withdrawal_id']),
      userName: pickStr(o, ['user_name', 'name']) || pickStr(user, ['name']),
      userEmail: pickStr(o, ['user_email', 'email']) || pickStr(user, ['email']),
      amountMinor: pickNum(o, ['amount_minor', 'amount']),
      currency: pickStr(o, ['currency']),
      method: pickStr(o, ['method', 'payout_method']),
      details: detailsText(pick(o, ['details', 'detail', 'destination'])),
      status: pickStr(o, ['status', 'state']).toLowerCase(),
      note: pickStr(o, ['note', 'admin_note', 'review_note']),
      createdAt: pickStr(o, ['created_at', 'requested_at']),
    };
  });
}

export async function decideWithdrawal(
  id: string,
  decision: 'approve' | 'reject',
  note: string,
): Promise<void> {
  await request('POST', `/withdrawals/${encodeURIComponent(id)}/${decision}`, { note });
}

// ---- announcement ----

export async function fetchAnnouncement(): Promise<Announcement> {
  const data = await request<unknown>('GET', '/announcement');
  const o = asObj(data);
  const inner = asObj(pick(o, ['announcement']) ?? o);
  return {
    text: pickStr(inner, ['text', 'message', 'body', 'content']),
    active: pickBool(inner, ['active', 'enabled', 'is_active', 'visible']) ?? false,
  };
}

export async function saveAnnouncement(a: Announcement): Promise<void> {
  await request('PUT', '/announcement', { text: a.text, active: a.active });
}

// ---- settings ----

export async function fetchSettings(): Promise<Settings> {
  const data = await request<unknown>('GET', '/settings');
  const o = asObj(data);
  const inner = asObj(pick(o, ['settings']) ?? o);
  return {
    dailyTaskLimit: pickNum(inner, ['daily_task_limit']),
    hourlyTaskLimit: pickNum(inner, ['hourly_task_limit']),
    minWithdrawalMinor: pickNum(inner, ['min_withdrawal_minor', 'minimum_withdrawal_minor']),
    claimTtlMinutes: pickNum(inner, ['claim_ttl_minutes', 'claim_ttl_min']),
    signupEnabled: pickBool(inner, ['signup_enabled', 'signup_open', 'signups_enabled']) ?? true,
    maintenanceMode: pickBool(inner, ['maintenance_mode', 'maintenance']) ?? false,
  };
}

export async function saveSettings(s: Settings): Promise<void> {
  await request('PUT', '/settings', {
    daily_task_limit: s.dailyTaskLimit,
    hourly_task_limit: s.hourlyTaskLimit,
    min_withdrawal_minor: s.minWithdrawalMinor,
    claim_ttl_minutes: s.claimTtlMinutes,
    signup_enabled: s.signupEnabled,
    maintenance_mode: s.maintenanceMode,
  });
}

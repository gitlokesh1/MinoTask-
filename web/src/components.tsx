import type { ReactNode } from 'react';
import { Alert, Button, Empty, Skeleton, Tag } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import { useI18n } from './i18n';

export function PageHeader({
  title,
  subtitle,
  actions,
}: {
  title: string;
  subtitle?: string;
  actions?: ReactNode;
}) {
  return (
    <div className="page-header">
      <div className="page-header-text">
        <h1>{title}</h1>
        {subtitle ? <p>{subtitle}</p> : null}
      </div>
      {actions ? <div className="page-header-actions">{actions}</div> : null}
    </div>
  );
}

export function LoadState({
  loading,
  error,
  onRetry,
  empty,
  children,
}: {
  loading: boolean;
  error: string;
  onRetry: () => void;
  empty?: boolean;
  children: ReactNode;
}) {
  const { t } = useI18n();
  if (loading) {
    return (
      <div className="panel-card">
        <Skeleton active paragraph={{ rows: 5 }} />
      </div>
    );
  }
  if (error) {
    return (
      <Alert
        type="error"
        showIcon
        message={t.loadFailed}
        description={error}
        action={
          <Button size="small" icon={<ReloadOutlined />} onClick={onRetry}>
            {t.retry}
          </Button>
        }
      />
    );
  }
  if (empty) {
    return (
      <div className="panel-card">
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t.noData} />
      </div>
    );
  }
  return <>{children}</>;
}

// Paisa minor unit (paise) me aata hai; 100 minor = 1 major.
export function formatMoney(minor: number | null, currency: string): string {
  if (minor === null || minor === undefined) return '—';
  const major = minor / 100;
  const text = major.toLocaleString(undefined, {
    minimumFractionDigits: Number.isInteger(major) ? 0 : 2,
    maximumFractionDigits: 2,
  });
  return currency ? `${text} ${currency}` : text;
}

export function formatDateTime(iso: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatDate(iso: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(undefined, { day: '2-digit', month: 'short', year: 'numeric' });
}

const NUMBER_STATE_COLORS: Record<string, string> = {
  connected: 'green',
  restricted: 'orange',
  disconnected: 'default',
  'logged-out': 'red',
  logged_out: 'red',
  'link-pending': 'blue',
  link_pending: 'blue',
  created: 'blue',
  closed: 'default',
};

export function NumberStateTag({ state }: { state: string }) {
  const { t } = useI18n();
  if (!state) return <span className="muted">—</span>;
  const key = state.toLowerCase();
  const labels: Record<string, string> = {
    connected: t.stateConnected,
    disconnected: t.stateDisconnected,
    restricted: t.stateRestricted,
    'logged-out': t.stateLoggedOut,
    logged_out: t.stateLoggedOut,
    'link-pending': t.stateLinkPending,
    link_pending: t.stateLinkPending,
    created: t.stateCreated,
    closed: t.stateClosed,
  };
  return <Tag color={NUMBER_STATE_COLORS[key] ?? 'default'}>{labels[key] ?? state}</Tag>;
}

const TASK_STATE_COLORS: Record<string, string> = {
  completed: 'green',
  complete: 'green',
  sent: 'green',
  failed: 'red',
  claimed: 'blue',
  sending: 'blue',
  in_progress: 'blue',
  expired: 'default',
  available: 'default',
  released: 'default',
};

export function TaskStateTag({ state }: { state: string }) {
  const { t } = useI18n();
  if (!state) return <span className="muted">—</span>;
  const key = state.toLowerCase();
  const labels: Record<string, string> = {
    completed: t.taskStateCompleted,
    complete: t.taskStateCompleted,
    sent: t.taskStateCompleted,
    failed: t.taskStateFailed,
    claimed: t.taskStateClaimed,
    sending: t.taskStateSending,
    in_progress: t.taskStateSending,
    expired: t.taskStateExpired,
    available: t.taskStateAvailable,
  };
  return <Tag color={TASK_STATE_COLORS[key] ?? 'default'}>{labels[key] ?? state}</Tag>;
}

export function BrandMark({ size = 34 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 40 40" aria-hidden="true" className="brand-mark">
      <rect x="1" y="1" width="38" height="38" rx="10" fill="#3730a3" />
      <path
        d="M11 20.5 L17.5 27 L29 13.5"
        fill="none"
        stroke="#ffffff"
        strokeWidth="3.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="31.5" cy="8.5" r="3" fill="#f97316" />
    </svg>
  );
}

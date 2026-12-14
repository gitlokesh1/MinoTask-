import { useCallback, useEffect, useState } from 'react';
import { Button } from 'antd';
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  CloseCircleOutlined,
  LinkOutlined,
  ReloadOutlined,
  StopOutlined,
  TeamOutlined,
  WalletOutlined,
  MoneyCollectOutlined,
} from '@ant-design/icons';
import type { ReactNode } from 'react';
import { fetchOverview } from '../api';
import type { Overview as OverviewData } from '../api';
import { LoadState, PageHeader, formatMoney } from '../components';
import { useI18n } from '../i18n';

function StatCard({
  icon,
  label,
  value,
  accent,
}: {
  icon: ReactNode;
  label: string;
  value: string;
  accent?: boolean;
}) {
  return (
    <div className={`stat-card${accent ? ' stat-card-accent' : ''}`}>
      <div className="stat-icon">{icon}</div>
      <div className="stat-value">{value}</div>
      <div className="stat-label">{label}</div>
    </div>
  );
}

function num(v: number | null): string {
  return v === null ? '—' : v.toLocaleString();
}

export default function Overview() {
  const { t } = useI18n();
  const [data, setData] = useState<OverviewData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setData(await fetchOverview());
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div>
      <PageHeader
        title={t.navOverview}
        subtitle={t.overviewSubtitle}
        actions={
          <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
            {t.refresh}
          </Button>
        }
      />
      <LoadState loading={loading && !data} error={data ? '' : error} onRetry={() => void load()}>
        {data ? (
          <div className="stat-grid">
            <StatCard icon={<TeamOutlined />} label={t.statTotalUsers} value={num(data.totalUsers)} />
            <StatCard icon={<LinkOutlined />} label={t.statLinkedNumbers} value={num(data.linkedNumbers)} />
            <StatCard
              icon={<StopOutlined />}
              label={t.statRestricted}
              value={num(data.restrictedNumbers)}
              accent={data.restrictedNumbers !== null && data.restrictedNumbers > 0}
            />
            <StatCard
              icon={<CheckCircleOutlined />}
              label={t.statCompletedToday}
              value={num(data.tasksCompletedToday)}
            />
            <StatCard icon={<CloseCircleOutlined />} label={t.statFailedToday} value={num(data.tasksFailedToday)} />
            <StatCard icon={<ClockCircleOutlined />} label={t.statInProgress} value={num(data.tasksInProgress)} />
            <StatCard
              icon={<WalletOutlined />}
              label={t.statWalletLiability}
              value={formatMoney(data.walletLiabilityMinor, data.walletCurrency)}
            />
            <StatCard
              icon={<MoneyCollectOutlined />}
              label={t.statPendingWithdrawals}
              value={
                data.pendingWithdrawalsMinor !== null
                  ? `${num(data.pendingWithdrawals)} · ${formatMoney(data.pendingWithdrawalsMinor, data.walletCurrency)}`
                  : num(data.pendingWithdrawals)
              }
              accent={data.pendingWithdrawals !== null && data.pendingWithdrawals > 0}
            />
          </div>
        ) : null}
      </LoadState>
    </div>
  );
}

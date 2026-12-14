import { useCallback, useEffect, useRef, useState } from 'react';
import { Button, Drawer, Input, Select, Skeleton, Table, Tag, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import {
  fetchUserDetail,
  fetchUsers,
  setUserSuspended,
  setUserWalletFrozen,
} from '../api';
import type { UserDetail, UserItem } from '../api';
import {
  LoadState,
  NumberStateTag,
  PageHeader,
  TaskStateTag,
  formatDate,
  formatDateTime,
  formatMoney,
} from '../components';
import { useI18n } from '../i18n';

export default function Users() {
  const { t } = useI18n();
  const [users, setUsers] = useState<UserItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const [detailId, setDetailId] = useState('');
  const [detail, setDetail] = useState<UserDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState('');
  const [acting, setActing] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();
  const searchTimer = useRef<number | undefined>(undefined);

  const load = useCallback(
    async (q: string, st: string) => {
      setLoading(true);
      setError('');
      try {
        setUsers(await fetchUsers(q, st));
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      } finally {
        setLoading(false);
      }
    },
    [],
  );

  useEffect(() => {
    void load('', '');
  }, [load]);

  const onQueryChange = (value: string) => {
    setQuery(value);
    window.clearTimeout(searchTimer.current);
    searchTimer.current = window.setTimeout(() => void load(value, status), 350);
  };

  const onStatusChange = (value: string) => {
    setStatus(value);
    void load(query, value);
  };

  const openDetail = async (user: UserItem) => {
    setDetailId(user.id);
    setDetail(null);
    setDetailError('');
    setDetailLoading(true);
    try {
      setDetail(await fetchUserDetail(user.id));
    } catch (e) {
      setDetailError(e instanceof Error ? e.message : String(e));
    } finally {
      setDetailLoading(false);
    }
  };

  const refreshDetailAndList = async () => {
    if (detailId) {
      try {
        setDetail(await fetchUserDetail(detailId));
      } catch {
        /* suchi phir bhi taza hogi */
      }
    }
    void load(query, status);
  };

  const onSuspendToggle = async () => {
    if (!detail) return;
    setActing(true);
    try {
      await setUserSuspended(detail.user.id, !detail.user.suspended);
      messageApi.success(detail.user.suspended ? t.accountReactivated : t.accountSuspended);
      await refreshDetailAndList();
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : t.updateFailed);
    } finally {
      setActing(false);
    }
  };

  const onWalletToggle = async () => {
    if (!detail) return;
    setActing(true);
    try {
      await setUserWalletFrozen(detail.user.id, !detail.user.walletFrozen);
      messageApi.success(t.walletFreezeSaved);
      await refreshDetailAndList();
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : t.updateFailed);
    } finally {
      setActing(false);
    }
  };

  const columns: ColumnsType<UserItem> = [
    {
      title: t.colUser,
      key: 'user',
      width: 230,
      render: (_, user) => (
        <div className="cell-main">
          <div className="cell-title">{user.name || '—'}</div>
          <div className="cell-sub">{user.email}</div>
        </div>
      ),
    },
    {
      title: t.colNumber,
      key: 'number',
      width: 170,
      render: (_, user) => user.phone || <span className="muted">—</span>,
    },
    {
      title: t.colNumberState,
      key: 'numberState',
      width: 140,
      render: (_, user) => <NumberStateTag state={user.numberState} />,
    },
    {
      title: t.colWallet,
      key: 'wallet',
      width: 170,
      render: (_, user) => (
        <span>
          {formatMoney(user.walletBalanceMinor, user.currency)}
          {user.walletFrozen ? (
            <Tag color="orange" style={{ marginLeft: 8 }}>
              {t.walletFrozen}
            </Tag>
          ) : null}
        </span>
      ),
    },
    {
      title: t.colStatus,
      key: 'status',
      width: 120,
      render: (_, user) =>
        user.suspended ? (
          <Tag color="red">{t.statusSuspended}</Tag>
        ) : (
          <Tag color="green">{t.statusActive}</Tag>
        ),
    },
    {
      title: t.colJoined,
      key: 'joined',
      width: 120,
      render: (_, user) => formatDate(user.createdAt),
    },
    {
      title: t.colActions,
      key: 'actions',
      width: 90,
      fixed: 'right',
      render: (_, user) => (
        <Button size="small" onClick={() => void openDetail(user)}>
          {t.view}
        </Button>
      ),
    },
  ];

  return (
    <div>
      {contextHolder}
      <PageHeader
        title={t.navUsers}
        subtitle={t.usersSubtitle}
        actions={
          <Button icon={<ReloadOutlined />} onClick={() => void load(query, status)} loading={loading}>
            {t.refresh}
          </Button>
        }
      />
      <div className="toolbar">
        <Input
          prefix={<SearchOutlined />}
          placeholder={t.searchUsersPlaceholder}
          value={query}
          onChange={(e) => onQueryChange(e.target.value)}
          allowClear
          className="toolbar-search"
        />
        <Select
          value={status}
          onChange={onStatusChange}
          className="toolbar-select"
          options={[
            { value: '', label: t.allStatuses },
            { value: 'active', label: t.statusActive },
            { value: 'suspended', label: t.statusSuspended },
          ]}
        />
      </div>
      <LoadState
        loading={loading && users.length === 0}
        error={error}
        onRetry={() => void load(query, status)}
        empty={!loading && !error && users.length === 0}
      >
        <div className="panel-card panel-card-flush">
          <Table<UserItem>
            rowKey={(user) => user.id || user.email}
            columns={columns}
            dataSource={users}
            loading={loading}
            pagination={{ pageSize: 20, hideOnSinglePage: true }}
            scroll={{ x: 1040 }}
          />
        </div>
      </LoadState>

      <Drawer
        title={t.userDetail}
        open={detailId !== ''}
        onClose={() => setDetailId('')}
        width={Math.min(520, typeof window !== 'undefined' ? window.innerWidth : 520)}
        destroyOnClose
      >
        {detailLoading ? (
          <Skeleton active paragraph={{ rows: 8 }} />
        ) : detailError ? (
          <LoadState loading={false} error={detailError} onRetry={() => {
            const u = users.find((x) => x.id === detailId);
            if (u) void openDetail(u);
          }}>
            <span />
          </LoadState>
        ) : detail ? (
          <div className="detail-body">
            <div className="detail-head">
              <div>
                <div className="detail-name">{detail.user.name || '—'}</div>
                <div className="muted">{detail.user.email}</div>
                <div className="muted">
                  {detail.user.country}
                  {detail.user.createdAt ? ` · ${t.colJoined} ${formatDate(detail.user.createdAt)}` : ''}
                </div>
              </div>
              {detail.user.suspended ? (
                <Tag color="red">{t.statusSuspended}</Tag>
              ) : (
                <Tag color="green">{t.statusActive}</Tag>
              )}
            </div>

            <div className="detail-actions">
              <Button danger={!detail.user.suspended} loading={acting} onClick={() => void onSuspendToggle()}>
                {detail.user.suspended ? t.reactivateAccount : t.suspendAccount}
              </Button>
              <Button loading={acting} onClick={() => void onWalletToggle()}>
                {detail.user.walletFrozen ? t.unfreezeWallet : t.freezeWallet}
              </Button>
            </div>

            <h3 className="detail-section">{t.numberSection}</h3>
            {detail.number ? (
              <div className="kv-list">
                <div className="kv-row">
                  <span>{t.colNumber}</span>
                  <strong>{detail.number.phone}</strong>
                </div>
                <div className="kv-row">
                  <span>{t.colNumberState}</span>
                  <NumberStateTag state={detail.number.state} />
                </div>
                {detail.number.detail ? (
                  <div className="kv-row">
                    <span>{t.colDetails}</span>
                    <span>{detail.number.detail}</span>
                  </div>
                ) : null}
              </div>
            ) : (
              <p className="muted">{t.noNumberLinked}</p>
            )}

            <h3 className="detail-section">{t.walletSection}</h3>
            <div className="kv-list">
              <div className="kv-row">
                <span>{t.balance}</span>
                <strong>{formatMoney(detail.walletBalanceMinor, detail.currency)}</strong>
              </div>
              {detail.user.walletFrozen ? (
                <div className="kv-row">
                  <span>{t.colStatus}</span>
                  <Tag color="orange">{t.walletFrozen}</Tag>
                </div>
              ) : null}
            </div>
            {detail.entries.length > 0 ? (
              <>
                <h4 className="detail-subsection">{t.walletEntries}</h4>
                <div className="mini-list">
                  {detail.entries.slice(0, 20).map((entry, i) => (
                    <div className="mini-row" key={entry.id || i}>
                      <div>
                        <div>{entry.kind || entry.note || '—'}</div>
                        <div className="cell-sub">{formatDateTime(entry.at)}</div>
                      </div>
                      <strong>{formatMoney(entry.amountMinor, entry.currency || detail.currency)}</strong>
                    </div>
                  ))}
                </div>
              </>
            ) : null}

            <h3 className="detail-section">{t.taskHistory}</h3>
            {detail.tasks.length > 0 ? (
              <div className="mini-list">
                {detail.tasks.slice(0, 30).map((task, i) => (
                  <div className="mini-row" key={task.id || i}>
                    <div>
                      <div>{task.title || '—'}</div>
                      <div className="cell-sub">
                        {formatDateTime(task.at)}
                        {task.rewardMinor !== null
                          ? ` · ${formatMoney(task.rewardMinor, task.currency)}`
                          : ''}
                      </div>
                    </div>
                    <TaskStateTag state={task.status} />
                  </div>
                ))}
              </div>
            ) : (
              <p className="muted">{t.noData}</p>
            )}
          </div>
        ) : null}
      </Drawer>
    </div>
  );
}

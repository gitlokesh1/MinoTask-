import { useCallback, useEffect, useState } from 'react';
import { Button, Input, Modal, Segmented, Table, Tag, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { CheckOutlined, CloseOutlined, ReloadOutlined } from '@ant-design/icons';
import { decideWithdrawal, fetchWithdrawals } from '../api';
import type { Withdrawal } from '../api';
import { LoadState, PageHeader, formatDateTime, formatMoney } from '../components';
import { useI18n } from '../i18n';

type Filter = 'pending' | 'approved' | 'rejected' | '';

export default function Withdrawals() {
  const { t } = useI18n();
  const [rows, setRows] = useState<Withdrawal[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [filter, setFilter] = useState<Filter>('pending');
  const [decision, setDecision] = useState<{ row: Withdrawal; kind: 'approve' | 'reject' } | null>(null);
  const [note, setNote] = useState('');
  const [deciding, setDeciding] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();

  const load = useCallback(async (f: Filter) => {
    setLoading(true);
    setError('');
    try {
      setRows(await fetchWithdrawals(f));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load('pending');
  }, [load]);

  const onFilterChange = (value: string | number) => {
    const f = value as Filter;
    setFilter(f);
    void load(f);
  };

  const onDecide = async () => {
    if (!decision) return;
    setDeciding(true);
    try {
      await decideWithdrawal(decision.row.id, decision.kind, note.trim());
      messageApi.success(decision.kind === 'approve' ? t.withdrawalApproved : t.withdrawalRejected);
      setDecision(null);
      setNote('');
      await load(filter);
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : t.updateFailed);
    } finally {
      setDeciding(false);
    }
  };

  const statusTag = (status: string) => {
    if (status === 'pending') return <Tag color="orange">{t.wdPending}</Tag>;
    if (status === 'approved') return <Tag color="green">{t.wdApproved}</Tag>;
    if (status === 'rejected') return <Tag color="red">{t.wdRejected}</Tag>;
    return <Tag>{status || '—'}</Tag>;
  };

  const columns: ColumnsType<Withdrawal> = [
    {
      title: t.colUser,
      key: 'user',
      width: 230,
      render: (_, row) => (
        <div className="cell-main">
          <div className="cell-title">{row.userName || '—'}</div>
          <div className="cell-sub">{row.userEmail}</div>
        </div>
      ),
    },
    {
      title: t.colAmount,
      key: 'amount',
      width: 130,
      render: (_, row) => <strong>{formatMoney(row.amountMinor, row.currency)}</strong>,
    },
    {
      title: t.colMethod,
      key: 'method',
      width: 230,
      render: (_, row) => (
        <div className="cell-main">
          <div>{row.method || '—'}</div>
          <div className="cell-sub cell-ellipsis">{row.details}</div>
        </div>
      ),
    },
    {
      title: t.colCreated,
      key: 'created',
      width: 170,
      render: (_, row) => formatDateTime(row.createdAt),
    },
    {
      title: t.colStatus,
      key: 'status',
      width: 140,
      render: (_, row) => (
        <div>
          {statusTag(row.status)}
          {row.note ? <div className="cell-sub">{row.note}</div> : null}
        </div>
      ),
    },
    {
      title: t.colActions,
      key: 'actions',
      width: 220,
      fixed: 'right',
      render: (_, row) =>
        row.status === 'pending' ? (
          <span className="row-actions">
            <Button
              size="small"
              type="primary"
              icon={<CheckOutlined />}
              onClick={() => {
                setDecision({ row, kind: 'approve' });
                setNote('');
              }}
            >
              {t.approve}
            </Button>
            <Button
              size="small"
              danger
              icon={<CloseOutlined />}
              onClick={() => {
                setDecision({ row, kind: 'reject' });
                setNote('');
              }}
            >
              {t.reject}
            </Button>
          </span>
        ) : (
          <span className="muted">—</span>
        ),
    },
  ];

  return (
    <div>
      {contextHolder}
      <PageHeader
        title={t.navWithdrawals}
        subtitle={t.withdrawalsSubtitle}
        actions={
          <Button icon={<ReloadOutlined />} onClick={() => void load(filter)} loading={loading}>
            {t.refresh}
          </Button>
        }
      />
      <div className="toolbar">
        <Segmented
          value={filter}
          onChange={onFilterChange}
          options={[
            { value: 'pending', label: t.wdPending },
            { value: 'approved', label: t.wdApproved },
            { value: 'rejected', label: t.wdRejected },
            { value: '', label: t.wdAll },
          ]}
        />
      </div>
      <LoadState
        loading={loading && rows.length === 0}
        error={error}
        onRetry={() => void load(filter)}
        empty={!loading && !error && rows.length === 0}
      >
        <div className="panel-card panel-card-flush">
          <Table<Withdrawal>
            rowKey={(row) => row.id || `${row.userEmail}-${row.createdAt}`}
            columns={columns}
            dataSource={rows}
            loading={loading}
            pagination={{ pageSize: 20, hideOnSinglePage: true }}
            scroll={{ x: 1120 }}
          />
        </div>
      </LoadState>

      <Modal
        title={decision?.kind === 'approve' ? t.approveTitle : t.rejectTitle}
        open={decision !== null}
        onCancel={() => setDecision(null)}
        onOk={() => void onDecide()}
        okText={t.confirm}
        cancelText={t.cancel}
        okButtonProps={{ danger: decision?.kind === 'reject', loading: deciding }}
        destroyOnClose
      >
        {decision ? (
          <div className="decision-summary">
            <div className="kv-row">
              <span>{t.colUser}</span>
              <strong>{decision.row.userName || decision.row.userEmail || '—'}</strong>
            </div>
            <div className="kv-row">
              <span>{t.colAmount}</span>
              <strong>{formatMoney(decision.row.amountMinor, decision.row.currency)}</strong>
            </div>
            <div className="kv-row">
              <span>{t.colMethod}</span>
              <span>{decision.row.method || '—'}</span>
            </div>
            {decision.row.details ? (
              <div className="kv-row">
                <span>{t.colDetails}</span>
                <span>{decision.row.details}</span>
              </div>
            ) : null}
          </div>
        ) : null}
        <label className="field-label" htmlFor="withdrawal-note">
          {t.note}
        </label>
        <Input.TextArea
          id="withdrawal-note"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder={t.notePlaceholder}
          rows={3}
          maxLength={500}
        />
      </Modal>
    </div>
  );
}

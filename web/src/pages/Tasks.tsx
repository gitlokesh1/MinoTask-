import { useCallback, useEffect, useState } from 'react';
import { Button, DatePicker, Form, Input, InputNumber, Modal, Switch, Table, Tag, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons';
import type { Dayjs } from 'dayjs';
import { createTask, fetchTasks, setTaskActive } from '../api';
import type { TaskItem } from '../api';
import { LoadState, PageHeader, formatDateTime, formatMoney } from '../components';
import { useI18n } from '../i18n';

interface TaskFormValues {
  title: string;
  to_phone: string;
  message: string;
  country: string;
  reward: number;
  currency: string;
  max_claims: number;
  expires_at?: Dayjs | null;
}

export default function Tasks() {
  const { t } = useI18n();
  const [tasks, setTasks] = useState<TaskItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [formOpen, setFormOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [togglingId, setTogglingId] = useState('');
  const [form] = Form.useForm<TaskFormValues>();
  const [messageApi, contextHolder] = message.useMessage();

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setTasks(await fetchTasks());
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const onCreate = async (values: TaskFormValues) => {
    setCreating(true);
    try {
      await createTask({
        title: values.title.trim(),
        to_phone: values.to_phone.trim(),
        message: values.message.trim(),
        country: values.country.trim().toUpperCase(),
        reward_minor: Math.round(values.reward * 100),
        currency: values.currency.trim().toUpperCase(),
        max_claims: values.max_claims,
        expires_at: values.expires_at ? values.expires_at.toISOString() : null,
      });
      messageApi.success(t.taskCreated);
      setFormOpen(false);
      form.resetFields();
      await load();
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : t.taskCreateFailed);
    } finally {
      setCreating(false);
    }
  };

  const onToggle = async (task: TaskItem, active: boolean) => {
    setTogglingId(task.id);
    try {
      await setTaskActive(task.id, active);
      setTasks((prev) => prev.map((x) => (x.id === task.id ? { ...x, active } : x)));
      messageApi.success(active ? t.taskEnabled : t.taskDisabled);
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : t.updateFailed);
    } finally {
      setTogglingId('');
    }
  };

  const columns: ColumnsType<TaskItem> = [
    {
      title: t.colTask,
      key: 'task',
      width: 230,
      render: (_, task) => (
        <div className="cell-main">
          <div className="cell-title">{task.title || '—'}</div>
          <div className="cell-sub cell-ellipsis">{task.message}</div>
        </div>
      ),
    },
    {
      title: t.colRecipient,
      key: 'recipient',
      width: 180,
      render: (_, task) => (
        <div>
          <div className="cell-nowrap">{task.toPhone || '—'}</div>
          <div className="cell-sub">{task.country}</div>
        </div>
      ),
    },
    {
      title: t.colReward,
      key: 'reward',
      width: 120,
      render: (_, task) => formatMoney(task.rewardMinor, task.currency),
    },
    {
      title: t.colClaims,
      key: 'claims',
      width: 90,
      render: (_, task) =>
        task.maxClaims !== null
          ? `${task.claimsCount ?? 0} / ${task.maxClaims}`
          : task.claimsCount !== null
            ? String(task.claimsCount)
            : '—',
    },
    {
      title: t.colExpires,
      key: 'expires',
      width: 170,
      render: (_, task) => formatDateTime(task.expiresAt),
    },
    {
      title: t.colStatus,
      key: 'status',
      width: 110,
      render: (_, task) =>
        task.active ? <Tag color="green">{t.active}</Tag> : <Tag>{t.disabled}</Tag>,
    },
    {
      title: t.colActions,
      key: 'actions',
      width: 150,
      fixed: 'right',
      render: (_, task) => (
        <span className="toggle-cell">
          <Switch
            size="small"
            checked={task.active}
            loading={togglingId === task.id}
            onChange={(checked) => void onToggle(task, checked)}
            aria-label={task.active ? t.disable : t.enable}
          />
          <span className="muted">{task.active ? t.active : t.disabled}</span>
        </span>
      ),
    },
  ];

  return (
    <div>
      {contextHolder}
      <PageHeader
        title={t.navTasks}
        subtitle={t.tasksSubtitle}
        actions={
          <>
            <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
              {t.refresh}
            </Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setFormOpen(true)}>
              {t.newTask}
            </Button>
          </>
        }
      />
      <LoadState
        loading={loading && tasks.length === 0}
        error={error}
        onRetry={() => void load()}
        empty={!loading && !error && tasks.length === 0}
      >
        <div className="panel-card panel-card-flush">
          <Table<TaskItem>
            rowKey={(task) => task.id || `${task.title}-${task.createdAt}`}
            columns={columns}
            dataSource={tasks}
            loading={loading}
            pagination={{ pageSize: 20, hideOnSinglePage: true }}
            scroll={{ x: 1050 }}
          />
        </div>
      </LoadState>

      <Modal
        title={t.newTask}
        open={formOpen}
        onCancel={() => setFormOpen(false)}
        footer={null}
        destroyOnClose
        width={560}
      >
        <Form<TaskFormValues>
          form={form}
          layout="vertical"
          onFinish={(values) => void onCreate(values)}
          requiredMark={false}
        >
          <Form.Item
            name="title"
            label={t.taskTitle}
            rules={[{ required: true, message: t.requiredField }]}
          >
            <Input placeholder={t.taskTitlePlaceholder} maxLength={160} />
          </Form.Item>
          <div className="form-row">
            <Form.Item
              name="to_phone"
              label={t.recipientPhone}
              rules={[{ required: true, message: t.requiredField }]}
            >
              <Input placeholder={t.recipientPhonePlaceholder} inputMode="tel" />
            </Form.Item>
            <Form.Item
              name="country"
              label={t.country}
              rules={[{ required: true, message: t.requiredField }]}
            >
              <Input placeholder={t.countryPlaceholder} maxLength={3} />
            </Form.Item>
          </div>
          <Form.Item
            name="message"
            label={t.message}
            rules={[{ required: true, message: t.requiredField }]}
          >
            <Input.TextArea placeholder={t.messagePlaceholder} rows={3} maxLength={1000} showCount />
          </Form.Item>
          <div className="form-row form-row-3">
            <Form.Item
              name="reward"
              label={t.reward}
              rules={[
                { required: true, message: t.requiredField },
                {
                  validator: (_, value: number | undefined) =>
                    value !== undefined && value > 0
                      ? Promise.resolve()
                      : Promise.reject(new Error(t.positiveNumber)),
                },
              ]}
            >
              <InputNumber min={0} step={0.01} style={{ width: '100%' }} placeholder="0.00" />
            </Form.Item>
            <Form.Item
              name="currency"
              label={t.currency}
              rules={[{ required: true, message: t.requiredField }]}
            >
              <Input placeholder={t.currencyPlaceholder} maxLength={3} />
            </Form.Item>
            <Form.Item
              name="max_claims"
              label={t.maxClaims}
              rules={[
                { required: true, message: t.requiredField },
                {
                  validator: (_, value: number | undefined) =>
                    value !== undefined && value > 0
                      ? Promise.resolve()
                      : Promise.reject(new Error(t.positiveNumber)),
                },
              ]}
            >
              <InputNumber min={1} step={1} precision={0} style={{ width: '100%' }} placeholder="1" />
            </Form.Item>
          </div>
          <Form.Item name="expires_at" label={t.expiresAt}>
            <DatePicker
              showTime
              style={{ width: '100%' }}
              placeholder={t.expiresAtPlaceholder}
              format="DD MMM YYYY, HH:mm"
            />
          </Form.Item>
          <div className="form-actions">
            <Button onClick={() => setFormOpen(false)}>{t.cancel}</Button>
            <Button type="primary" htmlType="submit" loading={creating}>
              {creating ? t.creating : t.createTask}
            </Button>
          </div>
        </Form>
      </Modal>
    </div>
  );
}

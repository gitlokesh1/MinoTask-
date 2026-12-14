import { useCallback, useEffect, useState } from 'react';
import { Alert, Button, Input, Switch, message } from 'antd';
import { NotificationOutlined, ReloadOutlined } from '@ant-design/icons';
import { fetchAnnouncement, saveAnnouncement } from '../api';
import { LoadState, PageHeader } from '../components';
import { useI18n } from '../i18n';

export default function Announcement() {
  const { t } = useI18n();
  const [text, setText] = useState('');
  const [active, setActive] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const a = await fetchAnnouncement();
      setText(a.text);
      setActive(a.active);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const onSave = async () => {
    setSaving(true);
    try {
      await saveAnnouncement({ text: text.trim(), active });
      messageApi.success(t.saved);
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : t.saveFailed);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div>
      {contextHolder}
      <PageHeader
        title={t.navAnnouncement}
        subtitle={t.announcementSubtitle}
        actions={
          <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
            {t.refresh}
          </Button>
        }
      />
      <LoadState loading={loading} error={error} onRetry={() => void load()}>
        <div className="panel-card form-card">
          <label className="field-label" htmlFor="announcement-text">
            {t.announcementText}
          </label>
          <Input.TextArea
            id="announcement-text"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={t.announcementPlaceholder}
            rows={4}
            maxLength={1000}
            showCount
          />
          <div className="switch-row">
            <div>
              <div className="switch-label">{t.announcementActive}</div>
              <div className="cell-sub">{t.announcementInactiveHint}</div>
            </div>
            <Switch checked={active} onChange={setActive} />
          </div>
          {text.trim() ? (
            <div className="preview-block">
              <div className="field-label">{t.preview}</div>
              <Alert
                type="info"
                showIcon
                icon={<NotificationOutlined />}
                message={text.trim()}
                className={active ? '' : 'preview-dimmed'}
              />
            </div>
          ) : null}
          <div className="form-actions">
            <Button type="primary" loading={saving} onClick={() => void onSave()}>
              {saving ? t.saving : t.save}
            </Button>
          </div>
        </div>
      </LoadState>
    </div>
  );
}

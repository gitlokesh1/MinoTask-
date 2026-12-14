import { useCallback, useEffect, useState } from 'react';
import { Button, InputNumber, Switch, message } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import { fetchSettings, saveSettings } from '../api';
import type { Settings as SettingsData } from '../api';
import { LoadState, PageHeader } from '../components';
import { useI18n } from '../i18n';

// Ank pehle se bhare nahi jaate: server par jo hai wahi dikhta hai,
// khali matlab "tay nahi" aur placeholder me wahi likha aata hai.
export default function Settings() {
  const { t } = useI18n();
  const [dailyLimit, setDailyLimit] = useState<number | null>(null);
  const [hourlyLimit, setHourlyLimit] = useState<number | null>(null);
  const [minWithdrawal, setMinWithdrawal] = useState<number | null>(null); // major unit
  const [claimTtl, setClaimTtl] = useState<number | null>(null);
  const [signupEnabled, setSignupEnabled] = useState(true);
  const [maintenanceMode, setMaintenanceMode] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();

  const apply = useCallback((s: SettingsData) => {
    setDailyLimit(s.dailyTaskLimit);
    setHourlyLimit(s.hourlyTaskLimit);
    setMinWithdrawal(s.minWithdrawalMinor !== null ? s.minWithdrawalMinor / 100 : null);
    setClaimTtl(s.claimTtlMinutes);
    setSignupEnabled(s.signupEnabled);
    setMaintenanceMode(s.maintenanceMode);
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      apply(await fetchSettings());
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [apply]);

  useEffect(() => {
    void load();
  }, [load]);

  const onSave = async () => {
    setSaving(true);
    try {
      await saveSettings({
        dailyTaskLimit: dailyLimit,
        hourlyTaskLimit: hourlyLimit,
        minWithdrawalMinor: minWithdrawal !== null ? Math.round(minWithdrawal * 100) : null,
        claimTtlMinutes: claimTtl,
        signupEnabled,
        maintenanceMode,
      });
      messageApi.success(t.saved);
      await load();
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
        title={t.navSettings}
        subtitle={t.settingsSubtitle}
        actions={
          <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
            {t.refresh}
          </Button>
        }
      />
      <LoadState loading={loading} error={error} onRetry={() => void load()}>
        <div className="panel-card form-card">
          <div className="settings-grid">
            <div>
              <label className="field-label" htmlFor="daily-limit">
                {t.dailyTaskLimit}
              </label>
              <InputNumber
                id="daily-limit"
                value={dailyLimit}
                onChange={(v) => setDailyLimit(v)}
                min={0}
                precision={0}
                placeholder={t.notSet}
                style={{ width: '100%' }}
              />
              <div className="field-hint">{t.dailyTaskLimitHint}</div>
            </div>
            <div>
              <label className="field-label" htmlFor="hourly-limit">
                {t.hourlyTaskLimit}
              </label>
              <InputNumber
                id="hourly-limit"
                value={hourlyLimit}
                onChange={(v) => setHourlyLimit(v)}
                min={0}
                precision={0}
                placeholder={t.notSet}
                style={{ width: '100%' }}
              />
              <div className="field-hint">{t.hourlyTaskLimitHint}</div>
            </div>
            <div>
              <label className="field-label" htmlFor="min-withdrawal">
                {t.minWithdrawal}
              </label>
              <InputNumber
                id="min-withdrawal"
                value={minWithdrawal}
                onChange={(v) => setMinWithdrawal(v)}
                min={0}
                step={0.01}
                placeholder={t.notSet}
                style={{ width: '100%' }}
              />
              <div className="field-hint">{t.minWithdrawalHint}</div>
            </div>
            <div>
              <label className="field-label" htmlFor="claim-ttl">
                {t.claimTtl}
              </label>
              <InputNumber
                id="claim-ttl"
                value={claimTtl}
                onChange={(v) => setClaimTtl(v)}
                min={0}
                precision={0}
                placeholder={t.notSet}
                style={{ width: '100%' }}
              />
              <div className="field-hint">{t.claimTtlHint}</div>
            </div>
          </div>

          <div className="switch-row">
            <div>
              <div className="switch-label">{t.signupEnabled}</div>
              <div className="cell-sub">{t.signupEnabledHint}</div>
            </div>
            <Switch checked={signupEnabled} onChange={setSignupEnabled} />
          </div>
          <div className="switch-row">
            <div>
              <div className="switch-label">{t.maintenanceMode}</div>
              <div className="cell-sub">{t.maintenanceModeHint}</div>
            </div>
            <Switch checked={maintenanceMode} onChange={setMaintenanceMode} />
          </div>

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

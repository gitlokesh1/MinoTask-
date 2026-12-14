import { Suspense, lazy, useCallback, useEffect, useMemo, useState } from 'react';
import { Alert, Button, Dropdown, Form, Input, Spin } from 'antd';
import type { MenuProps } from 'antd';
import {
  AppstoreOutlined,
  CheckSquareOutlined,
  GlobalOutlined,
  LogoutOutlined,
  MoreOutlined,
  NotificationOutlined,
  SettingOutlined,
  TeamOutlined,
  WalletOutlined,
} from '@ant-design/icons';
import { fetchMe, loadToken, login, logout, setUnauthorizedHandler } from './api';
import type { AdminMe } from './api';
import { BrandMark } from './components';
import { LANGS, useI18n } from './i18n';
const Overview = lazy(() => import('./pages/Overview'));
const Tasks = lazy(() => import('./pages/Tasks'));
const Users = lazy(() => import('./pages/Users'));
const Withdrawals = lazy(() => import('./pages/Withdrawals'));
const Announcement = lazy(() => import('./pages/Announcement'));
const Settings = lazy(() => import('./pages/Settings'));

type Section = 'overview' | 'tasks' | 'users' | 'withdrawals' | 'announcement' | 'settings';

function LanguageDropdown() {
  const { lang, setLang, t } = useI18n();
  const items: MenuProps['items'] = LANGS.map((l) => ({
    key: l.code,
    label: l.label,
    onClick: () => setLang(l.code),
  }));
  const current = LANGS.find((l) => l.code === lang);
  return (
    <Dropdown menu={{ items, selectedKeys: [lang] }} trigger={['click']} placement="bottomRight">
      <Button type="text" icon={<GlobalOutlined />} aria-label={t.language} className="topbar-btn">
        <span className="lang-label">{current?.label}</span>
      </Button>
    </Dropdown>
  );
}

function LoginPage({ onSignedIn, notice }: { onSignedIn: (me: AdminMe) => void; notice: string }) {
  const { t } = useI18n();
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const onFinish = async (values: { email: string; password: string }) => {
    setSubmitting(true);
    setError('');
    try {
      const me = await login(values.email.trim(), values.password);
      onSignedIn(me);
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : t.loginFailed);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="login-shell">
      <div className="login-topbar">
        <LanguageDropdown />
      </div>
      <div className="login-card">
        <div className="login-brand">
          <BrandMark size={44} />
          <div>
            <div className="login-brand-name">{t.appName}</div>
            <div className="login-brand-sub">{t.adminConsole}</div>
          </div>
        </div>
        <h1 className="login-title">{t.loginTitle}</h1>
        <p className="login-subtitle">{t.loginSubtitle}</p>
        {notice ? <Alert type="warning" showIcon message={notice} className="login-alert" /> : null}
        {error ? <Alert type="error" showIcon message={error} className="login-alert" /> : null}
        <Form layout="vertical" onFinish={(values) => void onFinish(values)} requiredMark={false}>
          <Form.Item
            name="email"
            label={t.email}
            rules={[
              { required: true, message: t.requiredField },
              { type: 'email', message: t.requiredField },
            ]}
          >
            <Input placeholder={t.emailPlaceholder} autoComplete="username" size="large" />
          </Form.Item>
          <Form.Item
            name="password"
            label={t.password}
            rules={[{ required: true, message: t.requiredField }]}
          >
            <Input.Password
              placeholder={t.passwordPlaceholder}
              autoComplete="current-password"
              size="large"
            />
          </Form.Item>
          <Button type="primary" htmlType="submit" size="large" block loading={submitting}>
            {submitting ? t.signingIn : t.signIn}
          </Button>
        </Form>
      </div>
    </div>
  );
}

export default function App() {
  const { t } = useI18n();
  const [me, setMe] = useState<AdminMe | null>(null);
  const [checking, setChecking] = useState(true);
  const [notice, setNotice] = useState('');
  const [section, setSection] = useState<Section>('overview');

  useEffect(() => {
    setUnauthorizedHandler(() => {
      setMe((prev) => {
        if (prev) setNotice(t.sessionExpired);
        return null;
      });
    });
    return () => setUnauthorizedHandler(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      if (!loadToken()) {
        // Cookie-based session bhi ho sakta hai; ek baar me jaanch lo.
        try {
          const who = await fetchMe();
          if (!cancelled && (who.email || who.name)) setMe(who);
        } catch {
          /* login page dikhega */
        } finally {
          if (!cancelled) setChecking(false);
        }
        return;
      }
      try {
        const who = await fetchMe();
        if (!cancelled) setMe(who);
      } catch {
        if (!cancelled) setMe(null);
      } finally {
        if (!cancelled) setChecking(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const onLogout = useCallback(async () => {
    await logout();
    setMe(null);
    setSection('overview');
    setNotice('');
  }, []);

  const navItems = useMemo(
    () => [
      { key: 'overview' as Section, label: t.navOverview, icon: <AppstoreOutlined /> },
      { key: 'tasks' as Section, label: t.navTasks, icon: <CheckSquareOutlined /> },
      { key: 'users' as Section, label: t.navUsers, icon: <TeamOutlined /> },
      { key: 'withdrawals' as Section, label: t.navWithdrawals, icon: <WalletOutlined /> },
      { key: 'announcement' as Section, label: t.navAnnouncement, icon: <NotificationOutlined /> },
      { key: 'settings' as Section, label: t.navSettings, icon: <SettingOutlined /> },
    ],
    [t],
  );

  const menuItems: MenuProps['items'] = [
    ...navItems.map((item) => ({
      key: item.key,
      icon: item.icon,
      label: item.label,
      onClick: () => setSection(item.key),
    })),
    { type: 'divider' as const },
    {
      key: 'account-group',
      type: 'group' as const,
      label: me?.email ? `${t.account} · ${me.email}` : t.account,
      children: [
        {
          key: 'logout',
          icon: <LogoutOutlined />,
          label: t.logout,
          onClick: () => void onLogout(),
        },
      ],
    },
  ];

  if (checking) {
    return (
      <div className="boot-shell">
        <Spin size="large" />
      </div>
    );
  }

  if (!me) {
    return (
      <LoginPage
        notice={notice}
        onSignedIn={(who) => {
          setNotice('');
          setMe(who);
        }}
      />
    );
  }

  const activeLabel = navItems.find((i) => i.key === section)?.label ?? '';

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="sidebar-brand">
          <BrandMark size={36} />
          <div>
            <div className="sidebar-brand-name">{t.appName}</div>
            <div className="sidebar-brand-sub">{t.adminConsole}</div>
          </div>
        </div>
        <nav className="sidebar-nav">
          {navItems.map((item) => (
            <button
              key={item.key}
              type="button"
              className={`sidebar-link${section === item.key ? ' sidebar-link-active' : ''}`}
              onClick={() => setSection(item.key)}
            >
              <span className="sidebar-link-icon">{item.icon}</span>
              {item.label}
            </button>
          ))}
        </nav>
        <div className="sidebar-foot">
          {me.email ? <div className="sidebar-email">{me.email}</div> : null}
          <button type="button" className="sidebar-link" onClick={() => void onLogout()}>
            <span className="sidebar-link-icon">
              <LogoutOutlined />
            </span>
            {t.logout}
          </button>
        </div>
      </aside>

      <div className="main-column">
        <header className="topbar">
          <div className="topbar-brand">
            <BrandMark size={30} />
            <span className="topbar-title">{activeLabel}</span>
          </div>
          <div className="topbar-actions">
            <LanguageDropdown />
            <Dropdown
              menu={{ items: menuItems, selectedKeys: [section] }}
              trigger={['click']}
              placement="bottomRight"
            >
              <Button
                type="text"
                icon={<MoreOutlined className="more-icon" />}
                aria-label={t.menu}
                className="topbar-btn"
              />
            </Dropdown>
          </div>
        </header>
        <main className="content">
          <Suspense fallback={<div className="boot-shell"><Spin size="large" /></div>}>
          {section === 'overview' ? <Overview /> : null}
          {section === 'tasks' ? <Tasks /> : null}
          {section === 'users' ? <Users /> : null}
          {section === 'withdrawals' ? <Withdrawals /> : null}
          {section === 'announcement' ? <Announcement /> : null}
          {section === 'settings' ? <Settings /> : null}
          </Suspense>
        </main>
      </div>
    </div>
  );
}

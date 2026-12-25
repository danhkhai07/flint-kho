import { useEffect, useState } from 'react';
import '@fontsource/be-vietnam-pro/400.css';
import '@fontsource/be-vietnam-pro/600.css';
import '@fontsource/be-vietnam-pro/700.css';
import '../../shared/styles.css';
import { appConfig, logout } from '../../domains/access/api';
import { hooks, message, read } from '../../shared/api';
import { setFormats } from '../../shared/format';
import { Icon } from '../../shared/icons';
import { Link, useLocation } from '../../shared/router';
import { can, setMe } from '../../shared/session';
import { asset } from '../../shared/site';
import type { App } from '../../shared/types.gen';
import { useToast } from '../../shared/ui';
import { Gatekeeper, Login, PasswordForm, Setup } from './Accounts';
import { kho } from './pages';

function apply(config: App) {
  setFormats(config); setMe(config.user);
  document.documentElement.style.setProperty('--accent', config.brand.accent);
  document.title = config.brand.name;
}

export default function Shell({ first }: { first: App }) {
  const [config, setConfig] = useState(() => { apply(first); return first; });
  const [error, setError] = useState('');
  const [menu, setMenu] = useState(false);
  const [password, setPassword] = useState(false);
  const loc = useLocation();
  const path = (loc.split('?')[0] ?? '').replace(/\/$/, '') || '/';
  const [toastEl, toast] = useToast();
  const load = () => read(appConfig).then((c) => { apply(c); setConfig(c); }).catch((e: unknown) => setError(message(e)));
  useEffect(() => { hooks.signedOut = () => void load(); }, []);
  useEffect(() => setMenu(false), [loc]);
  if (error) return <div className="empty crash" role="alert"><p>{error}</p><div><button className="button primary" onClick={() => window.location.reload()}>Thử lại</button></div></div>;
  if (!config.auth.signedIn) {
    if (config.auth.mode === 'host') return <p className="empty">Đăng nhập ở trang chính rồi mở lại trang này.</p>;
    return config.auth.setup ? <Setup config={config} onDone={load} /> : <Login config={config} onDone={load} />;
  }
  const page = kho.route(path, { config, toast, reloadConfig: load });
  const active = (to: string) => to === '/' ? path === '/' : path === to || path.startsWith(to + '/');
  return <div className="app">
    <header className="topbar">
      <button className="icon-btn menu-btn" aria-label="Mở menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><Icon name="menu" size={22} /></button>
      <Link to="/" className="brand" aria-label={config.brand.name}><img src={asset(config.brand.logo)} alt="" height="28" /><span>{config.brand.name}</span></Link>
      <div className="quick">{can('stock') && kho.quick}</div>
    </header>
    <nav className={'sidebar' + (menu ? ' open' : '')} aria-label="Điều hướng">
      {kho.nav(config).map((g) => <div key={g.group} className="nav-group">{g.group && <p>{g.group}</p>}
        {g.links.map(([to, label]) => <Link key={to} to={to} className={active(to) ? 'active' : ''} aria-current={active(to) ? 'page' : undefined}>{label}</Link>)}
      </div>)}
      {config.user && <div className="me"><div><b>{config.user.name}</b><span className="muted">{config.roles.find((r) => r.id === config.user?.role)?.label}</span></div>
        {config.auth.mode === 'own' && <><button className="linkish" onClick={() => { setMenu(false); setPassword(true); }}>Đổi mật khẩu</button><button className="linkish" onClick={() => void logout().then(load)}>Đăng xuất</button></>}</div>}
      {config.demo.enabled && <p className="demo-note">Bản demo, dữ liệu mẫu có thể nạp lại trong Cấu hình.</p>}
    </nav>
    {menu && <div className="scrim" onClick={() => setMenu(false)} />}
    <main className="content">{page ?? <p className="empty">Không tìm thấy trang. <Link to="/">Về tổng quan</Link></p>}</main>
    {toastEl}{password && <PasswordForm toast={toast} onClose={() => setPassword(false)} />}<Gatekeeper config={config} />
  </div>;
}

import { useEffect, useState } from 'react';
import '@fontsource/be-vietnam-pro/400.css';
import '@fontsource/be-vietnam-pro/600.css';
import '@fontsource/be-vietnam-pro/700.css';
import '../../shared/styles.css';
import { appConfig, login, typed } from '../../domains/access/api';
import { hooks, message, read } from '../../shared/api';
import { setFormats } from '../../shared/format';
import { Icon } from '../../shared/icons';
import { Link, useLocation } from '../../shared/router';
import { asset } from '../../shared/site';
import type { App } from '../../shared/types.gen';
import { useToast } from '../../shared/ui';
import { kho } from './pages';

function Login({ config, onDone }: { config: App; onDone: () => void }) {
  const [error, setError] = useState('');
  return <main className="login"><form className="card" onSubmit={async (e) => {
    e.preventDefault();
    try { await login(typed<'password'>(e.currentTarget)); onDone(); } catch (x) { setError(message(x)); }
  }}><img src={asset(config.brand.logo)} alt="" height="40" /><h1>{config.brand.name}</h1>
    <label className="field"><span>Mật khẩu</span><input type="password" name="password" required autoFocus /></label>
    {error && <p className="form-error">{error}</p>}<button className="button primary">Đăng nhập</button></form></main>;
}

function apply(config: App) {
  setFormats(config);
  document.documentElement.style.setProperty('--accent', config.brand.accent);
  document.title = config.brand.name;
}

export default function Shell({ first }: { first: App }) {
  const [config, setConfig] = useState(() => { apply(first); return first; });
  const [error, setError] = useState('');
  const [menu, setMenu] = useState(false);
  const loc = useLocation();
  const path = (loc.split('?')[0] ?? '').replace(/\/$/, '') || '/';
  const [toastEl, toast] = useToast();
  const load = () => read(appConfig).then((c) => { apply(c); setConfig(c); }).catch((e: unknown) => setError(message(e)));
  useEffect(() => { hooks.signedOut = () => void load(); }, []);
  useEffect(() => setMenu(false), [loc]);
  if (error) return <div className="empty crash" role="alert"><p>{error}</p><div><button className="button primary" onClick={() => window.location.reload()}>Thử lại</button></div></div>;
  if (!config.auth.signedIn) return <Login config={config} onDone={() => void load()} />;
  const page = kho.route(path, { config, toast });
  const active = (to: string) => to === '/' ? path === '/' : path === to || path.startsWith(to + '/');
  return <div className="app">
    <header className="topbar">
      <button className="icon-btn menu-btn" aria-label="Mở menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><Icon name="menu" size={22} /></button>
      <Link to="/" className="brand" aria-label={config.brand.name}><img src={asset(config.brand.logo)} alt="" height="28" /><span>{config.brand.name}</span></Link>
      <div className="quick">{kho.quick}</div>
    </header>
    <nav className={'sidebar' + (menu ? ' open' : '')} aria-label="Điều hướng">
      {kho.nav(config).map((g) => <div key={g.group} className="nav-group">{g.group && <p>{g.group}</p>}
        {g.links.map(([to, label]) => <Link key={to} to={to} className={active(to) ? 'active' : ''} aria-current={active(to) ? 'page' : undefined}>{label}</Link>)}
      </div>)}
      {config.demo.enabled && <p className="demo-note">Bản demo, dữ liệu mẫu có thể nạp lại trong Cấu hình.</p>}
    </nav>
    {menu && <div className="scrim" onClick={() => setMenu(false)} />}
    <main className="content">{page ?? <p className="empty">Không tìm thấy trang. <Link to="/">Về tổng quan</Link></p>}</main>
    {toastEl}
  </div>;
}

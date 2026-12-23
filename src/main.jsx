import React, { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { Icon } from './icons.jsx';
import Safe from './Safe.jsx';
import '@fontsource/be-vietnam-pro/400.css';
import '@fontsource/be-vietnam-pro/600.css';
import '@fontsource/be-vietnam-pro/700.css';
import './styles.css';
import { api, useLocation, setFormats, DOC_TYPES } from './lib.js';
import { Link, useToast } from './ui.jsx';
import Overview from './pages/Overview.jsx';
import Items, { Stock } from './pages/Items.jsx';
import { DocumentList, DocumentForm } from './pages/Documents.jsx';
import Suppliers from './pages/Suppliers.jsx';
import Warehouses, { Settings } from './pages/Warehouses.jsx';

const nav = (config) => [
  { group: '', links: [['/', 'Tổng quan']] },
  { group: config.labels.item, links: [['/ton-kho', 'Tồn kho'], ['/hang-hoa', 'Danh mục ' + config.labels.item.toLowerCase()]] },
  { group: 'Giao dịch', links: Object.values(DOC_TYPES).map((t) => [t.path, t.short]) },
  { group: 'Đối tác & thiết lập', links: [['/nha-cung-cap', config.labels.supplier], ['/kho', 'Danh sách ' + config.labels.warehouse.toLowerCase()], ['/cau-hinh', 'Cấu hình']] },
];

function route(path, props) {
  if (path === '/') return <Overview {...props} />;
  if (path === '/ton-kho') return <Stock {...props} />;
  if (path === '/hang-hoa') return <Items {...props} />;
  if (path === '/nha-cung-cap') return <Suppliers {...props} />;
  if (path === '/kho') return <Warehouses {...props} />;
  if (path === '/cau-hinh') return <Settings {...props} />;
  for (const [type, t] of Object.entries(DOC_TYPES)) {
    if (path === t.path) return <DocumentList key={type} type={type} {...props} />;
    if (path === t.path + '/moi') return <DocumentForm key={type + 'new'} type={type} {...props} />;
    const m = new RegExp('^' + t.path + '/([\\w-]+)/sua$').exec(path);
    if (m) return <DocumentForm key={m[1]} type={type} id={m[1]} {...props} />;
  }
  return <p className="empty">Không tìm thấy trang. <Link to="/">Về tổng quan</Link></p>;
}

function Login({ config, onDone }) {
  const [error, setError] = useState('');
  return <main className="login"><form className="card" onSubmit={async (e) => {
    e.preventDefault();
    try { await api('/api/login', 'POST', { password: new FormData(e.currentTarget).get('password') }); onDone(); } catch (x) { setError(x.message); }
  }}><img src={config.brand.logo} alt="" height="40" /><h1>{config.brand.name}</h1>
    <label className="field"><span>Mật khẩu</span><input type="password" name="password" required autoFocus /></label>
    {error && <p className="form-error">{error}</p>}<button className="button primary">Đăng nhập</button></form></main>;
}

function App() {
  const [config, setConfig] = useState(null);
  const [error, setError] = useState('');
  const [menu, setMenu] = useState(false);
  const loc = useLocation();
  const path = loc.split('?')[0].replace(/\/$/, '') || '/';
  const [toastEl, toast] = useToast();
  const load = () => api('/api/config').then((c) => {
    setFormats(c); setConfig(c);
    document.documentElement.style.setProperty('--accent', c.brand.accent);
    document.title = c.brand.name;
  }).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);
  useEffect(() => setMenu(false), [loc]);
  if (error) return <p className="empty">{error}</p>;
  if (!config) return <p className="empty">Đang mở…</p>;
  if (config.auth.enabled && !config.auth.signedIn) return <Login config={config} onDone={load} />;
  const active = (to) => to === '/' ? path === '/' : path === to || path.startsWith(to + '/');
  return <div className="app">
    <header className="topbar">
      <button className="icon-btn menu-btn" aria-label="Mở menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><Icon name="menu" size={22} /></button>
      <Link to="/" className="brand" aria-label={config.brand.name}><img src={config.brand.logo} alt="" height="28" /><span>{config.brand.name}</span></Link>
      <div className="quick">
        <Link className="button primary compact" to="/nhap-hang/moi"><Icon name="plus" size={15} />Nhập hàng</Link>
        <Link className="button compact on-dark" to="/xuat-kho/moi"><Icon name="plus" size={15} />Xuất kho</Link>
      </div>
    </header>
    <nav className={'sidebar' + (menu ? ' open' : '')} aria-label="Điều hướng">
      {nav(config).map((g) => <div key={g.group} className="nav-group">{g.group && <p>{g.group}</p>}
        {g.links.map(([to, label]) => <Link key={to} to={to} className={active(to) ? 'active' : ''} aria-current={active(to) ? 'page' : undefined}>{label}</Link>)}
      </div>)}
      {config.demo.enabled && <p className="demo-note">Bản demo, dữ liệu mẫu có thể nạp lại trong Cấu hình.</p>}
    </nav>
    {menu && <div className="scrim" onClick={() => setMenu(false)} />}
    <main className="content">{route(path, { config, toast })}</main>
    {toastEl}
  </div>;
}

createRoot(document.getElementById('root')).render(<Safe><App /></Safe>);

// Signing in, accounts, the log and backups in the look of Flint Kho. The server decides who may do what; see internal/suite/warehouse.go.
import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { audit, backUpNow, backupFile, backupSize, backups, changePassword, login, people, savePerson, saveRoles, setup, typed } from '../../domains/access/api';
import { hooks, message, useApi, type Extra } from '../../shared/api';
import { dateRange, FilterBar, type DateRange } from '../../shared/filters';
import { fmtDateTime } from '../../shared/format';
import { Icon } from '../../shared/icons';
import { asset } from '../../shared/site';
import type { AccessUser, App, Role, RoleInput, UsersView } from '../../shared/types.gen';
import { Badge, Empty, Field, Modal, Open, PageHead, type PageProps, type Toast } from '../../shared/ui';

interface Entrance { config: App; onDone: () => Promise<void> }
function Gate({ config, title, note, button, onSubmit, children }: { config: App; title: string; note?: string; button: string; onSubmit: (form: HTMLFormElement) => Promise<unknown>; children: ReactNode }) {
  const [error, setError] = useState(''); const [busy, setBusy] = useState(false);
  return <main className="login"><form className="card" onSubmit={async (e) => {
    e.preventDefault(); setBusy(true); setError('');
    try { await onSubmit(e.currentTarget); } catch (x) { setError(message(x)); setBusy(false); }
  }}>{config.brand.logo && <img src={asset(config.brand.logo)} alt="" height="40" />}<h1>{title}</h1>{note && <p className="muted">{note}</p>}{children}
    {error && <p className="form-error" role="alert">{error}</p>}<button className="button primary" disabled={busy}>{button}</button></form></main>;
}
export const Login = ({ config, onDone }: Entrance) => <Gate config={config} title={config.brand.name} button="Đăng nhập" onSubmit={async (form) => { await login(typed<'username' | 'password'>(form)); await onDone(); }}>
  {config.auth.mode === 'own' && <Field label="Tên đăng nhập"><input name="username" required autoFocus autoComplete="username" autoCapitalize="none" /></Field>}
  <Field label="Mật khẩu"><input type="password" name="password" required autoFocus={config.auth.mode !== 'own'} autoComplete="current-password" /></Field></Gate>;
export const Setup = ({ config, onDone }: Entrance) => <Gate config={config} title="Thiết lập kho" note="Chỉ làm một lần, để tạo tài khoản chủ kho." button="Bắt đầu dùng" onSubmit={async (form) => { await setup(typed<'code' | 'shop' | 'name' | 'username' | 'password'>(form)); await onDone(); }}>
  <Field label="Mã thiết lập" hint="In ra lúc cài đặt phần mềm"><input name="code" required autoFocus autoComplete="off" autoCapitalize="none" /></Field>
  <Field label="Tên hiện trên phần mềm"><input name="shop" required maxLength={60} defaultValue={config.brand.name} /></Field>
  <Field label="Tên của bạn"><input name="name" required maxLength={60} autoComplete="name" /></Field>
  <Field label="Tên đăng nhập"><input name="username" required minLength={3} autoComplete="username" autoCapitalize="none" /></Field>
  <Field label="Mật khẩu" hint="Từ 8 ký tự"><input type="password" name="password" required minLength={8} autoComplete="new-password" /></Field></Gate>;

export function PasswordForm({ onClose, toast }: { onClose: () => void; toast: Toast }) {
  const [error, setError] = useState('');
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault(); setError('');
    try { await changePassword(typed<'current' | 'password'>(e.currentTarget)); toast('Đã đổi mật khẩu. Các máy khác cần đăng nhập lại.'); onClose(); } catch (x) { setError(message(x)); }
  }
  return <Modal title="Đổi mật khẩu" onClose={onClose} footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="password-form">Đổi mật khẩu</button></>}>
    <form id="password-form" className="form-grid" onSubmit={save}>
      <Field label="Mật khẩu hiện tại"><input type="password" name="current" required autoFocus autoComplete="current-password" /></Field>
      <Field label="Mật khẩu mới" hint="Từ 8 ký tự"><input type="password" name="password" required minLength={8} autoComplete="new-password" /></Field>
      {error && <p className="form-error wide" role="alert">{error}</p>}</form></Modal>;
}

/** The server refused something a manager may allow: ask here, then the same request goes on. */
export function Gatekeeper({ config }: { config: App }) {
  const [ask, setAsk] = useState<{ reason: string; again: boolean; answer: (extra: Extra | null) => void; n: number } | null>(null);
  useEffect(() => { hooks.need = (_, reason, again) => new Promise((answer) => { setAsk((old) => ({ reason, again, answer, n: (old?.n ?? 0) + 1 })); }); return () => { hooks.need = null; }; }, []);
  if (!ask) return null;
  const done = (extra: Extra | null) => { setAsk(null); ask.answer(extra); };
  if (config.auth.mode === 'host') return <Modal title="Cần người có quyền" onClose={() => done(null)}><p>{ask.reason}</p></Modal>;
  return <Modal key={ask.n} title="Cần quản lý duyệt" onClose={() => done(null)} footer={<><button className="button" onClick={() => done(null)}>Bỏ qua</button><button className="button primary" form="approve-form">Duyệt</button></>}>
    <form id="approve-form" className="form-grid" onSubmit={(e) => { e.preventDefault(); done({ approve: typed(e.currentTarget) }); }}>
      <p className={'wide' + (ask.again ? ' form-error' : '')}>{ask.reason}</p>
      <Field label="Tên đăng nhập của quản lý"><input name="username" required autoFocus autoComplete="off" autoCapitalize="none" /></Field>
      <Field label="Mật khẩu"><input type="password" name="password" required autoComplete="off" /></Field></form></Modal>;
}

function UserForm({ user, roles, onClose, onSaved }: { user: AccessUser | null; roles: Role[]; onClose: () => void; onSaved: () => void }) {
  const [form, setForm] = useState({ name: user?.name ?? '', username: user?.username ?? '', role: user?.role ?? roles.at(-1)?.id ?? '', active: user?.active ?? true, password: '' });
  const [error, setError] = useState('');
  const set = (more: Partial<typeof form>) => setForm((f) => ({ ...f, ...more }));
  async function save(e: FormEvent) {
    e.preventDefault(); setError('');
    const { password, ...rest } = form;
    try { await savePerson(user?.id, { ...rest, ...(password && { password }) }); onSaved(); } catch (x) { setError(message(x)); }
  }
  return <Modal title={user ? 'Sửa tài khoản' : 'Thêm tài khoản'} onClose={onClose} footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="user-form">Lưu</button></>}>
    <form id="user-form" className="form-grid" onSubmit={save}>
      <Field label="Tên nhân viên"><input value={form.name} required autoFocus maxLength={60} onChange={(e) => set({ name: e.target.value })} /></Field>
      <Field label="Tên đăng nhập"><input value={form.username} required minLength={3} maxLength={60} autoCapitalize="none" autoComplete="off" onChange={(e) => set({ username: e.target.value })} /></Field>
      <Field label="Vai trò"><select value={form.role} onChange={(e) => set({ role: e.target.value })}>{roles.map((r) => <option key={r.id} value={r.id}>{r.label}</option>)}</select></Field>
      <Field label={user ? 'Mật khẩu mới' : 'Mật khẩu'} hint={user ? 'Bỏ trống nếu không đổi' : 'Từ 8 ký tự'}><input type="password" value={form.password} required={!user} minLength={8} autoComplete="new-password" onChange={(e) => set({ password: e.target.value })} /></Field>
      {user && <label className="check wide"><input type="checkbox" checked={form.active} onChange={(e) => set({ active: e.target.checked })} /> Được đăng nhập</label>}
      {error && <p className="form-error wide" role="alert">{error}</p>}</form></Modal>;
}

function Roles({ data, onSaved, toast }: { data: UsersView; onSaved: () => void; toast: Toast }) {
  const [roles, setRoles] = useState<RoleInput[]>(() => data.roles.filter((r) => r.id !== 'owner')); const [dirty, setDirty] = useState(false);
  const change = (i: number, v: Partial<RoleInput>) => { setDirty(true); setRoles(roles.map((r, j) => j === i ? { ...r, ...v } : r)); };
  async function save() { try { await saveRoles({ roles }); setDirty(false); onSaved(); toast('Đã lưu quyền.'); } catch (e) { toast(message(e), 'error'); } }
  return <section className="card roles"><h2>Quyền theo vai trò</h2><p className="muted">Chủ kho làm được mọi việc. Hủy chứng từ và trả tiền ngoài quyền thì máy hỏi tài khoản quản lý để duyệt tại chỗ.</p>
    <div className="table-wrap"><table className="table compact"><thead><tr><th>Việc</th>{roles.map((r, i) => <th key={r.id || i}><input value={r.label} aria-label="Tên vai trò" maxLength={60} onChange={(e) => change(i, { label: e.target.value })} /></th>)}</tr></thead>
      <tbody>{data.permissions.filter((p) => p.id !== 'users').map((p) => <tr key={p.id}><td>{p.label}</td>{roles.map((r, i) => <td key={r.id || i}><input type="checkbox" aria-label={`${r.label}: ${p.label}`} checked={r.can.includes(p.id)} onChange={(e) => change(i, { can: e.target.checked ? [...r.can, p.id] : r.can.filter((x) => x !== p.id) })} /></td>)}</tr>)}</tbody></table></div>
    <div className="page-actions"><button className="button" onClick={() => { setDirty(true); setRoles([...roles, { id: '', label: 'Vai trò mới', can: ['stock'], maxDiscount: 0 }]); }}>Thêm vai trò</button><button className="button primary" disabled={!dirty} onClick={save}>Lưu quyền</button></div></section>;
}

export function Users({ config, toast }: PageProps) {
  const { data, error, reload } = useApi(people); const [editing, setEditing] = useState<AccessUser | 'new' | null>(null); const host = config.auth.mode === 'host';
  return <>
    <PageHead title="Tài khoản" sub={host ? 'Đăng nhập và tài khoản do trang web chính quản lý.' : 'Mỗi người một tài khoản, để biết ai đã làm gì.'}>
      {!host && <button className="button primary" onClick={() => setEditing('new')}><Icon name="plus" size={16} />Thêm tài khoản</button>}</PageHead>
    {error && <p className="form-error">{error}</p>}
    {!host && <div className="table-wrap card flush"><table className="table fold"><thead><tr><th>Nhân viên</th><th>Tên đăng nhập</th><th>Vai trò</th><th>Đăng nhập gần nhất</th><th>Trạng thái</th></tr></thead>
      <tbody>{data?.users.map((u) => <tr key={u.id} className="clickable" onClick={() => setEditing(u)}>
        <td className="at-main"><Open>{u.name}</Open></td><td className="at-sub">{u.username}</td><td className="at-end">{data.roles.find((r) => r.id === u.role)?.label}</td>
        <td className="at-low">{fmtDateTime(u.last_login) || 'Chưa đăng nhập'}</td><td className="at-side">{u.active ? <Badge tone="green">Đang dùng</Badge> : <Badge>Đã khóa</Badge>}</td></tr>)}</tbody></table>{!data && !error && <Empty>Đang tải…</Empty>}</div>}
    {data && <Roles data={data} onSaved={reload} toast={toast} />}
    {data && editing && <UserForm user={editing === 'new' ? null : editing} roles={data.roles} onClose={() => setEditing(null)} onSaved={() => { setEditing(null); reload(); toast('Đã lưu tài khoản.'); }} />}
  </>;
}

export function Audit() {
  const [q, setQ] = useState(''); const [f, setF] = useState({ time: null as DateRange | null, user: '' }); const [limit, setLimit] = useState(100);
  const [from, to] = dateRange(f.time);
  const { data, error } = useApi(audit({ q, from, to, user: f.user, limit }));
  return <><PageHead title="Nhật ký" sub="Ai đã làm gì, lúc nào." />
    <FilterBar q={q} onQ={setQ} placeholder="Tìm việc, số chứng từ, tên" values={f} onChange={setF} fields={[{ key: 'time', label: 'Thời gian', type: 'daterange' }, { key: 'user', label: 'Người làm', type: 'select', options: (data?.users ?? []).map((u) => [u, u]) }]} />
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table fold"><thead><tr><th>Thời gian</th><th>Việc</th><th>Đối tượng</th><th>Chi tiết</th><th>Người làm</th></tr></thead>
      <tbody>{data?.rows.map((r) => <tr key={r.id}><td className="at-low">{fmtDateTime(r.at)}</td><td className="at-main">{r.action}</td><td className="at-sub">{r.target}</td><td className="desk muted">{r.detail}</td>
        <td className="at-end">{r.user_name}{r.approved_by && <div className="muted small">{r.approved_by} duyệt</div>}</td></tr>)}</tbody></table>
      {!data && !error && <Empty>Đang tải…</Empty>}{data && !data.rows.length && <Empty>Chưa có ghi nhận nào.</Empty>}</div>
    {data && data.count > data.rows.length && limit < 1000 && <p className="more"><button className="button" onClick={() => setLimit(limit + 200)}>Xem thêm</button></p>}</>;
}

export function Backups({ toast }: { toast: Toast }) {
  const { data, error, reload } = useApi(backups); const [busy, setBusy] = useState(false);
  async function now() { setBusy(true); try { await backUpNow(); reload(); toast('Đã sao lưu.'); } catch (e) { toast(message(e), 'error'); } finally { setBusy(false); } }
  return <section className="card"><h2>Sao lưu</h2><p className="muted">Máy chủ tự sao lưu mỗi ngày và kiểm tra bản sao đọc được. Nên tải một bản về máy khác mỗi tuần.</p>{error && <p className="form-error">{error}</p>}
    <ul className="feed">{data?.slice(0, 7).map((b) => <li key={b.name}><b>{fmtDateTime(b.at)}</b><a href={asset(backupFile(b.name))} download>Tải về</a><span className="muted">{backupSize(b.size)}</span></li>)}</ul>
    {data && !data.length && <Empty>Chưa có bản sao lưu nào.</Empty>}
    <button className="button" disabled={busy} onClick={now}>{busy ? 'Đang sao lưu…' : 'Sao lưu ngay'}</button></section>;
}

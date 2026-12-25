import type { PageProps } from '../../shared/ui';
import { useApi } from '../../shared/api';
import { fmtDate, fmtMoney, fmtQty } from '../../shared/format';
import { Link, navigate } from '../../shared/router';
import type { Flow } from '../../shared/types.gen';
import { Badge, Empty, PageHead, Stat } from '../../shared/ui';
import { overview } from './api';
import { DOC_TYPES, STATUS, statusTone } from './labels';

function FlowChart({ flows, offset }: { flows: Flow[]; offset: number }) {
  const days: { key: string; label: number; in: number; out: number }[] = [];
  for (let i = 29; i >= 0; i--) {
    const d = new Date(Date.now() + offset * 6e4 - i * 864e5); // the shop's calendar day, as the server counts it
    const key = d.toISOString().slice(0, 10);
    const row = flows.find((f) => f.day === key);
    days.push({ key, label: d.getUTCDate(), in: row?.in_value ?? 0, out: row?.out_value ?? 0 });
  }
  const max = Math.max(1, ...days.map((d) => Math.max(d.in, d.out)));
  const W = 600; const H = 180; const bw = W / days.length;
  return <figure className="chart">
    <svg preserveAspectRatio="none" viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Giá trị nhập và xuất 30 ngày gần nhất">
      {[0.25, 0.5, 0.75, 1].map((t) => <line key={t} x1="0" x2={W} y1={H - t * H} y2={H - t * H} className="grid" />)}
      {days.map((d, i) => <g key={d.key}>
        <rect x={i * bw + 2} width={bw / 2 - 2} y={H - (d.in / max) * H} height={(d.in / max) * H} className="bar-in" rx="1.5">
          <title>{`${d.key}: nhập ${fmtMoney(d.in)}`}</title></rect>
        <rect x={i * bw + bw / 2} width={bw / 2 - 2} y={H - (d.out / max) * H} height={(d.out / max) * H} className="bar-out" rx="1.5">
          <title>{`${d.key}: xuất ${fmtMoney(d.out)}`}</title></rect>
      </g>)}
    </svg>
    <div className="axis" aria-hidden="true">{days.filter((_, i) => i % 5 === 4).map((d) => <span key={d.key}>{d.key.slice(8)}/{d.key.slice(5, 7)}</span>)}</div>
    <figcaption><span className="key in" />Nhập hàng <span className="key out" />Xuất kho <span className="muted">cao nhất {fmtMoney(max)}</span></figcaption>
  </figure>;
}

export default function Overview({ config }: PageProps) {
  const { data, error } = useApi(overview);
  if (error) return <p className="form-error">{error}</p>;
  if (!data) return <p className="muted">Đang tải…</p>;
  return <>
    <PageHead title="Tổng quan" sub={config.brand.tagline} />
    <div className="stats">
      <Stat label="Giá trị tồn kho" value={fmtMoney(data.stock_value) + ' ' + config.currency.symbol} />
      <Stat label={'Mã ' + config.labels.itemShort + ' đang quản lý'} value={fmtQty(data.sku_total)} onClick={() => navigate('/ton-kho')} />
      <Stat label="Sắp hết hàng" value={data.sku_low} tone={data.sku_low ? 'warn' : ''} onClick={() => navigate('/ton-kho?filter=low')} />
      <Stat label="Hết hàng" value={data.sku_out} tone={data.sku_out ? 'danger' : ''} onClick={() => navigate('/ton-kho?filter=out')} />
      <Stat label={'Phải trả ' + config.labels.supplier.toLowerCase()} value={fmtMoney(data.payable) + ' ' + config.currency.symbol} onClick={() => navigate('/nha-cung-cap')} />
      <Stat label="Phiếu tạm chờ xử lý" value={data.drafts} tone={data.drafts ? 'warn' : ''} />
    </div>
    <div className="grid-2">
      <section className="card"><h2>Nhập và xuất 30 ngày</h2><FlowChart flows={data.flows} offset={config.utcOffsetMinutes} /></section>
      <section className="card"><h2>Cần nhập thêm</h2>
        {data.low.length ? <table className="table compact"><thead><tr><th>Hàng</th><th className="num">Tồn</th><th className="num">Định mức</th></tr></thead>
          <tbody>{data.low.map((r) => <tr key={r.id}><td><b>{r.code}</b> {r.name}</td>
            <td className={'num ' + (r.qty <= 0 ? 'text-danger' : 'text-warn')}>{fmtQty(r.qty)}</td><td className="num muted">{fmtQty(r.min_stock)}</td></tr>)}</tbody></table>
          : <Empty>Mọi mã hàng đều trên định mức.</Empty>}
        {data.low.length > 0 && <Link className="button" to={DOC_TYPES.receipt.path + '/moi'}>Tạo phiếu nhập</Link>}
      </section>
    </div>
    <div className="grid-2">
      <section className="card"><h2>Hoạt động gần đây</h2>
        <ul className="feed">{data.recent.map((d) => <li key={d.id}>
          <Link to={DOC_TYPES[d.type].path + '?open=' + d.id}><b>{d.number}</b> {DOC_TYPES[d.type].short}</Link>
          <span className="muted">{d.supplier_name ?? d.warehouse_name}{d.to_warehouse_name ? ' → ' + d.to_warehouse_name : ''} · {fmtDate(d.occurred_at)}</span>
          <Badge tone={statusTone[d.status]}>{STATUS[d.status]}</Badge>
        </li>)}</ul>
      </section>
      <section className="card"><h2>{config.labels.warehouse} và bán chạy</h2>
        <div className="wh-list">{data.warehouses.filter((w) => w.active).map((w) => <div key={w.id} className="wh">
          <b>{w.name}</b><span className="muted">{w.sku_count} mã có tồn</span><strong>{fmtMoney(w.stock_value)} {config.currency.symbol}</strong></div>)}</div>
        <h3>Xuất nhiều nhất 30 ngày</h3>
        <ol className="top">{data.top.map((t) => <li key={t.code}><span>{t.name}</span><b>{fmtQty(t.qty)} {t.unit}</b></li>)}</ol>
      </section>
    </div>
  </>;
}

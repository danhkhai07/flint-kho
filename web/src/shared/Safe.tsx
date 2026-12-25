// A page that breaks shows a message and a way out, never an empty window.
import { Component, type ReactNode } from 'react';

const BILLS = 'flint-pos:'; // bills left open at the counter are kept under this name
function dropBills() {
  try { for (const key of Object.keys(localStorage)) if (key.startsWith(BILLS)) localStorage.removeItem(key); } catch { /* storage is optional */ }
  window.location.reload();
}

export default class Safe extends Component<{ children: ReactNode }, { error: unknown }> {
  override state = { error: null };
  static getDerivedStateFromError(error: unknown) { return { error }; }
  override render() {
    if (!this.state.error) return this.props.children;
    return <div className="empty crash" role="alert"><p><b>Trang này gặp lỗi khi mở.</b></p>
      <div><button className="button primary" onClick={() => window.location.reload()}>Tải lại trang</button>{window.location.pathname.endsWith('/pos') ? <button className="button" onClick={dropBills}>Bỏ các phiếu đang mở và tải lại</button> : <a className="button" href="./">Về tổng quan</a>}</div></div>;
  }
}

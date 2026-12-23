// A page that breaks shows a message and a way out, never an empty window.
import React from 'react';

export default class Safe extends React.Component {
  state = { error: null };
  static getDerivedStateFromError(error) { return { error }; }
  render() {
    if (!this.state.error) return this.props.children;
    return <div className="empty crash" role="alert"><p><b>Trang này gặp lỗi khi mở.</b></p>
      <div><button className="button primary" onClick={() => window.location.reload()}>Tải lại trang</button><a className="button" href="./">Về tổng quan</a></div></div>;
  }
}

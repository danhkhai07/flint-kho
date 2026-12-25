import type { WebModule } from './page';
import { DocumentForm, DocumentList } from '../../domains/inventory/Documents';
import Items, { Stock } from '../../domains/inventory/Items';
import { DOC_TYPES } from '../../domains/inventory/labels';
import Overview from '../../domains/inventory/Overview';
import Warehouses from '../../domains/inventory/Warehouses';
import Suppliers from '../../domains/purchasing/Suppliers';
import { Icon } from '../../shared/icons';
import { Link } from '../../shared/router';
import { can } from '../../shared/session';
import type { DocumentType } from '../../shared/types.gen';
import { Audit, Users } from './Accounts';
import Settings from './Settings';

const open = (needs: string, path: string, label: string): [string, string][] => can(needs) ? [[path, label]] : [];
/** Flint Kho: pages of the inventory and purchasing domains put together as one product. */
export const kho: WebModule = {
  nav: (config) => [
    { group: '', links: [['/', 'Tổng quan']] },
    { group: config.labels.item, links: [['/ton-kho', 'Tồn kho'], ['/hang-hoa', 'Danh mục ' + config.labels.item.toLowerCase()]] },
    { group: 'Giao dịch', links: Object.values(DOC_TYPES).map((t) => [t.path, t.short]) },
    { group: 'Đối tác & thiết lập', links: [['/nha-cung-cap', config.labels.supplier], ['/kho', 'Danh sách ' + config.labels.warehouse.toLowerCase()], ...open('settings', '/cau-hinh', 'Cấu hình'),
      ...(config.user ? [...open('users', '/tai-khoan', 'Tài khoản'), ...open('settings', '/nhat-ky', 'Nhật ký')] : [])] },
  ],
  quick: <>
    <Link className="button primary compact" to="/nhap-hang/moi"><Icon name="plus" size={15} />Nhập hàng</Link>
    <Link className="button compact on-dark" to="/xuat-kho/moi"><Icon name="plus" size={15} />Xuất kho</Link>
  </>,
  route(path, props) {
    switch (path) {
      case '/': return <Overview {...props} />;
      case '/ton-kho': return <Stock {...props} />;
      case '/hang-hoa': return <Items {...props} />;
      case '/nha-cung-cap': return <Suppliers {...props} />;
      case '/kho': return <Warehouses {...props} />;
      case '/cau-hinh': return <Settings {...props} />;
      case '/tai-khoan': return props.config.user && <Users {...props} />;
      case '/nhat-ky': return props.config.user && <Audit />;
    }
    for (const [type, t] of Object.entries(DOC_TYPES) as [DocumentType, (typeof DOC_TYPES)[DocumentType]][]) {
      if (path === t.path) return <DocumentList key={type} type={type} {...props} />;
      if (path === t.path + '/moi') return <DocumentForm key={type + 'new'} type={type} {...props} />;
      const id = new RegExp('^' + t.path + '/([\\w-]+)/sua$').exec(path)?.[1];
      if (id) return <DocumentForm key={id} type={type} id={id} {...props} />;
    }
    return null;
  },
};

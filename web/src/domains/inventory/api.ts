import { api, save, withParams, type Query } from '../../shared/api';
import type { DocumentInput, DocumentRow, DocumentView, DoneReply, IDReply, ItemDetail, ItemInput, ItemView, Overview, DocumentView as DocumentViewData, ItemDetail as ItemDetailData, StockRow, WarehouseInput, WarehouseView } from '../../shared/types.gen';

export const overview: Query<Overview> = '/api/overview';
export const warehouses: Query<WarehouseView[]> = '/api/warehouses';
export const categories: Query<string[]> = '/api/categories';
export const items: Query<ItemView[]> = '/api/items';
export const item = (id: string): Query<ItemDetail> => '/api/items/' + id;
export interface StockFilter { warehouse?: string; category?: string; filter?: string }
export const stock = (f: StockFilter) => withParams<StockRow[]>('/api/stock', { ...f });
export const stockCsv = (f: StockFilter) => withParams<string>('/api/stock.csv', { ...f });
export interface DocumentFilter { type?: string; status?: string; warehouse?: string; supplier?: string; reason?: string; from?: string; to?: string; q?: string }
export const documents = (f: DocumentFilter) => withParams<DocumentRow[]>('/api/documents', { ...f });
export const documentView = (id: string): Query<DocumentView> => '/api/documents/' + id;

export const saveWarehouse = (id: string | undefined, data: WarehouseInput) => save<IDReply>('/api/warehouses', id, data);
export const saveItem = (id: string | undefined, data: ItemInput) => save<IDReply>('/api/items', id, data);
export const saveDocument = (id: string | undefined, data: DocumentInput) => save<DocumentView>('/api/documents', id, data);
export const completeDocument = (id: string) => api<DocumentView>(`/api/documents/${id}/complete`, 'POST');
export const cancelDocument = (id: string) => api<DocumentView>(`/api/documents/${id}/cancel`, 'POST');
export const deleteDocument = (id: string) => api<DoneReply>('/api/documents/' + id, 'DELETE');

// Asked by products that also sell: an entry may come from a customer's return, a paper may belong to an order.
export const itemWithReturns = (id: string): Query<ItemDetailData> => '/api/items/' + id;
export const documentWithOrder = (id: string): Query<DocumentViewData> => '/api/documents/' + id;
export const saveItemPicture = (id: string, data: string) => api<DoneReply>(`/api/items/${id}/image`, 'PUT', { data });

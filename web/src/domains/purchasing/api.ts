import { api, save, type Query } from '../../shared/api';
import type { DoneReply, IDReply, PaymentInput, SupplierDetail, SupplierInput, SupplierView } from '../../shared/types.gen';

export const suppliers: Query<SupplierView[]> = '/api/suppliers';
export const supplier = (id: string): Query<SupplierDetail> => '/api/suppliers/' + id;
export const saveSupplier = (id: string | undefined, data: SupplierInput) => save<IDReply>('/api/suppliers', id, data);
export const paySupplier = (id: string, data: PaymentInput) => api<DoneReply>(`/api/suppliers/${id}/payments`, 'POST', data);
export const cancelPayment = (id: string, payment: string) => api<DoneReply>(`/api/suppliers/${id}/payments/${payment}/cancel`, 'POST');

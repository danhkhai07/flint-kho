import { api, save, withParams, type Query } from '../../shared/api';
import type { App, AuditView, BackupCopy, DoneReply, IDReply, RolesInput, SetupInput, UserInput, UsersView } from '../../shared/types.gen';

/** What the owner calls the business. */
export const place = (config: App) => config.modules.includes('gara') ? 'gara' : 'cửa hàng';

export const people: Query<UsersView> = '/api/users';
export const savePerson = (id: string | undefined, data: UserInput) => save<IDReply>('/api/users', id, data);
export const saveRoles = (data: RolesInput) => api<DoneReply>('/api/roles', 'PUT', data);
export const audit = (params: Record<string, string | number | undefined>) => withParams<AuditView>('/api/audit', params);

export const login = (data: { username?: string; password: string }) => api<DoneReply>('/api/login', 'POST', data);
export const logout = () => api<DoneReply>('/api/logout', 'POST', {});
export const setup = (data: SetupInput) => api<DoneReply>('/api/setup', 'POST', data);
export const changePassword = (data: { current: string; password: string }) => api<DoneReply>('/api/me/password', 'POST', data);
/** What a form with plain text fields holds. */
export const typed = <K extends string>(form: HTMLFormElement) => Object.fromEntries(new FormData(form)) as Record<K, string>;

export const appConfig: Query<App> = '/api/config';
export const saveSettings = (changes: Partial<App>) => api<DoneReply>('/api/settings', 'PUT', changes);
export const resetDemo = () => api<DoneReply>('/api/demo/reset', 'POST', {});
export const backups: Query<BackupCopy[]> = '/api/backups';
export const backUpNow = () => api<BackupCopy>('/api/backups', 'POST', {});
export const backupFile = (name: string) => '/api/backups/' + name;

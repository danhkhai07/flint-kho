import { demoRole } from './session';
import { BASE } from './site';

// How a request reaches the Go program. src/demo/transport.ts is the other version, for the demo without a server.
export interface Reply { status: number; body: unknown }

/** key: a request sent twice with the same key counts once. Status 0 means the server was out of reach. */
export async function send(path: string, method: string, data: unknown, key: string): Promise<Reply> {
  let res: Response;
  try {
    res = await fetch(BASE + path, { method, headers: { 'X-Demo-Role': demoRole(), ...(data !== undefined && { 'Content-Type': 'application/json' }), ...(key && { 'Idempotency-Key': key }) }, ...(data !== undefined && { body: JSON.stringify(data) }) });
  } catch {
    return { status: 0, body: { error: method === 'GET' ? 'Mất kết nối tới máy chủ, kiểm tra mạng rồi thử lại.' : 'Mất kết nối tới máy chủ. Kiểm tra mạng rồi bấm lại, dữ liệu không bị lưu hai lần.' } };
  }
  const isJson = res.headers.get('content-type')?.includes('json');
  return { status: res.status, body: isJson ? await res.json().catch(() => ({})) : await res.text() };
}

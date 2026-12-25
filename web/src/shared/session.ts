import type { Person } from './types.gen';

const ROLE = 'flint-role';
const memo = <T>(fn: () => T): T | null => { try { return fn(); } catch { return null; } }; // storage is optional
/** The role a visitor of the demo plays. */
export const demoRole = () => memo(() => localStorage.getItem(ROLE)) ?? 'owner';
export const setDemoRole = (role: string) => { memo(() => localStorage.setItem(ROLE, role)); window.location.reload(); };

// What the signed-in person may do. The server decides again on every request; this only hides what would be refused.
let me: Pick<Person, 'role' | 'can'> = { role: 'owner', can: [] };
export const setMe = (person: Person | null) => { me = person ?? { role: 'owner', can: [] }; };
/** 'sell|money' asks for one of them, 'sell&money' for both, nothing is open to everybody. */
export const can = (rule: string) => me.role === 'owner' || !rule || rule.split('|').some((part) => part.split('&').every((p) => me.can.includes(p)));

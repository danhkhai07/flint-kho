// 20px stroke icons
const PATHS = { menu: 'M3 5.5h14M3 10h14M3 14.5h14', close: 'M5 5l10 10M15 5L5 15', plus: 'M10 4v12M4 10h12' };
export const Icon = ({ name, size = 18 }: { name: keyof typeof PATHS; size?: number }) => <svg className="icon" width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true"><path d={PATHS[name]} /></svg>;

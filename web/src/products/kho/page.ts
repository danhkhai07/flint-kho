import type { ReactNode } from 'react';
import type { App } from '../../shared/types.gen';
import type { PageProps } from '../../shared/ui';

/** What a module adds to the app: its part of the menu, its pages and its shortcuts in the top bar. */
export interface WebModule {
  nav: (config: App) => { group: string; links: [path: string, label: string][] }[];
  route: (path: string, props: PageProps & { reloadConfig: () => Promise<void> }) => ReactNode | null;
  quick?: ReactNode;
}

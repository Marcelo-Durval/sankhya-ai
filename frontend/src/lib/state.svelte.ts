/**
 * Estado global (Svelte 5 runes): usuário autenticado, toasts, identidade da
 * empresa (nome/logo) e um contador de "carregando" global. O tema vive em
 * src/lib/theme.svelte.ts.
 */
import type { ConfiguracaoApp } from './services/configEmpresa';

export type Toast = {
	id: string;
	message: string;
	type: 'success' | 'error' | 'warning' | 'info';
};

type AppState = {
	usuario: Record<string, any> | null;
	sidebarOpen: boolean;
	loading: boolean;
	loadingText: string;
	toasts: Toast[];
	/** Identidade da empresa (nome/logo/dados fiscais) — ver src/lib/services/configEmpresa.ts. */
	configEmpresa: ConfiguracaoApp | null;
};

export const appState = $state<AppState>({
	usuario: null,
	sidebarOpen: false,
	loading: false,
	loadingText: 'Carregando...',
	toasts: [],
	configEmpresa: null
});

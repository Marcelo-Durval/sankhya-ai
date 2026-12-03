import { appState, type Toast } from '$lib/state.svelte';

function gerarId(prefixo = 'toast'): string {
	if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
		return crypto.randomUUID();
	}
	return `${prefixo}_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

/** Exibe uma notificação (host visual em src/lib/components/Toasts.svelte). */
export function toast(message: string, type: Toast['type'] = 'info', duration = 4000): string {
	const id = gerarId();
	appState.toasts.push({ id, message, type });

	if (duration > 0) {
		setTimeout(() => {
			appState.toasts = appState.toasts.filter((t) => t.id !== id);
		}, duration);
	}

	return id;
}

export function hideToast(id: string): void {
	appState.toasts = appState.toasts.filter((t) => t.id !== id);
}

export function showLoading(message = 'Carregando...'): void {
	appState.loading = true;
	appState.loadingText = message;
}

export function hideLoading(): void {
	appState.loading = false;
	appState.loadingText = '';
}

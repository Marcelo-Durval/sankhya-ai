import PocketBase from 'pocketbase';

/**
 * Resolução da URL do PocketBase, em ordem de prioridade:
 * 1. window.__APP_CONFIG__ injetado em runtime (útil em builds únicos
 *    implantados em múltiplos ambientes, ex.: Docker).
 * 3. import.meta.env.VITE_POCKETBASE_URL (fallback legado, útil em builds
 *    puramente estáticas).
 * 4. Mesma origem ('/'), caso o PocketBase esteja atrás do mesmo proxy
 *    reverso da aplicação.
 */
function limparUrl(valor: unknown): string {
	const texto = String(valor || '').trim();
	if (!texto || texto === 'undefined' || texto === 'null') return '';
	return texto.replace(/\/$/, '');
}

function obterUrlPocketBase(): string {
	if (typeof window !== 'undefined') {
		const runtimeUrl = limparUrl((window as any).__APP_CONFIG__?.PUBLIC_POCKETBASE_URL);
		if (runtimeUrl) return runtimeUrl;
	}

	const viteUrl = limparUrl((import.meta as any).env?.VITE_POCKETBASE_URL);
	if (viteUrl) return viteUrl;

	return '/';
}

export const PB_URL = obterUrlPocketBase();

export const pb = new PocketBase(PB_URL);
pb.autoCancellation(false);

/**
 * Chave usada para avisar a tela de login que a sessão caiu sozinha (token
 * expirado/rejeitado pelo servidor), e não que a pessoa saiu por vontade
 * própria — ver src/routes/login/+page.svelte.
 */
export const SESSAO_EXPIRADA_KEY = 'app:sessao-expirada';

/**
 * Encerra a sessão marcando que foi "queda" (não logout manual) e limpa o
 * authStore. O layout do grupo (app) reage à limpeza via pb.authStore.onChange
 * redirecionando para /login; a tela de login lê SESSAO_EXPIRADA_KEY para
 * mostrar um aviso em vez de deixar a pessoa achando que digitou a senha errada.
 */
export function encerrarSessaoExpirada(): void {
	try {
		sessionStorage.setItem(SESSAO_EXPIRADA_KEY, '1');
	} catch {
		// sessionStorage indisponível (ex.: modo privado) — não impede o logout em si
	}
	pb.authStore.clear();
}

// Qualquer requisição que volte com 401 significa que o token não é mais
// válido (expirado, revogado etc.), mesmo que a checagem local
// (pb.authStore.isValid) ainda não tivesse percebido isso. Sem esse gancho,
// cada tela mostraria só seu próprio erro genérico de carregamento e os
// dados simplesmente "sumiriam" da tela.
pb.afterSend = function (response, data) {
	if (response.status === 401 && (pb.authStore.token || pb.authStore.record)) {
		encerrarSessaoExpirada();
	}
	return data;
};

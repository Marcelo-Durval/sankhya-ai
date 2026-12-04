import { pb } from '$lib/pocketbase';
import { appState } from '$lib/state.svelte';

/**
 * Identidade da empresa (nome e logo, coleção `configuracoes`, registro único) e o ambiente
 * (Sankhya real ou simulado), mostrados no menu e na barra superior.
 */
export type ConfiguracaoApp = {
	id: string;
	nome: string;
	logoUrl: string | null;
	ambiente: 'sankhya' | 'simulado' | '';
	/** modo de operação: sem gravação = SOMENTE LEITURA (padrão) */
	modo: { gravacao: boolean; operacoes: Record<string, boolean> };
};

export async function carregarConfiguracaoNoEstado(): Promise<void> {
	if (!pb.authStore.isValid) return;
	try {
		const [lista, status] = await Promise.all([
			pb.collection('configuracoes').getList(1, 1, {
				fields: 'id,collectionId,collectionName,nome_empresa,logo'
			}),
			pb.send('/api/sankhya/status', {}).catch(() => null)
		]);
		const r = lista.items[0];
		appState.configEmpresa = r
			? {
					id: r.id,
					nome: r.nome_empresa || '',
					logoUrl: r.logo ? pb.files.getURL(r, r.logo) : null,
					ambiente: (status?.ambiente as ConfiguracaoApp['ambiente']) ?? '',
					modo: status?.modo ?? { gravacao: false, operacoes: {} }
				}
			: null;
	} catch {
		appState.configEmpresa = null;
	}
}

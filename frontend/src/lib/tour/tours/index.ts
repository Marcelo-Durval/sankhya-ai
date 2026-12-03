import type { Tour } from '../tour.svelte';

export const tourGeral: Tour = {
	id: 'sankhyaia-primeiros-passos-v1',
	passos: [
		{
			alvo: 'nav-home',
			titulo: 'Orçamentos com IA',
			texto:
				'Cole o texto ou envie o PDF/foto do orçamento. A IA acha os códigos dos produtos no Sankhya e, se você pedir, já cria a solicitação de compra pendente de liberação.'
		},
		{
			alvo: 'nav-produtos',
			titulo: 'Buscar produtos',
			texto: 'Procure no cadastro do Sankhya por descrição, código ou referência do fornecedor.'
		},
		{
			alvo: 'nav-conectar',
			titulo: 'Conectar ao Claude',
			texto:
				'Gere uma chave e ligue o Claude (ou outra ferramenta) direto nas funções desta aplicação, por MCP ou API.'
		}
	]
};

export function tourParaPapel(_papel: string): Tour | null {
	return tourGeral;
}

export function tourParaRota(_pathname: string, _papel: string): Tour | null {
	return null;
}

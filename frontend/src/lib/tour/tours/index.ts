import type { Tour } from '../tour.svelte';

export const tourGeral: Tour = {
	id: 'sankhyaia-primeiros-passos-v1',
	passos: [
		{
			alvo: 'nav-home',
			titulo: 'Converse com a IA',
			texto:
				'Peça em linguagem normal (ou mande a foto/PDF de um orçamento): a IA consulta cadastro, estoque, pedidos e solicitações no Sankhya e lança requisições ou solicitações depois que você confirmar.'
		},
		{
			alvo: 'nav-produtos',
			titulo: 'Produtos e estoque',
			texto:
				'Procure o material no cadastro, veja o estoque e os pedidos em andamento, requisite ao almoxarifado, solicite a compra ou cadastre o produto que não existir.'
		},
		{
			alvo: 'nav-compras',
			titulo: 'Compras',
			texto:
				'Consulte pedidos e solicitações de compra do Sankhya, com os itens e o que já foi entregue.'
		},
		{
			alvo: 'modo',
			titulo: 'Modo de operação',
			texto:
				'“Somente leitura”: nada é gravado no Sankhya. O administrador libera a gravação em Configurações, com aviso.'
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

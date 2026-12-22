import { pb } from '$lib/pocketbase';

export type Bloco = {
	tipo: 'texto' | 'arquivo' | 'ferramenta' | 'resultado';
	texto?: string;
	arquivo?: string;
	mime?: string;
	id?: string;
	nome?: string;
	entrada?: Record<string, unknown>;
	conteudo?: string;
	erro?: boolean;
};
export type Mensagem = { papel: 'usuario' | 'assistente'; blocos: Bloco[]; quando: string };
export type Pendente = { acoes: Bloco[]; resultados: Bloco[] };
export type Conversa = {
	id: string;
	collectionId: string;
	collectionName: string;
	titulo: string;
	status: 'pronto' | 'processando' | 'aguardando' | 'erro';
	erro?: string;
	mensagens?: Mensagem[] | null;
	pendente?: Pendente | null;
	ambiente?: string;
	updated: string;
};
export type Evento = {
	tipo: 'inicio' | 'texto' | 'ferramenta' | 'resultado' | 'confirmar' | 'fim' | 'erro';
	conversa?: string;
	texto?: string;
	id?: string;
	nome?: string;
	entrada?: Record<string, unknown>;
	erro?: boolean;
	resumo?: string;
	mensagem?: string;
	pendente?: Pendente;
	status?: string;
};

/** O que cada ferramenta está fazendo, em linguagem de gente. */
export function rotuloFerramenta(nome = '', entrada: Record<string, unknown> = {}): string {
	const e = entrada as Record<string, unknown>;
	const cods = (v: unknown) => (Array.isArray(v) ? v.join(', ') : String(v ?? ''));
	const itens = (v: unknown) => (Array.isArray(v) ? `${v.length} item(ns)` : '');
	switch (nome) {
		case 'buscar_produtos':
			return `Procurando produtos: “${e.termo ?? ''}”`;
		case 'obter_produto':
			return `Lendo o produto ${e.codprod ?? ''}`;
		case 'buscar_parceiros':
			return `Procurando parceiro: “${e.termo ?? ''}”`;
		case 'consultar_estoque':
			return `Consultando estoque de ${cods(e.codprods)}`;
		case 'listar_locais_estoque':
			return 'Consultando locais de estoque' + (e.termo ? `: “${e.termo}”` : '');
		case 'estoque_do_local':
			return `Consultando o estoque do local ${e.local ?? ''}` + (e.termo ? ` (“${e.termo}”)` : '');
		case 'ficha_produto':
			return `Montando a ficha do produto ${e.codprod ?? ''}`;
		case 'historico_compras':
			return `Consultando as compras do produto ${e.codprod ?? ''}`;
		case 'consumo_produto':
			return `Calculando o consumo do produto ${e.codprod ?? ''}`;
		case 'itens_a_receber':
			return (
				'Consultando o que está a receber' +
				(e.codprod ? ` do produto ${e.codprod}` : '') +
				(e.codparc ? ` do fornecedor ${e.codparc}` : '')
			);
		case 'estoque_abaixo_minimo':
			return `Procurando itens abaixo do mínimo no local ${e.local ?? ''}`;
		case 'consultar_cadastro':
			return (
				`Consultando cadastro (${String(e.tipo ?? '').replace('_', ' ')})` +
				(e.termo ? `: “${e.termo}”` : '')
			);
		case 'listar_pedidos_compra':
			return 'Consultando pedidos de compra' + (e.codprod ? ` do produto ${e.codprod}` : '');
		case 'listar_solicitacoes_compra':
			return 'Consultando solicitações de compra' + (e.codprod ? ` do produto ${e.codprod}` : '');
		case 'listar_requisicoes':
			return 'Consultando requisições' + (e.codprod ? ` do produto ${e.codprod}` : '');
		case 'consultar_nota':
			return `Abrindo a nota ${e.nunota ?? ''}`;
		case 'consultar_sql':
			return 'Consultando o banco do Sankhya';
		case 'criar_solicitacao_compra':
			return `Solicitação de compra (${itens(e.itens)})`;
		case 'requisitar_material':
			return `Requisição ao almoxarifado (${itens(e.itens)})`;
		case 'cadastrar_produto':
			return `Cadastro do produto “${e.descricao ?? ''}”`;
	}
	return nome;
}

export const TITULO_ACAO: Record<string, string> = {
	criar_solicitacao_compra: 'Criar solicitação de compra',
	requisitar_material: 'Requisitar ao almoxarifado',
	cadastrar_produto: 'Cadastrar produto'
};

/** Envia uma mensagem e lê o stream de eventos (text/event-stream). */
export async function enviarChat(
	dados: { conversa?: string; texto?: string; arquivo?: File | null; confirmar?: 'sim' | 'nao' },
	onEvento: (e: Evento) => void
): Promise<void> {
	const fd = new FormData();
	if (dados.conversa) fd.append('conversa', dados.conversa);
	if (dados.texto) fd.append('texto', dados.texto);
	if (dados.arquivo) fd.append('arquivo', dados.arquivo);
	if (dados.confirmar) fd.append('confirmar', dados.confirmar);
	const resp = await fetch(pb.buildURL('/api/sankhya/chat'), {
		method: 'POST',
		headers: { Authorization: pb.authStore.token },
		body: fd
	});
	if (!resp.ok || !resp.body) {
		let msg = `Erro ${resp.status}`;
		try {
			msg = (await resp.json()).message || msg;
		} catch {
			/* corpo não-JSON */
		}
		throw new Error(msg);
	}
	const leitor = resp.body.pipeThrough(new TextDecoderStream()).getReader();
	let buf = '';
	for (;;) {
		const { value, done } = await leitor.read();
		if (done) break;
		buf += value;
		let i;
		while ((i = buf.indexOf('\n\n')) >= 0) {
			const bloco = buf.slice(0, i);
			buf = buf.slice(i + 2);
			for (const linha of bloco.split('\n')) {
				if (linha.startsWith('data: ')) {
					try {
						onEvento(JSON.parse(linha.slice(6)));
					} catch {
						/* evento quebrado: ignora */
					}
				}
			}
		}
	}
}

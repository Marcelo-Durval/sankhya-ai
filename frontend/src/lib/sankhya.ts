import { pb } from '$lib/pocketbase';
import { appState } from '$lib/state.svelte';

/** Operações de gravação no Sankhya (chaves de configuracoes.modo.operacoes). */
export const OPERACOES = [
	[
		'solicitacao_compra',
		'Criar solicitação de compra',
		'Nota pela TOP da solicitação, pendente de liberação.'
	],
	[
		'requisicao_material',
		'Requisitar material ao almoxarifado',
		'Nota pela TOP de requisição, pendente de atendimento.'
	],
	['cadastro_produto', 'Cadastrar produto', 'Inclui um produto novo no cadastro do Sankhya.']
] as const;
export type Operacao = (typeof OPERACOES)[number][0];

/** A instância permite a operação E o papel do usuário pode gravar (a API confere de novo). */
export function podeGravar(op: Operacao): boolean {
	const modo = appState.configEmpresa?.modo;
	const papel = (appState.usuario?.papel as string) ?? '';
	if (!modo?.gravacao || papel === 'leitor') return false;
	return modo.operacoes?.[op] !== false;
}

export type Nota = Record<string, string | number | null> & {
	NUNOTA: string;
	itens?: Record<string, string | number | null>[];
};

export const STATUS_NOTA: Record<string, string> = { A: 'Em aberto', L: 'Liberada', P: 'Pendente' };

/** Data/valor do Sankhya ("05/11/2026 00:00:00" → "05/11/2026"). */
export function dataSankhya(v: unknown): string {
	return String(v ?? '').split(' ')[0] || '—';
}

/** Item identificado pela IA (bloco JSON final da resposta). */
export type ItemIA = {
	item_orcamento?: string;
	quantidade?: number | null;
	unidade?: string | null;
	valor_unitario?: number | null;
	codprod?: number | null;
	descricao_sankhya?: string | null;
	codvol?: string | null;
	confianca?: 'alta' | 'media' | 'baixa' | 'nao_encontrado' | string;
	alternativas?: { codprod: number; descricao: string }[];
	observacao?: string;
};

export type Orcamento = {
	id: string;
	collectionId: string;
	collectionName: string;
	usuario?: string;
	origem?: string;
	titulo: string;
	modo: 'buscar' | 'criar';
	texto?: string;
	instrucoes?: string;
	arquivo?: string;
	status: 'processando' | 'concluido' | 'erro';
	ambiente?: 'simulado' | 'sankhya' | '';
	resposta?: string;
	itens?: ItemIA[] | null;
	solicitacoes?: { nunota?: string; itens?: number; situacao?: string }[] | null;
	uso?: Record<string, number> | null;
	erro?: string;
	created: string;
	expand?: { usuario?: { nome?: string; username?: string } };
};

export type Produto = Record<string, string | number | null>;

export type ItemCarrinho = {
	produto: Produto;
	quantidade: number;
	observacao: string;
	disponivel?: number;
};

export const CONFIANCA: Record<string, [string, string]> = {
	alta: ['Alta', 'teal'],
	media: ['Conferir', 'yellow'],
	baixa: ['Baixa', 'red'],
	nao_encontrado: ['Não encontrado', 'muted']
};

export async function executar<T = unknown>(nome: string, args: Record<string, unknown>) {
	const r = await pb.send<{ ok: boolean; ambiente: string; resultado: T }>(
		`/api/sankhya/ferramentas/${nome}`,
		{ method: 'POST', body: args }
	);
	return r;
}

export function moeda(v?: number | null): string {
	if (v === null || v === undefined || Number.isNaN(Number(v))) return '—';
	return Number(v).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' });
}

export function numero(v?: number | null): string {
	if (v === null || v === undefined) return '—';
	return Number(v).toLocaleString('pt-BR', { maximumFractionDigits: 4 });
}

/** CSV (;) para abrir no Excel, com BOM para acentos. */
export function baixarCsv(nome: string, linhas: (string | number | null | undefined)[][]) {
	const esc = (v: unknown) => {
		const s = v === null || v === undefined ? '' : String(v);
		return /[;"\n\r]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
	};
	const csv = '﻿' + linhas.map((l) => l.map(esc).join(';')).join('\r\n');
	const a = document.createElement('a');
	a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }));
	a.download = nome;
	a.click();
	setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

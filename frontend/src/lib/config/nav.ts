import { PAPEIS } from './app';

/**
 * Itens do menu (Sidebar no desktop, barra inferior + "Mais" no mobile). `roles` vazio = qualquer
 * papel; `mobile: false` tira o item da barra inferior (continua no painel "Mais").
 */
export type Grupo = 'principal' | 'sankhya' | 'sistema';

export type NavItem = {
	href: string;
	label: string;
	icon: string;
	roles?: string[];
	mobile?: boolean;
	/** false: fica fora do menu lateral (vai no menu do usuário), mas continua no "Mais" do celular */
	sidebar?: boolean;
	rotulos?: Record<string, string>;
	/** rótulo da barra inferior do celular, quando o normal não cabe */
	curto?: string;
	grupo?: Grupo;
};

const { ADMIN } = PAPEIS;

export const ROTULOS_GRUPO: Record<Grupo, string> = {
	principal: '',
	sankhya: 'Sankhya',
	sistema: 'Sistema'
};

export const navItems: NavItem[] = [
	{
		href: '/',
		label: 'Orçamentos com IA',
		curto: 'Orçamentos',
		icon: 'sparkles',
		grupo: 'principal'
	},
	{
		href: '/produtos',
		label: 'Produtos e estoque',
		curto: 'Produtos',
		icon: 'boxes',
		grupo: 'sankhya'
	},
	{
		href: '/compras',
		label: 'Compras',
		icon: 'truck',
		grupo: 'sankhya'
	},
	{
		href: '/requisicoes',
		label: 'Requisições',
		icon: 'package',
		grupo: 'sankhya',
		mobile: false
	},
	{
		href: '/conectar',
		label: 'Conectar ao Claude',
		curto: 'Conectar',
		icon: 'plug',
		grupo: 'sankhya'
	},
	{
		href: '/historico',
		label: 'Histórico',
		icon: 'history',
		roles: [ADMIN],
		grupo: 'sistema',
		mobile: false
	},
	{
		href: '/configuracoes',
		label: 'Configurações',
		icon: 'settings',
		roles: [ADMIN],
		mobile: false,
		grupo: 'sistema'
	},
	{
		href: '/aparencia',
		label: 'Aparência',
		icon: 'palette',
		mobile: false,
		sidebar: false,
		grupo: 'sistema'
	}
];

export function rotuloNav(item: NavItem, papel: string): string {
	return item.rotulos?.[papel] ?? item.label;
}

function casa(href: string, pathname: string): boolean {
	// os orçamentos abertos (/orcamentos/abc) pertencem à tela inicial
	if (href === '/') return pathname === '/' || pathname.startsWith('/orcamentos/');
	return pathname === href || pathname.startsWith(href + '/');
}

/** `/notas/abc` marca "Notas fiscais"; vale o item mais específico (`/compras/entradas` não marca "Compras"). */
export function navAtivo(href: string, pathname: string): boolean {
	if (!casa(href, pathname)) return false;
	return !navItems.some((i) => i.href.length > href.length && casa(i.href, pathname));
}

/** Item do menu da rota atual (o mais específico). */
export function itemDaRota(pathname: string): NavItem | undefined {
	return navItems
		.filter((i) => casa(i.href, pathname))
		.sort((a, b) => b.href.length - a.href.length)[0];
}

/**
 * Quem pode abrir cada rota (prefixo mais específico vence). É só a guarda de INTERFACE; os dados
 * são protegidos pelas regras das coleções no backend. Mantenha em sincronia com `navItems`.
 */
const REGRAS: [string, string[]][] = [
	['/configuracoes', [ADMIN]],
	['/historico', [ADMIN]]
];

export function rotaPermitida(pathname: string, papel: string): boolean {
	const regra = REGRAS.filter(([p]) => pathname === p || pathname.startsWith(p + '/')).sort(
		(a, b) => b[0].length - a[0].length
	)[0];
	return regra ? regra[1].includes(papel) : true;
}

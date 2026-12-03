/**
 * PONTO CENTRAL DE CUSTOMIZAÇÃO: nome do produto, papéis e a rota inicial de cada papel após o
 * login. Sidebar, guardas de rota e login leem daqui.
 *
 * Os valores de PAPEIS precisam bater com as opções do campo `papel` da collection `users`
 * (backend/migrations/1800000100_users.go).
 */
export const PAPEIS = {
	ADMIN: 'admin',
	OPERADOR: 'operador',
	LEITOR: 'leitor'
} as const;

export type Papel = (typeof PAPEIS)[keyof typeof PAPEIS] | (string & {});

export const appConfig = {
	nome: 'Sankhya IA',
	sigla: 'SI',
	descricao: 'Orçamentos com IA: códigos de produto e solicitações de compra no Sankhya',

	rotaInicialPorPapel: { default: '/' } as Record<string, string>
};

export function rotaInicialParaPapel(papel: string | null | undefined): string {
	const chave = String(papel || '')
		.trim()
		.toLowerCase();
	return appConfig.rotaInicialPorPapel[chave] || appConfig.rotaInicialPorPapel.default || '/';
}

export const rotuloPerfil: Record<string, string> = {
	[PAPEIS.ADMIN]: 'Administrador',
	[PAPEIS.OPERADOR]: 'Operador',
	[PAPEIS.LEITOR]: 'Leitor'
};

/** Quem pode criar solicitações no Sankhya (o backend aplica a mesma regra). */
export function podeEscrever(papel: string | null | undefined): boolean {
	return !!papel && papel !== PAPEIS.LEITOR;
}

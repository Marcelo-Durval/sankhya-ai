/** Mensagem legível a partir de um erro do SDK do PocketBase (ou qualquer erro). */
export function erroMsg(e: unknown, padrao = 'Algo deu errado. Tente novamente.'): string {
	const err = e as {
		status?: number;
		response?: { message?: string; data?: Record<string, { message?: string }> };
		message?: string;
	} | null;
	const campos = err?.response?.data;
	if (campos && typeof campos === 'object') {
		const primeiro = Object.values(campos)[0];
		if (primeiro?.message) return primeiro.message;
	}
	if (err?.status === 0) return 'Sem conexão com o servidor.';
	return err?.response?.message || err?.message || padrao;
}

export function iniciais(nome?: string | null): string {
	const p = String(nome ?? '')
		.trim()
		.split(/\s+/)
		.filter(Boolean);
	if (!p.length) return '?';
	return (p[0][0] + (p.length > 1 ? p[p.length - 1][0] : '')).toUpperCase();
}

/** "2026-10-07 12:00:00.000Z" (formato do PocketBase) → Date, ou null. */
export function paraData(v?: string | null): Date | null {
	if (!v) return null;
	const d = new Date(v.replace(' ', 'T'));
	return isNaN(d.getTime()) ? null : d;
}

export function formatarData(v?: string | null): string {
	const d = paraData(v);
	return d ? d.toLocaleDateString('pt-BR', { day: '2-digit', month: 'short' }) : '';
}

export function formatarDataHora(v?: string | null): string {
	const d = paraData(v);
	return d
		? d.toLocaleString('pt-BR', {
				day: '2-digit',
				month: 'short',
				hour: '2-digit',
				minute: '2-digit'
			})
		: '';
}

/** Prazo vencido (antes de hoje) — a comparação é por dia. */
export function prazoAtrasado(v?: string | null): boolean {
	const d = paraData(v);
	if (!d) return false;
	const hoje = new Date();
	hoje.setHours(0, 0, 0, 0);
	return d.getTime() < hoje.getTime();
}

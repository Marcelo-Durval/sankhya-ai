// Estado do tour guiado. Sem imports do SvelteKit ($app/*) de propósito: este
// módulo (e os componentes ao lado) foram desenhados pra dar pra copiar pra
// qualquer app Svelte 5, não só os que usam SvelteKit (ver README).

export type PassoTour = {
	/** casa com um elemento marcado data-tour="<alvo>" na página atual */
	alvo: string;
	titulo: string;
	texto: string;
	/** lado preferido do balão; se não couber, o overlay escolhe outro sozinho */
	posicao?: 'top' | 'bottom' | 'left' | 'right' | 'auto';
	/**
	 * data-tour de um elemento clicável (ex.: uma aba) pra clicar sozinho ANTES de
	 * procurar `alvo` — usado quando o alvo real só existe no DOM depois de trocar
	 * de aba/abrir alguma coisa (ex.: conteúdo de uma aba renderizado só quando ela
	 * está ativa). Clicado uma vez ao entrar no passo, não a cada scroll/resize.
	 */
	cliqueAntes?: string;
};

export type Tour = {
	/** vira a chave no localStorage — inclua uma versão (ex. "-v1") pra poder forçar reexibição no futuro */
	id: string;
	passos: PassoTour[];
};

function chave(id: string): string {
	return 'sankhyaia:tour:' + id;
}

function jaViu(id: string): boolean {
	try {
		return localStorage.getItem(chave(id)) === '1';
	} catch {
		return false;
	}
}

function marcarVisto(id: string): void {
	try {
		localStorage.setItem(chave(id), '1');
	} catch {
		// localStorage indisponível (aba privada, bloqueio) — só não persiste, não quebra
	}
}

let tourAtivo = $state<Tour | null>(null);
let indice = $state(0);

export const tourState = {
	get tour() {
		return tourAtivo;
	},
	get indice() {
		return indice;
	},
	get passo() {
		return tourAtivo?.passos[indice] ?? null;
	},
	get total() {
		return tourAtivo?.passos.length ?? 0;
	},
	get ativo() {
		return tourAtivo !== null;
	}
};

/** Começa o tour, a menos que a pessoa já tenha visto (ou forcar: true, usado pelo botão "Tour"). */
export function iniciarTour(tour: Tour, { forcar = false }: { forcar?: boolean } = {}): void {
	if (!tour.passos.length) return;
	if (!forcar && jaViu(tour.id)) return;
	tourAtivo = tour;
	indice = 0;
}

/** Reabre do zero, mesmo já tendo sido visto — usado pelo botão manual "Tour". */
export function reiniciarTour(tour: Tour): void {
	iniciarTour(tour, { forcar: true });
}

export function proximoPasso(): void {
	if (!tourAtivo) return;
	if (indice >= tourAtivo.passos.length - 1) {
		concluirTour();
		return;
	}
	indice++;
}

export function passoAnterior(): void {
	if (!tourAtivo) return;
	if (indice > 0) indice--;
}

export function pularTour(): void {
	if (!tourAtivo) return;
	marcarVisto(tourAtivo.id);
	tourAtivo = null;
	indice = 0;
}

export function concluirTour(): void {
	if (!tourAtivo) return;
	marcarVisto(tourAtivo.id);
	tourAtivo = null;
	indice = 0;
}

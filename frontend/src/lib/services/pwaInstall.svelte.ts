/**
 * Prompt de instalação do PWA (Chrome/Edge/Android — Safari/iOS não dispara
 * esse evento; lá a instalação é manual, via "Adicionar à Tela de Início" no
 * menu de compartilhar do navegador, e não tem como automatizar). Captura o
 * evento `beforeinstallprompt` assim que ele dispara (o navegador só emite
 * se o app ainda não estiver instalado) e guarda pra disparar sob demanda
 * quando o usuário clicar em "Instalar app" (ver botão em
 * `MobileMoreSheet.svelte`/`Sidebar.svelte`) — não dá pra mostrar o prompt
 * nativo direto ao carregar a página, o navegador exige que seja resultado
 * de um gesto do usuário (clique).
 *
 * `inicializarPwaInstall()` é chamado uma vez em `AppShell.svelte`.
 */

type EventoInstalacao = Event & {
	prompt: () => Promise<void>;
	userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>;
};

let eventoDiferido = $state<EventoInstalacao | null>(null);
let jaInstalado = $state(false);

/** true quando dá pra mostrar o botão "Instalar app" (evento capturado e app ainda não instalado). */
export function podeInstalar(): boolean {
	return Boolean(eventoDiferido) && !jaInstalado;
}

export function inicializarPwaInstall(): void {
	if (typeof window === 'undefined') return;

	// Já rodando como app instalado (standalone) — nem precisa escutar nada.
	if (window.matchMedia?.('(display-mode: standalone)').matches) {
		jaInstalado = true;
		return;
	}

	window.addEventListener('beforeinstallprompt', (evento) => {
		evento.preventDefault();
		eventoDiferido = evento as EventoInstalacao;
	});

	window.addEventListener('appinstalled', () => {
		jaInstalado = true;
		eventoDiferido = null;
	});
}

/** Dispara o prompt nativo de instalação — só funciona chamado a partir de um clique (ver comentário no topo). */
export async function instalarApp(): Promise<void> {
	if (!eventoDiferido) return;
	await eventoDiferido.prompt();
	await eventoDiferido.userChoice;
	// O navegador só permite usar cada evento uma vez.
	eventoDiferido = null;
}

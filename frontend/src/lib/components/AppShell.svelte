<script lang="ts">
	import type { Snippet } from 'svelte';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { getPerfil } from '$lib/services/auth';
	import Sidebar from './Sidebar.svelte';
	import BottomNav from './BottomNav.svelte';
	import MobileMoreSheet from './MobileMoreSheet.svelte';
	import ChangePasswordModal from './ChangePasswordModal.svelte';
	import { carregarConfiguracaoNoEstado } from '$lib/services/configEmpresa';
	import { inicializarPwaInstall } from '$lib/services/pwaInstall.svelte';
	import TourOverlay from '$lib/tour/TourOverlay.svelte';
	import { reiniciarTour } from '$lib/tour/tour.svelte';
	import { tourParaPapel as tourParaPerfil, tourParaRota } from '$lib/tour/tours';
	import Topbar from './Topbar.svelte';

	let { children }: { children?: Snippet } = $props();

	// Prioriza o tour específico da tela atual (ex.: Nova instância, Financeiro);
	// sem um pra essa rota, cai no tour geral de orientação do perfil — nunca fica sem fazer nada.
	const tourAtual = $derived(
		tourParaRota(page.url.pathname, getPerfil()) ?? tourParaPerfil(getPerfil())
	);
	function abrirTour() {
		if (tourAtual) reiniciarTour(tourAtual);
	}

	let senhaAberta = $state(false);
	// menu lateral recolhido (só ícones): lembrado neste navegador
	const KEY_MENU = 'sankhyaia:menu-recolhido';
	let recolhida = $state(false);
	try {
		recolhida = typeof localStorage !== 'undefined' && localStorage.getItem(KEY_MENU) === '1';
	} catch {
		// sem storage: começa aberto
	}
	$effect(() => {
		try {
			localStorage.setItem(KEY_MENU, recolhida ? '1' : '0');
		} catch {
			// sem storage: não lembra
		}
	});
	let maisAberto = $state(false);
	let abertos = $state(0);

	// Badge do menu (sem uso por enquanto; a Sidebar/BottomNav já sabem exibir).
	let pendentes = $state(0);

	onMount(() => {
		void carregarConfiguracaoNoEstado();
		inicializarPwaInstall();
	});
</script>

<div class="flex min-h-screen print:block">
	<div class="contents print:hidden">
		<Sidebar bind:recolhida />
	</div>

	<!-- min-w-0: sem isso um texto longo sem quebra alarga a coluna inteira além da tela. -->
	<div class="flex min-w-0 flex-1 flex-col">
		<Topbar onTour={tourAtual ? abrirTour : undefined} onTrocarSenha={() => (senhaAberta = true)} />
		<main
			class="mx-auto w-full max-w-[1600px] min-w-0 flex-1 px-4 pt-4 pb-24 sm:px-6 lg:pt-5 lg:pb-10"
		>
			{@render children?.()}
		</main>
	</div>

	<div class="contents print:hidden">
		<BottomNav onAbrirMais={() => (maisAberto = true)} badgeAprovacoes={pendentes} />
	</div>
</div>

<ChangePasswordModal bind:open={senhaAberta} />
<MobileMoreSheet
	bind:open={maisAberto}
	onTrocarSenha={() => (senhaAberta = true)}
	onTour={tourAtual ? abrirTour : undefined}
/>

<TourOverlay />

<script lang="ts">
	import { page } from '$app/state';
	import { appConfig, rotuloPerfil } from '$lib/config/app';
	import { itemDaRota, ROTULOS_GRUPO } from '$lib/config/nav';
	import { appState } from '$lib/state.svelte';
	import { getPerfil, logout } from '$lib/services/auth';
	import { podeInstalar, instalarApp } from '$lib/services/pwaInstall.svelte';
	import { theme, toggleMode } from '$lib/theme.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import Avatar from '$lib/components/ui/Avatar.svelte';

	/**
	 * Barra superior: caminho da tela, ambiente (Sankhya real ou simulado), ajuda (tour) e o menu do
	 * usuário (aparência, senha, sair).
	 */
	let { onTour, onTrocarSenha }: { onTour?: () => void; onTrocarSenha?: () => void } = $props();

	const perfil = $derived(getPerfil());
	const nome = $derived(
		(appState.usuario?.nome as string) || (appState.usuario?.email as string) || 'Usuário'
	);

	// Documento aberto dentro de um módulo: /orcamentos/abc → "Orçamento"
	const DOCS: [RegExp, string][] = [[/^\/orcamentos\/[^/]+$/, 'Orçamento']];
	const caminho = $derived.by(() => {
		const p = page.url.pathname;
		const item = itemDaRota(p);
		if (!item) return [] as { rotulo: string; href?: string }[];
		const partes: { rotulo: string; href?: string }[] = [];
		const g = ROTULOS_GRUPO[item.grupo ?? 'principal'];
		if (g && g !== item.label) partes.push({ rotulo: g });
		const doc = DOCS.find(([re]) => re.test(p))?.[1];
		partes.push({ rotulo: item.label, href: doc ? item.href : undefined });
		if (doc) partes.push({ rotulo: doc });
		return partes;
	});

	const ambiente = $derived(appState.configEmpresa?.ambiente ?? '');
	const modo = $derived(appState.configEmpresa?.modo);
	const ehAdmin = $derived(perfil === 'admin');

	let menuAberto = $state(false);
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (menuAberto = false)} />

<header
	class="sticky top-0 z-30 flex h-14 shrink-0 items-center gap-3 border-b border-line bg-surface/95 px-4 backdrop-blur sm:px-6 print:hidden"
>
	<!-- celular: nome da empresa; computador: caminho da tela -->
	<div class="min-w-0 truncate text-[14px] font-semibold lg:hidden">
		{appState.configEmpresa?.nome || appConfig.nome}
	</div>
	<nav class="hidden min-w-0 items-center gap-1.5 text-[13px] lg:flex" aria-label="Caminho">
		{#each caminho as parte, i (i)}
			{#if i}<span class="text-fg-faint"><Icon nome="chevron-right" size={13} /></span>{/if}
			{#if parte.href}
				<a href={parte.href} class="truncate text-fg-muted hover:text-fg">{parte.rotulo}</a>
			{:else}
				<span class="truncate {i === caminho.length - 1 ? 'font-semibold text-fg' : 'text-fg-dim'}"
					>{parte.rotulo}</span
				>
			{/if}
		{/each}
	</nav>

	<div class="ml-auto flex items-center gap-1.5">
		{#if ambiente === 'sankhya'}
			<span
				class="hidden items-center gap-1.5 rounded-md border border-line px-2 py-1 text-[12px] font-medium text-teal-text sm:inline-flex"
				title="Conectado ao Sankhya da empresa"
				><span class="h-1.5 w-1.5 rounded-full bg-teal"></span>Sankhya</span
			>
		{:else if ambiente === 'simulado'}
			<a
				href="/configuracoes"
				class="hidden items-center gap-1.5 rounded-md border px-2 py-1 text-[12px] font-medium sm:inline-flex"
				style="color: var(--yellow); border-color: rgba(var(--yellow-rgb), .4); background: rgba(var(--yellow-rgb), .08)"
				title="Sem credenciais do Sankhya: usando um catálogo de exemplo"
				><span class="h-1.5 w-1.5 rounded-full" style="background: var(--yellow)"></span>Modo
				simulado</a
			>
		{/if}
		{#if modo}
			<svelte:element
				this={ehAdmin ? 'a' : 'span'}
				href={ehAdmin ? '/configuracoes?aba=modo' : undefined}
				class="inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[12px] font-medium"
				style={modo.gravacao
					? 'color: var(--red); border-color: rgba(var(--red-rgb), .4); background: rgba(var(--red-rgb), .08)'
					: 'color: var(--text-muted); border-color: var(--border)'}
				title={modo.gravacao
					? 'A aplicação pode gravar no Sankhya (solicitações, requisições, cadastros)'
					: 'Só consultas: nada é gravado no Sankhya'}
				data-tour="modo"
				><Icon nome={modo.gravacao ? 'pencil' : 'lock'} size={12} /><span class="hidden sm:inline"
					>{modo.gravacao ? 'Gravação ligada' : 'Somente leitura'}</span
				></svelte:element
			>
		{/if}

		{#if onTour}
			<button
				class="btn btn-ghost btn-icon hidden lg:inline-flex"
				onclick={onTour}
				aria-label="Ajuda: tour desta tela"
				title="Ajuda: tour desta tela"><Icon nome="circle-help" size={16} /></button
			>
		{/if}

		<div class="relative">
			<button
				class="flex items-center gap-2 rounded-md px-1.5 py-1 hover:bg-[rgba(var(--text-rgb),.05)]"
				onclick={() => (menuAberto = !menuAberto)}
				aria-haspopup="menu"
				aria-expanded={menuAberto}
				aria-label="Menu do usuário"
			>
				<Avatar {nome} size={28} />
				<span class="hidden max-w-[140px] truncate text-[13px] font-medium xl:inline">{nome}</span>
				<span class="hidden text-fg-dim xl:inline"><Icon nome="chevron-down" size={14} /></span>
			</button>
			{#if menuAberto}
				<button
					class="fixed inset-0 z-40 cursor-default"
					aria-label="Fechar menu"
					onclick={() => (menuAberto = false)}
				></button>
				<div
					class="absolute right-0 z-50 mt-1.5 w-[230px] overflow-hidden rounded-lg border border-line bg-surface py-1 shadow-xl"
					role="menu"
				>
					<div class="border-b border-line px-3.5 py-2.5">
						<div class="truncate text-[13px] font-semibold">{nome}</div>
						<div class="text-[12px] text-fg-dim">{rotuloPerfil[perfil] ?? perfil}</div>
					</div>
					<a
						href="/aparencia"
						class="menu-item"
						role="menuitem"
						onclick={() => (menuAberto = false)}><Icon nome="palette" size={15} /> Aparência</a
					>
					<button
						class="menu-item"
						role="menuitem"
						onclick={() => {
							toggleMode();
							menuAberto = false;
						}}
						><Icon nome={theme.mode === 'dark' ? 'sun' : 'moon'} size={15} />
						{theme.mode === 'dark' ? 'Tema claro' : 'Tema escuro'}</button
					>
					<button
						class="menu-item"
						role="menuitem"
						onclick={() => {
							menuAberto = false;
							onTrocarSenha?.();
						}}><Icon nome="key" size={15} /> Trocar senha</button
					>
					{#if podeInstalar()}
						<button class="menu-item" role="menuitem" onclick={instalarApp}
							><Icon nome="download" size={15} /> Instalar app</button
						>
					{/if}
					<div class="menu-sep"></div>
					<button class="menu-item" role="menuitem" onclick={logout}
						><Icon nome="log-out" size={15} /> Sair</button
					>
				</div>
			{/if}
		</div>
	</div>
</header>

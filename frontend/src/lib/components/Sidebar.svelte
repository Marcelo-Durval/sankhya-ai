<script lang="ts">
	import { page } from '$app/state';
	import { appConfig } from '$lib/config/app';
	import { navItems, navAtivo, rotuloNav, ROTULOS_GRUPO, type Grupo } from '$lib/config/nav';
	import { appState } from '$lib/state.svelte';
	import { getPerfil } from '$lib/services/auth';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	/** Menu lateral por módulo; recolhe para só os ícones (lembrado neste navegador). */
	let { recolhida = $bindable(false) }: { recolhida?: boolean } = $props();

	const perfil = $derived(getPerfil());
	const itens = $derived(
		navItems.filter((i) => i.sidebar !== false && (!i.roles?.length || i.roles.includes(perfil)))
	);
	const ORDEM: Grupo[] = ['principal', 'sankhya', 'sistema'];
	const grupos = $derived(
		ORDEM.map((g) => ({ g, itens: itens.filter((i) => (i.grupo ?? 'principal') === g) })).filter(
			(x) => x.itens.length
		)
	);
	const nomeEmpresa = $derived(appState.configEmpresa?.nome || appConfig.nome);
</script>

<aside
	class="sticky top-0 hidden h-screen shrink-0 flex-col border-r border-line bg-surface transition-[width] duration-150 lg:flex {recolhida
		? 'w-[60px]'
		: 'w-[228px]'}"
>
	<div class="flex h-14 items-center gap-2.5 border-b border-line px-3.5">
		{#if appState.configEmpresa?.logoUrl}
			<img
				src={appState.configEmpresa.logoUrl}
				alt=""
				class="h-8 w-8 shrink-0 rounded-md object-contain"
			/>
		{:else}
			<div
				class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-accent text-[14px] font-bold text-accent-ink"
			>
				{nomeEmpresa.slice(0, 1).toUpperCase()}
			</div>
		{/if}
		{#if !recolhida}
			<div class="min-w-0 truncate text-[14px] font-semibold" title={nomeEmpresa}>
				{nomeEmpresa}
			</div>
		{/if}
	</div>

	<nav class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-2 py-2" aria-label="Menu">
		{#each grupos as grupo (grupo.g)}
			{#if ROTULOS_GRUPO[grupo.g]}
				{#if recolhida}
					<div class="mx-2 my-2 border-t border-line-soft"></div>
				{:else}
					<div class="px-2.5 pt-3 pb-1 text-[11.5px] font-semibold text-fg-faint">
						{ROTULOS_GRUPO[grupo.g]}
					</div>
				{/if}
			{/if}
			{#each grupo.itens as item (item.href)}
				{@const ativo = navAtivo(item.href, page.url.pathname)}
				<a
					href={item.href}
					data-tour={'nav-' + (item.href === '/' ? 'home' : item.href.slice(1))}
					aria-current={ativo ? 'page' : undefined}
					title={recolhida ? rotuloNav(item, perfil) : undefined}
					class="relative mb-px flex items-center gap-2.5 rounded-md px-2.5 py-[7px] text-[13.5px] transition-colors {ativo
						? 'bg-accent-soft font-semibold text-accent'
						: 'font-medium text-fg-muted hover:bg-[rgba(var(--text-rgb),.05)] hover:text-fg'} {recolhida
						? 'justify-center'
						: ''}"
				>
					<span class="shrink-0" style="color: {ativo ? 'var(--accent)' : 'var(--text-dim)'}"
						><Icon nome={item.icon} size={17} /></span
					>
					{#if !recolhida}<span class="truncate">{rotuloNav(item, perfil)}</span>{/if}
				</a>
			{/each}
		{/each}
	</nav>

	<button
		class="flex h-10 items-center gap-2 border-t border-line px-4 text-[12.5px] font-medium text-fg-dim hover:text-fg {recolhida
			? 'justify-center'
			: ''}"
		onclick={() => (recolhida = !recolhida)}
		aria-label={recolhida ? 'Expandir menu' : 'Recolher menu'}
		title={recolhida ? 'Expandir menu' : 'Recolher menu'}
	>
		<Icon nome={recolhida ? 'chevron-right' : 'chevron-left'} size={15} />
		{#if !recolhida}Recolher menu{/if}
	</button>
</aside>

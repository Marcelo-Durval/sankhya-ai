<script lang="ts">
	import { page } from '$app/state';
	import { rotuloPerfil } from '$lib/config/app';
	import { navItems, rotuloNav } from '$lib/config/nav';
	import { appState } from '$lib/state.svelte';
	import { getPerfil, logout } from '$lib/services/auth';
	import { podeInstalar, instalarApp } from '$lib/services/pwaInstall.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import Avatar from '$lib/components/ui/Avatar.svelte';
	import ThemeToggle from './ThemeToggle.svelte';

	let {
		open = $bindable(false),
		onTrocarSenha,
		onTour
	}: { open?: boolean; onTrocarSenha?: () => void; onTour?: () => void } = $props();

	const perfil = $derived(getPerfil());
	const nome = $derived(
		(appState.usuario?.nome as string) || (appState.usuario?.email as string) || 'Usuário'
	);
	// itens que não couberam na barra inferior (ou foram marcados mobile:false)
	const visiveis = $derived(navItems.filter((i) => !i.roles?.length || i.roles.includes(perfil)));
	const naBarra = $derived(
		visiveis
			.filter((i) => i.mobile !== false)
			.slice(0, 4)
			.map((i) => i.href)
	);
	const extras = $derived(visiveis.filter((i) => !naBarra.includes(i.href)));

	$effect(() => {
		void page.url.pathname;
		open = false;
	});
</script>

<Modal bind:open title="Mais">
	<div class="mb-4 flex items-center gap-3">
		<Avatar {nome} size={42} />
		<div class="min-w-0 flex-1">
			<div class="truncate font-semibold">{nome}</div>
			<div class="text-[12px] text-fg-dim">{rotuloPerfil[perfil] ?? perfil}</div>
		</div>
		<ThemeToggle />
	</div>
	<div class="grid gap-1.5">
		{#each extras as item (item.href)}
			<a
				href={item.href}
				data-tour={'nav-' + (item.href === '/' ? 'home' : item.href.slice(1))}
				class="flex items-center gap-3 rounded-xl border border-line-soft bg-surface-3 px-3.5 py-3 text-[14px] font-semibold text-fg"
			>
				<span class="text-accent"><Icon nome={item.icon} size={18} /></span>
				{rotuloNav(item, perfil)}
				<span class="ml-auto text-fg-faint"><Icon nome="chevron-right" size={16} /></span>
			</a>
		{/each}
		<button
			class="flex items-center gap-3 rounded-xl border border-line-soft bg-surface-3 px-3.5 py-3 text-left text-[14px] font-semibold"
			onclick={() => {
				open = false;
				onTrocarSenha?.();
			}}
		>
			<span class="text-accent"><Icon nome="key" size={18} /></span> Trocar senha
		</button>
		{#if onTour}
			<button
				class="flex items-center gap-3 rounded-xl border border-line-soft bg-surface-3 px-3.5 py-3 text-left text-[14px] font-semibold"
				onclick={() => {
					open = false;
					onTour?.();
				}}
			>
				<span class="text-accent"><Icon nome="compass" size={18} /></span> Tour guiado desta tela
			</button>
		{/if}
		{#if podeInstalar()}
			<button
				class="flex items-center gap-3 rounded-xl border border-line-soft bg-surface-3 px-3.5 py-3 text-left text-[14px] font-semibold"
				onclick={instalarApp}
			>
				<span class="text-accent"><Icon nome="download" size={18} /></span> Instalar app
			</button>
		{/if}
		<button
			class="flex items-center gap-3 rounded-xl border border-line-soft bg-surface-3 px-3.5 py-3 text-left text-[14px] font-semibold text-red"
			onclick={logout}
		>
			<Icon nome="log-out" size={18} /> Sair da conta
		</button>
	</div>
</Modal>

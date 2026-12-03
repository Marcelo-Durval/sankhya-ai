<script lang="ts">
	import { page } from '$app/state';
	import { navItems, navAtivo, rotuloNav } from '$lib/config/nav';
	import { getPerfil } from '$lib/services/auth';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	/** Navegação principal no mobile (some em lg+, onde vale a Sidebar). */
	let { onAbrirMais, badgeAprovacoes = 0 }: { onAbrirMais?: () => void; badgeAprovacoes?: number } =
		$props();

	const perfil = $derived(getPerfil());
	const itens = $derived(
		navItems
			.filter((i) => i.mobile !== false && (!i.roles?.length || i.roles.includes(perfil)))
			.slice(0, 4)
	);
</script>

<nav
	class="fixed inset-x-0 bottom-0 z-30 flex items-stretch border-t border-line bg-surface-2/95 pb-[env(safe-area-inset-bottom)] backdrop-blur lg:hidden"
	aria-label="Navegação principal"
>
	{#each itens as item (item.href)}
		{@const ativo = navAtivo(item.href, page.url.pathname)}
		<a
			href={item.href}
			aria-current={ativo ? 'page' : undefined}
			data-tour={'nav-' + (item.href === '/' ? 'home' : item.href.slice(1))}
			class="relative flex min-h-[58px] min-w-0 flex-1 flex-col items-center justify-center gap-0.5 py-2 text-[10.5px] font-semibold"
			style="color: {ativo ? 'var(--accent)' : 'var(--text-dim)'}"
		>
			<Icon nome={item.icon} size={21} />
			<span class="max-w-full truncate px-1">{item.curto ?? rotuloNav(item, perfil)}</span>
			{#if item.href === '/aprovacoes' && badgeAprovacoes > 0}
				<span
					class="mono absolute top-1.5 left-1/2 ml-2 rounded-full bg-accent px-1.5 text-[9.5px] font-bold text-accent-ink"
					>{badgeAprovacoes}</span
				>
			{/if}
		</a>
	{/each}
	<button
		type="button"
		onclick={() => onAbrirMais?.()}
		data-tour="nav-mais"
		class="flex min-h-[58px] flex-1 flex-col items-center justify-center gap-0.5 py-2 text-[10.5px] font-semibold text-fg-dim"
	>
		<Icon nome="menu" size={21} />
		<span>Mais</span>
	</button>
</nav>

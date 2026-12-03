<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	/** Botão "Mais ▾" com as ações menos usadas (e as destrutivas, por último). Itens: class="menu-item". */
	let { children, rotulo = 'Mais' }: { children?: Snippet; rotulo?: string } = $props();
	let aberto = $state(false);
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (aberto = false)} />

<div class="relative">
	<button
		type="button"
		class="btn btn-ghost"
		aria-haspopup="menu"
		aria-expanded={aberto}
		onclick={() => (aberto = !aberto)}
	>
		{rotulo}
		<Icon nome="chevron-down" size={14} />
	</button>
	{#if aberto}
		<button
			type="button"
			class="fixed inset-0 z-40 cursor-default"
			aria-label="Fechar menu"
			onclick={() => (aberto = false)}
		></button>
		<!-- clicar num item fecha o menu -->
		<div
			class="absolute right-0 z-50 mt-1.5 min-w-[220px] overflow-hidden rounded-lg border border-line bg-surface py-1 shadow-xl"
			role="menu"
			tabindex="-1"
			onclick={() => (aberto = false)}
			onkeydown={() => {}}
		>
			{@render children?.()}
		</div>
	{/if}
</div>

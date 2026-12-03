<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import Dica from './Dica.svelte';

	let {
		title,
		subtitle = '',
		voltar,
		etiqueta,
		actions,
		fixo = false
	}: {
		title: string;
		/** explicação da tela: vira uma dica (i) ao lado do título, para a página não ficar falando sozinha */
		subtitle?: string;
		voltar?: string;
		/** etiqueta ao lado do título (status do documento) */
		etiqueta?: Snippet;
		actions?: Snippet;
		/** documento: no computador a barra (título, status e ações) fica presa no topo ao rolar */
		fixo?: boolean;
	} = $props();
</script>

<div
	class="mb-4 flex flex-wrap items-center justify-between gap-3 {fixo
		? 'z-20 -mx-4 border-b border-line bg-[var(--bg)]/95 px-4 py-2.5 backdrop-blur sm:-mx-6 sm:px-6 lg:sticky lg:top-14 lg:-mt-5'
		: ''}"
>
	<div class="flex min-w-0 items-center gap-2">
		{#if voltar}
			<a href={voltar} class="btn btn-ghost btn-icon shrink-0" aria-label="Voltar" title="Voltar"
				><Icon nome="chevron-left" size={16} /></a
			>
		{/if}
		<h1 class="heading truncate text-[20px] leading-tight font-semibold">{title}</h1>
		{#if etiqueta}{@render etiqueta()}{/if}
		{#if subtitle}<Dica texto={subtitle} />{/if}
	</div>
	{#if actions}<div class="flex flex-wrap items-center gap-2">{@render actions()}</div>{/if}
</div>

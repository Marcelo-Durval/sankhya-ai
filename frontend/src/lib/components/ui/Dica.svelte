<script lang="ts">
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	/** Ícone (i) com a explicação num balão: aparece ao passar o mouse ou ao tocar (foco). */
	let { texto, size = 15 }: { texto: string; size?: number } = $props();
</script>

<span class="dica relative inline-flex shrink-0">
	<button
		type="button"
		class="inline-flex text-fg-faint hover:text-fg-muted focus:text-fg-muted focus:outline-none"
		aria-label={texto}><Icon nome="info" {size} /></button
	>
	<span role="tooltip" class="balao">{texto}</span>
</span>

<style>
	.balao {
		position: absolute;
		top: calc(100% + 6px);
		left: -8px;
		z-index: 60;
		width: max-content;
		max-width: min(340px, 80vw);
		padding: 7px 10px;
		border-radius: 6px;
		background: #1f2937;
		color: #f3f4f6;
		font-size: 12.5px;
		font-weight: 400;
		line-height: 1.45;
		white-space: normal;
		box-shadow: 0 6px 20px rgba(0, 0, 0, 0.18);
		opacity: 0;
		visibility: hidden;
		transition: opacity 0.12s;
		pointer-events: none;
	}
	.dica:hover .balao,
	.dica:focus-within .balao {
		opacity: 1;
		visibility: visible;
	}
</style>

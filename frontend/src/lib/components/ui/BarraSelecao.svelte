<script lang="ts">
	import type { Snippet } from 'svelte';

	/** Barra fixa no rodapé para agir sobre os itens marcados numa lista (aprovar, receber, gerar…). */
	let { resumo, acoes }: { resumo: Snippet; acoes: Snippet } = $props();
</script>

<div class="barra-selecao">
	<div class="text-[13px]">{@render resumo()}</div>
	<div class="flex flex-wrap gap-2">{@render acoes()}</div>
</div>

<style>
	.barra-selecao {
		position: fixed;
		left: 50%;
		bottom: calc(16px + env(safe-area-inset-bottom));
		transform: translateX(-50%);
		z-index: 40;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 10px 16px;
		width: min(760px, calc(100% - 32px));
		padding: 10px 14px;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface-2);
		box-shadow: 0 10px 30px rgba(0, 0, 0, 0.35);
	}
	@media (max-width: 1023px) {
		.barra-selecao {
			bottom: calc(76px + env(safe-area-inset-bottom));
		}
	}
</style>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	/**
	 * Ações principais da tela presas acima da barra inferior, só no celular (lg+ usa a coluna
	 * lateral). Sem isso, "Salvar" fica no fim de uma página longa. "Mais ações" rola até o
	 * cartão de ações completo (âncora `alvo`).
	 */
	let { children, alvo = 'acoes' }: { children?: Snippet; alvo?: string } = $props();

	function irParaAcoes() {
		document.getElementById(alvo)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
	}
</script>

<!-- reserva o espaço da barra no fim da página -->
<div class="h-16 lg:hidden" aria-hidden="true"></div>
<div
	class="fixed inset-x-0 bottom-[calc(58px+env(safe-area-inset-bottom))] z-20 flex gap-2 border-t border-line bg-surface-2/95 px-4 py-2.5 backdrop-blur lg:hidden print:hidden"
>
	{@render children?.()}
	<button
		type="button"
		class="btn btn-ghost shrink-0"
		onclick={irParaAcoes}
		aria-label="Mais ações"
	>
		<Icon nome="more" size={16} />
	</button>
</div>

<script lang="ts">
	// Ícone de ajuda contextual ("?"). Mesmo estilo autocontido do TourOverlay
	// (variáveis --tour-*) pra ficar visualmente consistente com o tour guiado.
	import { tick } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	let { texto, titulo }: { texto: string; titulo?: string } = $props();

	let aberto = $state(false);
	let raiz: HTMLDivElement | undefined;
	let botaoEl: HTMLButtonElement | undefined;
	let popoverEl = $state<HTMLDivElement | undefined>(undefined);
	let estiloPopover = $state('');

	const MARGEM = 12;

	// Posiciona com `position: fixed` calculado a partir do botão, sempre dentro
	// da viewport — `left:0` fixo (o que existia antes) deixava o popover sair da
	// tela quando o ícone estava perto da borda direita (comum: ele é sempre o
	// último elemento de uma linha de campo), sobretudo no celular.
	function posicionar() {
		if (!botaoEl) return;
		const r = botaoEl.getBoundingClientRect();
		const largura = popoverEl?.offsetWidth || 260;
		const altura = popoverEl?.offsetHeight || 80;
		const esquerda = Math.min(
			Math.max(r.left, MARGEM),
			Math.max(MARGEM, window.innerWidth - largura - MARGEM)
		);
		const espacoAbaixo = window.innerHeight - r.bottom;
		const abaixo = espacoAbaixo >= altura + MARGEM + 6 || r.top < altura + MARGEM + 6;
		const top = abaixo ? r.bottom + 6 : Math.max(MARGEM, r.top - altura - 6);
		estiloPopover = `top:${top}px; left:${esquerda}px;`;
	}

	$effect(() => {
		if (!aberto) return;
		void tick().then(posicionar);
		const onScrollResize = () => posicionar();
		window.addEventListener('resize', onScrollResize);
		window.addEventListener('scroll', onScrollResize, true);
		return () => {
			window.removeEventListener('resize', onScrollResize);
			window.removeEventListener('scroll', onScrollResize, true);
		};
	});

	function aoClicarFora(ev: MouseEvent) {
		if (raiz && !raiz.contains(ev.target as Node)) aberto = false;
	}
	function aoTeclar(ev: KeyboardEvent) {
		if (ev.key === 'Escape') aberto = false;
	}
</script>

<svelte:window
	onclick={aberto ? aoClicarFora : undefined}
	onkeydown={aberto ? aoTeclar : undefined}
/>

<div class="fo-ajuda-raiz" bind:this={raiz}>
	<button
		type="button"
		class="fo-ajuda-botao"
		bind:this={botaoEl}
		aria-label={titulo ?? 'Ajuda'}
		aria-expanded={aberto}
		onclick={() => (aberto = !aberto)}
	>
		<Icon nome="circle-help" size={14} />
	</button>
	{#if aberto}
		<div class="fo-ajuda-popover" style={estiloPopover} bind:this={popoverEl} role="tooltip">
			{#if titulo}<div class="fo-ajuda-titulo">{titulo}</div>{/if}
			<div class="fo-ajuda-texto">{texto}</div>
		</div>
	{/if}
</div>

<style>
	.fo-ajuda-raiz {
		--tour-bg: #17181c;
		--tour-fg: #f2f3f5;
		--tour-fg-dim: #a7abb5;
		--tour-accent: #e0a458;
		--tour-border: rgba(255, 255, 255, 0.1);
		position: relative;
		display: inline-flex;
	}
	@media (prefers-color-scheme: light) {
		.fo-ajuda-raiz {
			--tour-bg: #ffffff;
			--tour-fg: #1a1a1a;
			--tour-fg-dim: #62666f;
			--tour-border: rgba(0, 0, 0, 0.12);
		}
	}
	.fo-ajuda-botao {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 20px;
		height: 20px;
		border-radius: 999px;
		border: none;
		background: transparent;
		color: var(--tour-fg-dim);
		cursor: pointer;
		padding: 0;
	}
	.fo-ajuda-botao:hover {
		color: var(--tour-accent);
	}
	.fo-ajuda-popover {
		position: fixed;
		z-index: 2147483000;
		width: 260px;
		max-width: calc(100vw - 24px);
		max-height: calc(100vh - 24px);
		overflow-y: auto;
		background: var(--tour-bg);
		color: var(--tour-fg);
		border: 1px solid var(--tour-border);
		border-radius: 10px;
		padding: 10px 12px;
		box-shadow: 0 16px 40px -16px rgba(0, 0, 0, 0.55);
		font-family:
			system-ui,
			-apple-system,
			'Segoe UI',
			sans-serif;
	}
	.fo-ajuda-titulo {
		font-size: 12.5px;
		font-weight: 700;
		margin-bottom: 4px;
	}
	.fo-ajuda-texto {
		font-size: 12.5px;
		line-height: 1.45;
		color: var(--tour-fg-dim);
	}
</style>

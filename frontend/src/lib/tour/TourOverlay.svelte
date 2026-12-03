<script lang="ts">
	// Overlay do tour guiado. Estilo autocontido (variáveis --tour-*, sem depender
	// das variáveis de tema do Hub) de propósito — ver README: este componente é
	// pensado pra ser copiado em apps que não têm o mesmo sistema de tema.
	import { tick } from 'svelte';
	import { tourState, proximoPasso, passoAnterior, pularTour } from './tour.svelte';

	let alvoRect = $state<DOMRect | null>(null);
	// 'fixo': alvo grande demais (maior que a tela) pra colar o balão embaixo/em cima sem
	// ele estourar a viewport — como o scroll da página fica travado enquanto o tour está
	// ativo, um balão fora da tela nesse caso deixava a pessoa sem conseguir ler o texto
	// nem clicar em "Próximo". O destaque no alvo continua aparecendo normalmente; só o
	// balão que passa a ficar ancorado num canto sempre visível.
	let ladoBalao = $state<'top' | 'bottom' | 'fixo'>('bottom');

	// abaixo de ~180px não cabe um balão minimamente legível (contador + título +
	// 1 linha de texto + botões) sem cortar algo essencial. É só a estimativa inicial
	// pra escolher o lado — o posicionamento final usa a altura REAL medida do balão
	// (alturaCard abaixo), então um texto mais comprido do que essa estimativa não
	// deixa o balão furando a tela por cima nem por baixo.
	const ESPACO_MINIMO = 180;

	let cardEl = $state<HTMLDivElement | null>(null);
	let alturaCard = $state(0);

	// Pode haver mais de um elemento com o mesmo data-tour (ex.: o mesmo item de
	// menu existe na Sidebar — escondida no celular — e na barra inferior/"Mais"
	// no mobile). Acha o primeiro que estiver DE VERDADE na tela: um elemento
	// display:none ainda é achado pelo querySelector, mas seu getBoundingClientRect
	// vem 0×0 — tratar isso como "achou" gerava um destaque fantasma (uma caixinha
	// de 16×16 no canto superior esquerdo) sempre que o alvo certo da tela atual
	// não era o primeiro no DOM. Usada tanto pra medir o alvo quanto pra achar o
	// botão de um `cliqueAntes` (ex.: não clica no botão "Mais" do menu mobile se
	// ele estiver escondido, como no desktop).
	function candidatoVisivel(dataTour: string): HTMLElement | null {
		const candidatos = document.querySelectorAll(`[data-tour="${CSS.escape(dataTour)}"]`);
		for (const candidato of candidatos) {
			const rc = candidato.getBoundingClientRect();
			if (rc.width > 0 || rc.height > 0) return candidato as HTMLElement;
		}
		return null;
	}

	function medir() {
		const passo = tourState.passo;
		const el = passo ? candidatoVisivel(passo.alvo) : null;
		if (!el) {
			// alvo não está visível na tela atual (outra tela, ou dentro de um menu
			// fechado no mobile) — some o destaque, mas mantém o balão centralizado
			alvoRect = null;
			return;
		}
		const r = el.getBoundingClientRect();
		alvoRect = r;
		// decide o lado só quando o passo muda, não a cada scroll (evita o balão "pulando")
		const espacoAbaixo = window.innerHeight - r.bottom;
		const espacoAcima = r.top;
		if (espacoAbaixo >= ESPACO_MINIMO) ladoBalao = 'bottom';
		else if (espacoAcima >= ESPACO_MINIMO) ladoBalao = 'top';
		else ladoBalao = 'fixo';
	}

	$effect(() => {
		void tourState.indice;
		void tourState.tour;
		if (!tourState.ativo) return;
		const passo = tourState.passo;
		// Alguns passos miram um alvo que só existe no DOM depois de uma ação (ex.:
		// conteúdo de uma aba que só renderiza quando ela está ativa, ou um item de
		// menu que só existe depois de abrir o painel "Mais" no mobile). Clica
		// sozinho no que abre isso e espera o Svelte atualizar o DOM (tick()) antes
		// de procurar o alvo de verdade — só ao ENTRAR no passo, não a cada
		// scroll/resize (por isso fica fora do onScrollResize abaixo).
		async function entrarNoPasso() {
			if (passo?.cliqueAntes) {
				// só clica se o botão estiver de fato visível na tela atual — ex.: o
				// botão "Mais" do menu mobile existe no DOM mas fica com display:none
				// no desktop (a Sidebar mostra o item direto lá); clicar nele mesmo
				// escondido abriria o painel "Mais" também no desktop, sem necessidade.
				candidatoVisivel(passo.cliqueAntes)?.click();
				await tick();
			}
			// a página pode ter rolado desde o passo anterior (ou o alvo simplesmente
			// fica mais abaixo na tela) — sem isso, quem está no celular tinha que
			// descer a página na mão pra achar o destaque, o balão aparecia sozinho
			// no meio da tela sem nada em volta.
			const el = passo ? candidatoVisivel(passo.alvo) : null;
			if (el) {
				const r = el.getBoundingClientRect();
				const foraDaTela = r.top < 0 || r.bottom > window.innerHeight;
				if (foraDaTela) {
					const reduzMovimento = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
					el.scrollIntoView({ behavior: reduzMovimento ? 'auto' : 'smooth', block: 'center' });
				}
			}
			medir();
		}
		void entrarNoPasso();
		const onScrollResize = () => medir();
		window.addEventListener('resize', onScrollResize);
		window.addEventListener('scroll', onScrollResize, true);
		return () => {
			window.removeEventListener('resize', onScrollResize);
			window.removeEventListener('scroll', onScrollResize, true);
		};
	});

	// mede a altura DE VERDADE do balão depois de cada render (o texto varia de
	// passo pra passo) — usada por estiloCard pra nunca deixar o balão furar a tela.
	$effect(() => {
		void tourState.indice;
		void tourState.tour;
		void ladoBalao;
		if (cardEl) alturaCard = cardEl.offsetHeight;
	});

	$effect(() => {
		if (!tourState.ativo) return;
		const anterior = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		return () => {
			document.body.style.overflow = anterior;
		};
	});

	function aoTeclar(ev: KeyboardEvent) {
		if (ev.key === 'Escape') pularTour();
	}

	const PAD = 8;

	// esquerda do balão: tenta alinhar com o alvo, sem deixar passar da borda da tela
	function esquerdaBalao(r: DOMRect): number {
		const larguraJanela = typeof window !== 'undefined' ? window.innerWidth : 800;
		return Math.min(Math.max(r.left, 12), Math.max(12, larguraJanela - 332));
	}

	const estiloCard = $derived.by(() => {
		if (!alvoRect || ladoBalao === 'fixo') {
			// ancorado no canto inferior direito, sempre dentro da viewport, independente
			// do tamanho/posição do alvo (que continua destacado por trás, se houver um)
			return 'bottom:12px; right:12px; left:auto;';
		}
		// antes da 1ª medição (offsetHeight só existe depois do balão já ter renderizado
		// uma vez) usa uma estimativa razoável — o clamp abaixo cobre o erro de sobra.
		const altura = alturaCard || 220;
		const esquerda = esquerdaBalao(alvoRect);
		const maxTop = Math.max(12, window.innerHeight - altura - 12);
		if (ladoBalao === 'bottom') {
			const top = Math.min(alvoRect.bottom + PAD + 6, maxTop);
			return `top:${Math.max(12, top)}px; left:${esquerda}px;`;
		}
		// 'top': calcula o top final já descontando a altura do balão (sem transform,
		// pra poder aplicar o mesmo clamp com precisão) — nunca passa do topo da tela.
		const top = Math.min(alvoRect.top - PAD - 6 - altura, maxTop);
		return `top:${Math.max(12, top)}px; left:${esquerda}px;`;
	});
</script>

<svelte:window onkeydown={tourState.ativo ? aoTeclar : undefined} />

{#if tourState.ativo && tourState.passo}
	<div class="fo-tour-root">
		{#if alvoRect}
			<div
				class="fo-tour-cutout"
				style="top:{alvoRect.top - PAD}px; left:{alvoRect.left - PAD}px; width:{alvoRect.width +
					PAD * 2}px; height:{alvoRect.height + PAD * 2}px;"
			></div>
			<div class="fo-tour-card" style={estiloCard} bind:this={cardEl}>
				{@render conteudoCard()}
			</div>
		{:else}
			<!-- alvo não visível na tela atual: mostra o balão centralizado mesmo assim -->
			<div class="fo-tour-backdrop-cheia"></div>
			<div class="fo-tour-card fo-tour-card--centro">
				{@render conteudoCard()}
			</div>
		{/if}
	</div>
{/if}

{#snippet conteudoCard()}
	{@const passo = tourState.passo!}
	<div class="fo-tour-contador">Passo {tourState.indice + 1} de {tourState.total}</div>
	<div class="fo-tour-titulo">{passo.titulo}</div>
	<div class="fo-tour-texto">{passo.texto}</div>
	<div class="fo-tour-acoes">
		<button type="button" class="fo-tour-btn fo-tour-btn--fantasma" onclick={pularTour}
			>Pular</button
		>
		<div class="fo-tour-acoes-direita">
			{#if tourState.indice > 0}
				<button type="button" class="fo-tour-btn fo-tour-btn--fantasma" onclick={passoAnterior}
					>Voltar</button
				>
			{/if}
			<button type="button" class="fo-tour-btn fo-tour-btn--principal" onclick={proximoPasso}>
				{tourState.indice === tourState.total - 1 ? 'Concluir' : 'Próximo'}
			</button>
		</div>
	</div>
{/snippet}

<style>
	.fo-tour-root {
		--tour-bg: #17181c;
		--tour-fg: #f2f3f5;
		--tour-fg-dim: #a7abb5;
		--tour-accent: #e0a458;
		--tour-accent-ink: #211a10;
		--tour-overlay: rgba(8, 9, 11, 0.72);
		--tour-border: rgba(255, 255, 255, 0.1);
		position: fixed;
		inset: 0;
		z-index: 2147483000;
	}
	@media (prefers-color-scheme: light) {
		.fo-tour-root {
			--tour-bg: #ffffff;
			--tour-fg: #1a1a1a;
			--tour-fg-dim: #62666f;
			--tour-border: rgba(0, 0, 0, 0.12);
		}
	}

	.fo-tour-cutout {
		position: fixed;
		border-radius: 12px;
		box-shadow: 0 0 0 9999px var(--tour-overlay);
		pointer-events: none;
		transition: none;
	}
	.fo-tour-backdrop-cheia {
		position: fixed;
		inset: 0;
		background: var(--tour-overlay);
	}

	.fo-tour-card {
		position: fixed;
		width: 320px;
		max-width: calc(100vw - 24px);
		/* Segurança extra além do posicionamento em medir(): mesmo num caso não previsto,
		   o balão nunca estoura a tela — vira scroll dentro dele, os botões nunca somem. */
		max-height: calc(100vh - 24px);
		overflow-y: auto;
		background: var(--tour-bg);
		color: var(--tour-fg);
		border: 1px solid var(--tour-border);
		border-radius: 14px;
		padding: 16px;
		box-shadow: 0 20px 50px -20px rgba(0, 0, 0, 0.6);
		font-family:
			system-ui,
			-apple-system,
			'Segoe UI',
			sans-serif;
	}
	.fo-tour-card--centro {
		left: 50%;
		top: 50%;
		transform: translate(-50%, -50%);
	}

	.fo-tour-contador {
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--tour-accent);
		margin-bottom: 6px;
	}
	.fo-tour-titulo {
		font-size: 15px;
		font-weight: 700;
		margin-bottom: 6px;
		line-height: 1.3;
	}
	.fo-tour-texto {
		font-size: 13px;
		line-height: 1.5;
		color: var(--tour-fg-dim);
		margin-bottom: 14px;
	}
	.fo-tour-acoes {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	.fo-tour-acoes-direita {
		display: flex;
		gap: 8px;
	}
	.fo-tour-btn {
		font-size: 12.5px;
		font-weight: 600;
		padding: 7px 12px;
		border-radius: 8px;
		border: none;
		cursor: pointer;
		font-family: inherit;
	}
	.fo-tour-btn--fantasma {
		background: transparent;
		color: var(--tour-fg-dim);
	}
	.fo-tour-btn--fantasma:hover {
		color: var(--tour-fg);
	}
	.fo-tour-btn--principal {
		background: var(--tour-accent);
		color: var(--tour-accent-ink);
	}
	.fo-tour-btn--principal:hover {
		filter: brightness(1.08);
	}

	@media (prefers-reduced-motion: no-preference) {
		.fo-tour-cutout {
			transition:
				top 0.15s ease,
				left 0.15s ease,
				width 0.15s ease,
				height 0.15s ease;
		}
	}
</style>

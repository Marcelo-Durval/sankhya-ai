<script lang="ts">
	import { erroMsg } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import { executar, numero, podeGravar, type ItemCarrinho, type Produto } from '$lib/sankhya';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import EmptyState from '$lib/components/ui/EmptyState.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import ProdutoModal from '$lib/components/sankhya/ProdutoModal.svelte';
	import MovimentoModal from '$lib/components/sankhya/MovimentoModal.svelte';
	import CadastroModal from '$lib/components/sankhya/CadastroModal.svelte';

	let termo = $state('');
	let somenteAtivos = $state(true);
	let buscando = $state(false);
	let produtos = $state<Produto[] | null>(null);
	let temMais = $state(false);
	let ambiente = $state('');
	let estoque = $state<Record<string, number>>({});
	let estoqueErro = $state('');

	let carrinho = $state<ItemCarrinho[]>([]);
	let detalhe = $state<Produto | null>(null);
	let movimento = $state<'solicitacao' | 'requisicao' | null>(null);
	let movAberto = $state(false);
	let cadastroAberto = $state(false);

	const podeSol = $derived(podeGravar('solicitacao_compra'));
	const podeReq = $derived(podeGravar('requisicao_material'));
	const podeCad = $derived(podeGravar('cadastro_produto'));
	const gravaAlgo = $derived(podeSol || podeReq);

	async function buscar(ev?: SubmitEvent, t = termo) {
		ev?.preventDefault();
		if (!t.trim()) return;
		buscando = true;
		try {
			const r = await executar<{ produtos: Produto[]; tem_mais?: boolean }>('buscar_produtos', {
				termo: t.trim(),
				limite: 50,
				somente_ativos: somenteAtivos
			});
			produtos = r.resultado.produtos ?? [];
			temMais = !!r.resultado.tem_mais;
			ambiente = r.ambiente;
			carregarEstoque(produtos);
		} catch (e) {
			toast(erroMsg(e), 'error', 8000);
		} finally {
			buscando = false;
		}
	}

	async function carregarEstoque(lista: Produto[]) {
		estoque = {};
		estoqueErro = '';
		if (!lista.length) return;
		try {
			const r = await executar<{ produtos: { codprod: string; disponivel: number }[] }>(
				'consultar_estoque',
				{
					codprods: lista.slice(0, 50).map((p) => Number(p.CODPROD))
				}
			);
			estoque = Object.fromEntries(r.resultado.produtos.map((p) => [p.codprod, p.disponivel]));
		} catch (e) {
			estoqueErro = erroMsg(e);
		}
	}

	const noCarrinho = (p: Produto) => carrinho.some((i) => i.produto.CODPROD === p.CODPROD);
	function alternar(p: Produto) {
		if (noCarrinho(p)) carrinho = carrinho.filter((i) => i.produto.CODPROD !== p.CODPROD);
		else
			carrinho = [
				...carrinho,
				{ produto: p, quantidade: 1, observacao: '', disponivel: estoque[String(p.CODPROD)] }
			];
	}

	function abrirMovimento(t: 'solicitacao' | 'requisicao') {
		movimento = t;
		movAberto = true;
	}

	async function copiar(v: unknown) {
		await navigator.clipboard.writeText(String(v ?? ''));
		toast(`Copiado: ${v}`, 'success', 2000);
	}

	function cadastrado(codprod: string) {
		termo = codprod;
		buscar(undefined, codprod);
	}
</script>

<svelte:head><title>Produtos e estoque · Sankhya IA</title></svelte:head>

<PageHeader
	title="Produtos e estoque"
	subtitle="Procure o material no cadastro do Sankhya, veja o estoque e os pedidos em andamento, e requisite ao almoxarifado ou solicite a compra."
>
	{#snippet actions()}
		{#if podeCad}
			<button class="btn btn-ghost" onclick={() => (cadastroAberto = true)} data-tour="cadastrar"
				><Icon nome="plus" size={15} /> Cadastrar produto</button
			>
		{/if}
	{/snippet}
</PageHeader>

<form
	class="card card-pad mb-4 flex flex-wrap items-center gap-3"
	onsubmit={buscar}
	data-tour="busca"
>
	<div class="relative min-w-[240px] flex-1">
		<span class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-fg-faint"
			><Icon nome="search" size={15} /></span
		>
		<input
			class="input pl-9"
			bind:value={termo}
			placeholder="Ex.: parafuso m8, 1001, 5SL1120-7"
			aria-label="Termo de busca"
		/>
	</div>
	<label class="flex items-center gap-2 text-[13px] text-fg-muted"
		><input type="checkbox" bind:checked={somenteAtivos} /> Só ativos</label
	>
	<button class="btn" disabled={buscando || !termo.trim()}>
		{#if buscando}<Icon nome="loader" size={15} class="spin" />{/if} Buscar
	</button>
</form>

{#if produtos === null}
	<div class="card">
		<EmptyState
			icon="search"
			title="Procure no cadastro do Sankhya"
			text="Dica: use o núcleo do nome (tipo + medida) e abreviações do cadastro, como “PARAF SEXT M8”."
		/>
	</div>
{:else if !produtos.length}
	<div class="card card-pad grid justify-items-center gap-3 py-10 text-center">
		<Icon nome="search" size={28} class="text-fg-faint" />
		<div class="font-semibold">Nada encontrado para “{termo}”</div>
		<p class="max-w-md text-[13px] text-fg-dim">
			Tente menos palavras, abreviações ou a referência do fornecedor.{podeCad
				? ' Se o material realmente não existe no cadastro, você pode cadastrá-lo.'
				: ''}
		</p>
		{#if podeCad}
			<button class="btn" onclick={() => (cadastroAberto = true)}
				><Icon nome="plus" size={15} /> Cadastrar “{termo.toUpperCase()}”</button
			>
		{/if}
	</div>
{:else}
	<div class="card overflow-x-auto">
		<table class="table">
			<thead>
				<tr>
					{#if gravaAlgo}<th class="w-8"></th>{/if}
					<th>CODPROD</th><th>Descrição</th><th>Referência</th><th>Marca</th><th>Un.</th><th
						class="text-right">Disponível</th
					><th></th>
				</tr>
			</thead>
			<tbody>
				{#each produtos as p (p.CODPROD)}
					{@const disp = estoque[String(p.CODPROD)]}
					<tr>
						{#if gravaAlgo}
							<td
								><input
									type="checkbox"
									checked={noCarrinho(p)}
									onchange={() => alternar(p)}
									aria-label="Selecionar {p.CODPROD}"
								/></td
							>
						{/if}
						<td class="mono font-semibold"
							><button class="hover:underline" title="Copiar" onclick={() => copiar(p.CODPROD)}
								>{p.CODPROD}</button
							></td
						>
						<td>{p.DESCRPROD}</td>
						<td class="text-fg-dim">{[p.REFERENCIA, p.REFFORN].filter(Boolean).join(' · ')}</td>
						<td>{p.MARCA ?? ''}</td>
						<td>{p.CODVOL ?? ''}</td>
						<td
							class="num text-right font-semibold"
							style:color={disp === undefined ? '' : disp > 0 ? 'var(--teal-text)' : 'var(--red)'}
						>
							{disp === undefined ? (estoqueErro ? '?' : '…') : numero(disp)}
						</td>
						<td
							><button class="btn btn-ghost btn-sm" onclick={() => (detalhe = p)}
								>Estoque e pedidos</button
							></td
						>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<p class="mt-2 text-[12px] text-fg-faint">
		{produtos.length} resultado(s){temMais ? ' (há mais: refine a busca)' : ''}{estoqueErro
			? ` · estoque indisponível: ${estoqueErro}`
			: ''}{ambiente === 'simulado' ? ' · Sankhya simulado (configure em Configurações)' : ''}
	</p>
{/if}

{#if !gravaAlgo && produtos !== null}
	<p class="mt-4 flex items-center gap-2 text-[12.5px] text-fg-dim">
		<Icon nome="lock" size={13} /> Modo somente leitura: requisição, solicitação e cadastro ficam disponíveis
		quando o administrador liberar a gravação.
	</p>
{/if}

{#if carrinho.length}
	<div
		class="sticky bottom-3 z-20 mt-4 flex flex-wrap items-center gap-3 rounded-xl border border-line bg-surface p-3 shadow-xl"
		data-tour="carrinho"
	>
		<Icon nome="shopping-cart" size={16} />
		<span class="text-[13.5px]"><strong>{carrinho.length}</strong> produto(s) selecionado(s)</span>
		<button class="btn btn-ghost btn-sm" onclick={() => (carrinho = [])}>Limpar</button>
		<div class="ml-auto flex flex-wrap gap-2">
			{#if podeReq}<button class="btn btn-ghost" onclick={() => abrirMovimento('requisicao')}
					><Icon nome="package" size={15} /> Requisitar ao almox</button
				>{/if}
			{#if podeSol}<button class="btn" onclick={() => abrirMovimento('solicitacao')}
					><Icon nome="clipboard-list" size={15} /> Solicitar compra</button
				>{/if}
		</div>
	</div>
{/if}

<ProdutoModal bind:produto={detalhe} />
{#if movimento}
	<MovimentoModal
		bind:open={movAberto}
		tipo={movimento}
		bind:itens={carrinho}
		ongravado={() => (carrinho = [])}
	/>
{/if}
<CadastroModal
	bind:open={cadastroAberto}
	descricaoInicial={produtos?.length === 0 ? termo : ''}
	oncadastrado={cadastrado}
/>

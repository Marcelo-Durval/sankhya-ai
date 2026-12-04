<script lang="ts">
	import Modal from '$lib/components/ui/Modal.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import NotaModal from './NotaModal.svelte';
	import { erroMsg } from '$lib/format';
	import { executar, numero, dataSankhya, type Nota, type Produto } from '$lib/sankhya';

	/** Estoque por local + pedidos e solicitações pendentes de um produto. */
	let { produto = $bindable<Produto | null>(null) }: { produto?: Produto | null } = $props();

	type Local = {
		codemp: string;
		codlocal: string;
		local?: string;
		estoque: number;
		reservado: number;
		disponivel: number;
	};
	type Est = {
		estoque: number;
		reservado: number;
		disponivel: number;
		locais: Local[];
		observacao?: string;
	};
	type Lista = { notas?: Nota[]; erro?: string };

	let aberto = $state(false);
	let estoque = $state<Est | null>(null);
	let erroEstoque = $state('');
	let pedidos = $state<Lista>({});
	let solicitacoes = $state<Lista>({});
	let nota = $state<string | null>(null);

	$effect(() => {
		if (produto) carregar(Number(produto.CODPROD));
	});

	async function lista(nome: string, codprod: number): Promise<Lista> {
		try {
			const r = await executar<{ notas: Nota[] }>(nome, {
				codprod,
				somente_pendentes: true,
				limite: 10
			});
			return { notas: r.resultado.notas };
		} catch (e) {
			return { erro: erroMsg(e) };
		}
	}

	async function carregar(codprod: number) {
		aberto = true;
		estoque = null;
		erroEstoque = '';
		pedidos = {};
		solicitacoes = {};
		executar<{ produtos: Est[] }>('consultar_estoque', { codprods: [codprod] })
			.then((r) => (estoque = r.resultado.produtos[0]))
			.catch((e) => (erroEstoque = erroMsg(e)));
		[pedidos, solicitacoes] = await Promise.all([
			lista('listar_pedidos_compra', codprod),
			lista('listar_solicitacoes_compra', codprod)
		]);
	}
</script>

<Modal
	bind:open={aberto}
	size="lg"
	title={produto ? `${produto.CODPROD} · ${produto.DESCRPROD}` : ''}
	subtitle={produto
		? `Unidade ${produto.CODVOL ?? '—'}${produto.MARCA ? ' · ' + produto.MARCA : ''}`
		: ''}
	onclose={() => (produto = null)}
>
	<h3 class="mb-2 flex items-center gap-2 text-[14px] font-semibold">
		<Icon nome="boxes" size={15} /> Estoque
	</h3>
	{#if erroEstoque}
		<p class="text-[13px] text-red">{erroEstoque}</p>
	{:else if !estoque}
		<div class="h-16 animate-pulse rounded-lg bg-surface-2"></div>
	{:else}
		<div class="mb-2 flex flex-wrap gap-6 text-[13.5px]">
			<span>Saldo <strong class="num">{numero(estoque.estoque)}</strong></span>
			<span>Reservado <strong class="num">{numero(estoque.reservado)}</strong></span>
			<span
				>Disponível <strong
					class="num"
					style:color={estoque.disponivel > 0 ? 'var(--teal-text)' : 'var(--red)'}
					>{numero(estoque.disponivel)}</strong
				></span
			>
		</div>
		{#if estoque.locais.length}
			<div class="overflow-x-auto rounded-lg border border-line-soft">
				<table class="table">
					<thead
						><tr
							><th>Emp.</th><th>Local</th><th class="text-right">Saldo</th><th class="text-right"
								>Reservado</th
							><th class="text-right">Disponível</th></tr
						></thead
					>
					<tbody>
						{#each estoque.locais as l (l.codemp + '-' + l.codlocal)}
							<tr>
								<td class="mono">{l.codemp}</td>
								<td><span class="mono">{l.codlocal}</span> {l.local ?? ''}</td>
								<td class="num text-right">{numero(l.estoque)}</td>
								<td class="num text-right">{numero(l.reservado)}</td>
								<td class="num text-right font-semibold">{numero(l.disponivel)}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p class="text-[13px] text-fg-dim">{estoque.observacao ?? 'Sem estoque.'}</p>
		{/if}
	{/if}

	{#each [['Pedidos de compra pendentes', pedidos, 'truck', 'pedidos'], ['Solicitações pendentes', solicitacoes, 'clipboard-list', 'solicitacoes']] as const as [titulo, l, icone, aba] (aba)}
		<h3 class="mt-5 mb-2 flex items-center gap-2 text-[14px] font-semibold">
			<Icon nome={icone} size={15} />
			{titulo}
			{#if produto}<a
					class="ml-auto text-[12px] font-normal text-accent hover:underline"
					href="/compras?aba={aba}&codprod={produto.CODPROD}">ver todas</a
				>{/if}
		</h3>
		{#if l.erro}
			<p class="text-[13px] text-fg-dim">{l.erro}</p>
		{:else if !l.notas}
			<div class="h-10 animate-pulse rounded-lg bg-surface-2"></div>
		{:else if !l.notas.length}
			<p class="text-[13px] text-fg-dim">Nenhuma.</p>
		{:else}
			<ul class="grid gap-1">
				{#each l.notas as n (n.NUNOTA)}
					<li>
						<button
							class="flex w-full items-center gap-3 rounded-lg px-2 py-1.5 text-left text-[13.5px] hover:bg-surface-2"
							onclick={() => (nota = String(n.NUNOTA))}
						>
							<span class="mono font-semibold">{n.NUNOTA}</span>
							<span class="text-fg-dim">{dataSankhya(n.DTNEG)}</span>
							<span class="truncate">{n.NOMEPARC || ''}</span>
							<Icon nome="chevron-right" size={14} class="ml-auto text-fg-faint" />
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	{/each}
</Modal>

<NotaModal bind:nunota={nota} />

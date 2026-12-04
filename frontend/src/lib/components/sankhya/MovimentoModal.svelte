<script lang="ts">
	import Modal from '$lib/components/ui/Modal.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import NotaModal from './NotaModal.svelte';
	import { erroMsg } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import { executar, type ItemCarrinho } from '$lib/sankhya';

	/** Confirma e grava uma solicitação de compra ou uma requisição ao almoxarifado. */
	let {
		open = $bindable(false),
		tipo,
		itens = $bindable<ItemCarrinho[]>([]),
		ongravado
	}: {
		open?: boolean;
		tipo: 'solicitacao' | 'requisicao';
		itens?: ItemCarrinho[];
		ongravado?: () => void;
	} = $props();

	let observacao = $state('');
	let codcencus = $state('');
	let gravando = $state(false);
	let nota = $state<string | null>(null);

	const req = $derived(tipo === 'requisicao');
	const valido = $derived(itens.length > 0 && itens.every((i) => i.quantidade > 0));

	async function gravar() {
		gravando = true;
		try {
			const args: Record<string, unknown> = {
				itens: itens.map((i) => ({
					codprod: Number(i.produto.CODPROD),
					quantidade: Number(i.quantidade),
					...(i.produto.CODVOL ? { codvol: String(i.produto.CODVOL) } : {}),
					...(i.observacao.trim() ? { observacao: i.observacao.trim() } : {})
				}))
			};
			if (observacao.trim()) args.observacao = observacao.trim();
			if (codcencus.trim()) args.codcencus = Number(codcencus);
			const r = await executar<{ nunota: string; situacao: string }>(
				req ? 'requisitar_material' : 'criar_solicitacao_compra',
				args
			);
			toast(
				`${req ? 'Requisição' : 'Solicitação'} ${r.resultado.nunota} criada (${r.resultado.situacao}).`,
				'success',
				8000
			);
			open = false;
			observacao = '';
			nota = r.resultado.nunota;
			ongravado?.();
		} catch (e) {
			toast(erroMsg(e), 'error', 10000);
		} finally {
			gravando = false;
		}
	}
</script>

<Modal
	bind:open
	size="lg"
	title={req ? 'Requisitar ao almoxarifado' : 'Criar solicitação de compra'}
	subtitle={req
		? 'Grava a requisição no Sankhya, pendente de atendimento (não baixa estoque).'
		: 'Grava a solicitação no Sankhya, pendente de liberação.'}
>
	<div class="overflow-x-auto rounded-lg border border-line-soft">
		<table class="table">
			<thead
				><tr
					><th>Produto</th>{#if req}<th class="text-right">Disponível</th>{/if}<th class="w-28"
						>Qtd.</th
					><th>Obs. do item</th><th></th></tr
				></thead
			>
			<tbody>
				{#each itens as it, i (it.produto.CODPROD)}
					<tr>
						<td
							><span class="mono font-semibold">{it.produto.CODPROD}</span>
							{it.produto.DESCRPROD} <span class="text-fg-dim">({it.produto.CODVOL})</span></td
						>
						{#if req}
							<td
								class="num text-right"
								style:color={it.disponivel !== undefined && it.disponivel < it.quantidade
									? 'var(--red)'
									: ''}>{it.disponivel ?? '—'}</td
							>
						{/if}
						<td
							><input
								class="input num"
								type="number"
								min="0"
								step="any"
								bind:value={it.quantidade}
								aria-label="Quantidade"
							/></td
						>
						<td
							><input
								class="input"
								bind:value={it.observacao}
								aria-label="Observação do item"
							/></td
						>
						<td
							><button
								class="btn btn-ghost btn-icon"
								aria-label="Tirar"
								onclick={() => (itens = itens.filter((_, j) => j !== i))}
								><Icon nome="x" size={14} /></button
							></td
						>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	{#if req && itens.some((i) => i.disponivel !== undefined && i.disponivel < i.quantidade)}
		<p class="mt-2 text-[12.5px]" style="color: var(--yellow)">
			<Icon nome="alert" size={13} /> Há itens com quantidade maior que o disponível. Considere uma solicitação
			de compra.
		</p>
	{/if}
	<div class="mt-4 grid gap-4 sm:grid-cols-[1fr_200px]">
		<label class="block">
			<span class="field-label">{req ? 'Finalidade / solicitante' : 'Observação'}</span>
			<input class="input" bind:value={observacao} maxlength="500" />
		</label>
		<label class="block">
			<span class="field-label">Centro de resultado</span>
			<input class="input num" inputmode="numeric" bind:value={codcencus} placeholder="padrão" />
		</label>
	</div>
	{#snippet footer()}
		<button class="btn btn-ghost" onclick={() => (open = false)} disabled={gravando}
			>Cancelar</button
		>
		<button class="btn" onclick={gravar} disabled={gravando || !valido}>
			{#if gravando}<Icon nome="loader" size={15} class="spin" />{/if}
			Gravar no Sankhya
		</button>
	{/snippet}
</Modal>

<NotaModal bind:nunota={nota} />

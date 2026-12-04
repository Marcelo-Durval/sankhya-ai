<script lang="ts">
	import { onMount } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import EmptyState from '$lib/components/ui/EmptyState.svelte';
	import NotaModal from './NotaModal.svelte';
	import { erroMsg } from '$lib/format';
	import { executar, moeda, dataSankhya, STATUS_NOTA, type Nota } from '$lib/sankhya';

	/** Lista de notas de uma ferramenta listar_* com filtros e detalhe. */
	let {
		ferramenta,
		vazio = 'Nenhuma nota encontrada.',
		codprodInicial = ''
	}: { ferramenta: string; vazio?: string; codprodInicial?: string } = $props();

	let codprod = $state('');
	let codparc = $state('');
	let dataIni = $state('');
	let dataFim = $state('');
	let pendentes = $state(false);
	let notas = $state<Nota[] | null>(null);
	let tops = $state<string[]>([]);
	let temMais = $state(false);
	let erro = $state('');
	let carregando = $state(false);
	let aberta = $state<string | null>(null);

	const br = (iso: string) => (iso ? iso.split('-').reverse().join('/') : '');

	async function carregar(ev?: SubmitEvent) {
		ev?.preventDefault();
		carregando = true;
		erro = '';
		try {
			const args: Record<string, unknown> = { limite: 50, somente_pendentes: pendentes };
			if (codprod.trim()) args.codprod = Number(codprod);
			if (codparc.trim()) args.codparc = Number(codparc);
			if (dataIni) args.data_inicial = br(dataIni);
			if (dataFim) args.data_final = br(dataFim);
			const r = await executar<{ notas: Nota[]; tops: string[]; tem_mais?: boolean }>(
				ferramenta,
				args
			);
			notas = r.resultado.notas ?? [];
			tops = r.resultado.tops ?? [];
			temMais = !!r.resultado.tem_mais;
		} catch (e) {
			erro = erroMsg(e);
			notas = null;
		} finally {
			carregando = false;
		}
	}

	onMount(() => {
		codprod = codprodInicial;
		carregar();
	});
</script>

<form
	class="card card-pad mb-4 grid gap-3 sm:grid-cols-[1fr_1fr_auto_auto_auto_auto]"
	onsubmit={carregar}
>
	<label class="block">
		<span class="field-label">Produto (CODPROD)</span>
		<input class="input num" inputmode="numeric" bind:value={codprod} />
	</label>
	<label class="block">
		<span class="field-label">Parceiro (CODPARC)</span>
		<input class="input num" inputmode="numeric" bind:value={codparc} />
	</label>
	<label class="block">
		<span class="field-label">De</span>
		<input class="input" type="date" bind:value={dataIni} />
	</label>
	<label class="block">
		<span class="field-label">Até</span>
		<input class="input" type="date" bind:value={dataFim} />
	</label>
	<label class="flex items-end gap-2 pb-2.5 text-[13px] text-fg-muted">
		<input type="checkbox" bind:checked={pendentes} /> Só pendentes
	</label>
	<div class="flex items-end">
		<button class="btn" disabled={carregando}>
			{#if carregando}<Icon nome="loader" size={15} class="spin" />{:else}<Icon
					nome="filter"
					size={15}
				/>{/if}
			Filtrar
		</button>
	</div>
</form>

{#if erro}
	<div class="card card-pad text-[13.5px]" style="border-color: var(--red)">
		{erro}
	</div>
{:else if notas === null}
	<div class="card h-40 animate-pulse"></div>
{:else if !notas.length}
	<div class="card"><EmptyState icon="inbox" title={vazio} text="Ajuste os filtros." /></div>
{:else}
	<div class="card overflow-x-auto">
		<table class="table">
			<thead>
				<tr>
					<th>NUNOTA</th><th>Data</th><th>TOP</th><th>Parceiro</th><th>Situação</th><th
						class="text-right">Valor</th
					>
				</tr>
			</thead>
			<tbody>
				{#each notas as n (n.NUNOTA)}
					<tr class="click" onclick={() => (aberta = String(n.NUNOTA))}>
						<td class="mono font-semibold">{n.NUNOTA}</td>
						<td>{dataSankhya(n.DTNEG)}</td>
						<td class="mono">{n.CODTIPOPER}</td>
						<td>{n.CODPARC && n.CODPARC !== '0' ? `${n.CODPARC} · ${n.NOMEPARC ?? ''}` : '—'}</td>
						<td>
							{STATUS_NOTA[String(n.STATUSNOTA)] ?? n.STATUSNOTA ?? ''}
							{#if n.PENDENTE === 'S'}<span class="ml-1 text-[12px]" style="color: var(--yellow)"
									>· pendente</span
								>{/if}
						</td>
						<td class="num text-right">{moeda(Number(n.VLRNOTA ?? 0))}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<p class="mt-2 text-[12px] text-fg-faint">
		{notas.length} nota(s){temMais ? ' (há mais: refine os filtros)' : ''} · TOPs {tops.join(', ')} ·
		clique para ver os itens
	</p>
{/if}

<NotaModal bind:nunota={aberta} />

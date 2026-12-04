<script lang="ts">
	import Modal from '$lib/components/ui/Modal.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import { erroMsg } from '$lib/format';
	import { executar, moeda, numero, dataSankhya, STATUS_NOTA, type Nota } from '$lib/sankhya';

	/** Detalhe de uma nota do Sankhya (cabeçalho + itens), por NUNOTA. */
	let { nunota = $bindable<string | null>(null) }: { nunota?: string | null } = $props();

	let nota = $state<Nota | null>(null);
	let erro = $state('');
	let carregando = $state(false);
	let aberto = $state(false);

	$effect(() => {
		if (nunota) carregar(nunota);
	});

	async function carregar(n: string) {
		aberto = true;
		carregando = true;
		erro = '';
		nota = null;
		try {
			const r = await executar<Nota & { encontrada?: boolean }>('consultar_nota', { nunota: n });
			if (r.resultado.encontrada === false) erro = `Nota ${n} não encontrada.`;
			else nota = r.resultado;
		} catch (e) {
			erro = erroMsg(e);
		} finally {
			carregando = false;
		}
	}

	const n = (v: unknown) => Number(v ?? 0);
</script>

<Modal
	bind:open={aberto}
	size="lg"
	title={nota ? `Nota ${nota.NUNOTA}` : `Nota ${nunota ?? ''}`}
	subtitle={nota ? `TOP ${nota.CODTIPOPER}${nota.DESCROPER ? ' · ' + nota.DESCROPER : ''}` : ''}
	onclose={() => (nunota = null)}
>
	{#if carregando}
		<div class="flex items-center gap-2 py-8 text-fg-dim">
			<Icon nome="loader" size={16} class="spin" /> Consultando o Sankhya…
		</div>
	{:else if erro}
		<p class="py-6 text-red">{erro}</p>
	{:else if nota}
		<dl class="mb-4 grid grid-cols-2 gap-x-6 gap-y-2 text-[13.5px] sm:grid-cols-4">
			<div>
				<dt class="field-label">Data</dt>
				<dd>{dataSankhya(nota.DTNEG)}</dd>
			</div>
			<div>
				<dt class="field-label">Situação</dt>
				<dd>
					{STATUS_NOTA[String(nota.STATUSNOTA)] ?? nota.STATUSNOTA ?? '—'}{nota.PENDENTE === 'S'
						? ' · pendente'
						: ''}
				</dd>
			</div>
			<div class="col-span-2">
				<dt class="field-label">Parceiro</dt>
				<dd>
					{nota.CODPARC && nota.CODPARC !== '0' ? `${nota.CODPARC} · ${nota.NOMEPARC ?? ''}` : '—'}
				</dd>
			</div>
			<div>
				<dt class="field-label">Empresa</dt>
				<dd>{nota.CODEMP ?? '—'}</dd>
			</div>
			<div>
				<dt class="field-label">Valor</dt>
				<dd>{moeda(n(nota.VLRNOTA))}</dd>
			</div>
			<div class="col-span-2">
				<dt class="field-label">Observação</dt>
				<dd class="whitespace-pre-line">{nota.OBSERVACAO || '—'}</dd>
			</div>
		</dl>
		<div class="overflow-x-auto rounded-lg border border-line-soft">
			<table class="table">
				<thead>
					<tr>
						<th>#</th><th>Produto</th><th class="text-right">Qtd.</th><th class="text-right"
							>Entregue</th
						><th>Un.</th><th class="text-right">Total</th><th></th>
					</tr>
				</thead>
				<tbody>
					{#each nota.itens ?? [] as it (it.SEQUENCIA)}
						<tr>
							<td class="mono">{it.SEQUENCIA}</td>
							<td><span class="mono font-semibold">{it.CODPROD}</span> {it.DESCRPROD ?? ''}</td>
							<td class="num text-right">{numero(n(it.QTDNEG))}</td>
							<td class="num text-right">{numero(n(it.QTDENTREGUE))}</td>
							<td>{it.CODVOL ?? ''}</td>
							<td class="num text-right">{moeda(n(it.VLRTOT))}</td>
							<td>
								{#if it.PENDENTE === 'S'}<span class="text-[12px]" style="color: var(--yellow)"
										>pendente</span
									>{:else}<span class="text-[12px] text-teal-text">atendido</span>{/if}
							</td>
						</tr>
					{:else}
						<tr><td colspan="7" class="text-fg-dim">Sem itens.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</Modal>

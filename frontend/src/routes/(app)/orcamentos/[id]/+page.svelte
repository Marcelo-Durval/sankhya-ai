<script lang="ts">
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { pb } from '$lib/pocketbase';
	import { getPerfil } from '$lib/services/auth';
	import { erroMsg, formatarDataHora } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import { CONFIANCA, baixarCsv, moeda, numero, type Orcamento } from '$lib/sankhya';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import StatusBadge from '$lib/components/ui/StatusBadge.svelte';
	import ConfirmDialog from '$lib/components/ui/ConfirmDialog.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	let o = $state<Orcamento | null>(null);
	let erro = $state('');
	let apagar = $state(false);
	let inicio = Date.now();
	let agora = $state(Date.now());
	const tic = setInterval(() => (agora = Date.now()), 1000);

	const id = $derived(page.params.id ?? '');

	async function carregar(alvo: string) {
		try {
			o = await pb.collection('orcamentos').getOne<Orcamento>(alvo, { expand: 'usuario' });
			inicio = new Date(o.created.replace(' ', 'T')).getTime() || Date.now();
		} catch (e) {
			erro = erroMsg(e, 'Orçamento não encontrado.');
		}
	}

	$effect(() => {
		const alvo = id;
		if (!alvo) return;
		void carregar(alvo);
		pb.collection('orcamentos')
			.subscribe(alvo, (ev) => {
				if (ev.action === 'update') void carregar(alvo);
			})
			.catch(() => {});
		return () => {
			pb.collection('orcamentos')
				.unsubscribe(alvo)
				.catch(() => {});
		};
	});
	onDestroy(() => clearInterval(tic));

	const itens = $derived(o?.itens ?? []);
	const achados = $derived(itens.filter((i) => i.codprod).length);
	const decorrido = $derived(Math.max(0, Math.round((agora - inicio) / 1000)));

	async function abrirArquivo() {
		if (!o?.arquivo) return;
		try {
			const token = await pb.files.getToken();
			window.open(pb.files.getURL(o, o.arquivo, { token }), '_blank', 'noopener');
		} catch (e) {
			toast(erroMsg(e), 'error');
		}
	}

	function exportar() {
		if (!o) return;
		baixarCsv(`orcamento-${o.id}.csv`, [
			[
				'Item do orçamento',
				'Quantidade',
				'Unidade',
				'Valor unitário',
				'CODPROD',
				'Descrição Sankhya',
				'CODVOL',
				'Confiança',
				'Observação'
			],
			...itens.map((i) => [
				i.item_orcamento,
				i.quantidade ?? '',
				i.unidade ?? '',
				i.valor_unitario ?? '',
				i.codprod ?? '',
				i.descricao_sankhya ?? '',
				i.codvol ?? '',
				CONFIANCA[i.confianca ?? '']?.[0] ?? i.confianca ?? '',
				i.observacao ?? ''
			])
		]);
	}

	async function copiarCodigos() {
		const txt = itens
			.filter((i) => i.codprod)
			.map((i) => `${i.codprod}\t${i.quantidade ?? ''}`)
			.join('\n');
		await navigator.clipboard.writeText(txt);
		toast('Códigos e quantidades copiados.', 'success');
	}

	async function excluir() {
		if (!o) return;
		try {
			await pb.collection('orcamentos').delete(o.id);
			goto('/');
		} catch (e) {
			toast(erroMsg(e), 'error');
		}
	}

	const COR: Record<string, string> = {
		teal: 'var(--teal-text)',
		yellow: 'var(--yellow)',
		red: 'var(--red)',
		muted: 'var(--text-muted)'
	};
</script>

<svelte:head><title>{o?.titulo || 'Orçamento'} · Sankhya IA</title></svelte:head>

{#if erro}
	<PageHeader title="Orçamento" voltar="/" />
	<div class="card card-pad text-[14px]">{erro}</div>
{:else if !o}
	<div class="card h-48 animate-pulse"></div>
{:else}
	<PageHeader title={o.titulo || 'Orçamento'} voltar="/" fixo>
		{#snippet etiqueta()}<StatusBadge status={o!.status} />{/snippet}
		{#snippet actions()}
			{#if o!.status === 'concluido' && itens.length}
				<button class="btn btn-ghost btn-sm" onclick={copiarCodigos}
					><Icon nome="copy" size={14} /> Copiar códigos</button
				>
				<button class="btn btn-ghost btn-sm" onclick={exportar}
					><Icon nome="download" size={14} /> Planilha</button
				>
			{/if}
			{#if getPerfil() === 'admin'}
				<button class="btn btn-ghost btn-sm" onclick={() => (apagar = true)} aria-label="Excluir"
					><Icon nome="trash" size={14} /></button
				>
			{/if}
		{/snippet}
	</PageHeader>

	<div class="mb-4 flex flex-wrap gap-x-5 gap-y-1 text-[13px] text-fg-dim">
		<span>{formatarDataHora(o.created)}</span>
		<span>{o.modo === 'criar' ? 'Buscar e criar solicitação' : 'Só buscar códigos'}</span>
		{#if o.expand?.usuario?.nome}<span>por {o.expand.usuario.nome}</span>{:else if o.origem}<span
				>origem: {o.origem}</span
			>{/if}
		{#if o.ambiente === 'simulado'}<span style="color: var(--yellow)">Sankhya simulado</span>{/if}
		{#if o.arquivo}<button class="underline" onclick={abrirArquivo}>Ver arquivo enviado</button
			>{/if}
	</div>

	{#if o.status === 'processando'}
		<div class="card card-pad flex items-center gap-4">
			<Icon nome="loader" size={22} class="spin" />
			<div>
				<div class="text-[15px] font-semibold">
					A IA está lendo o orçamento e consultando o Sankhya…
				</div>
				<div class="text-[13px] text-fg-dim">
					{decorrido}s · pode levar alguns minutos em orçamentos grandes. Você pode sair desta tela:
					o resultado fica salvo.
				</div>
			</div>
		</div>
	{:else if o.status === 'erro'}
		<div class="card card-pad text-[14px]" style="border-color: var(--red)">
			<strong>Não foi possível processar.</strong>
			{o.erro}
		</div>
	{:else}
		{#if o.erro}
			<div class="card card-pad mb-4 text-[13.5px]" style="border-color: var(--yellow)">
				{o.erro}
			</div>
		{/if}

		{#each o.solicitacoes ?? [] as s (s.nunota)}
			<div
				class="card card-pad mb-4 flex flex-wrap items-center gap-3"
				style="border-color: rgba(var(--teal-rgb), .5)"
			>
				<Icon nome="circle-check" size={20} class="text-teal-text" />
				<div class="min-w-0 flex-1">
					<div class="text-[15px] font-semibold">
						Solicitação criada no Sankhya: NUNOTA <span class="mono">{s.nunota}</span>
					</div>
					<div class="text-[13px] text-fg-dim">
						{s.itens} item(ns) · {s.situacao}. Confira e libere no Sankhya.
					</div>
				</div>
			</div>
		{/each}

		<div class="grid gap-4 lg:grid-cols-4">
			<div class="card card-pad">
				<div class="label-caps">Itens</div>
				<div class="num text-[24px] font-bold">{itens.length}</div>
			</div>
			<div class="card card-pad">
				<div class="label-caps">Encontrados</div>
				<div class="num text-[24px] font-bold">{achados}</div>
			</div>
			<div class="card card-pad">
				<div class="label-caps">A conferir</div>
				<div class="num text-[24px] font-bold">
					{itens.filter((i) => i.confianca === 'media' || i.confianca === 'baixa').length}
				</div>
			</div>
			<div class="card card-pad">
				<div class="label-caps">Não encontrados</div>
				<div class="num text-[24px] font-bold">{itens.length - achados}</div>
			</div>
		</div>

		{#if itens.length}
			<div class="card mt-4 overflow-x-auto">
				<table class="table">
					<thead>
						<tr>
							<th>Item do orçamento</th>
							<th class="text-right">Qtd.</th>
							<th class="text-right">Vlr. unit.</th>
							<th>CODPROD</th>
							<th>Cadastro no Sankhya</th>
							<th>Confiança</th>
						</tr>
					</thead>
					<tbody>
						{#each itens as i, n (n)}
							{@const c = CONFIANCA[i.confianca ?? ''] ?? [i.confianca ?? '—', 'muted']}
							<tr>
								<td class="max-w-[320px]">
									<div class="text-[13.5px]">{i.item_orcamento}</div>
									{#if i.observacao}<div class="text-[12px] text-fg-dim">{i.observacao}</div>{/if}
								</td>
								<td class="num text-right whitespace-nowrap"
									>{numero(i.quantidade)} {i.unidade ?? ''}</td
								>
								<td class="num text-right whitespace-nowrap">{moeda(i.valor_unitario)}</td>
								<td class="mono font-semibold">{i.codprod ?? '—'}</td>
								<td class="max-w-[320px]">
									<div class="text-[13.5px]">
										{i.descricao_sankhya ?? ''}{#if i.codvol}<span class="text-fg-dim">
												· {i.codvol}</span
											>{/if}
									</div>
									{#if i.alternativas?.length}
										<div class="text-[12px] text-fg-dim">
											Alternativas: {i.alternativas
												.map((a) => `${a.codprod} ${a.descricao}`)
												.join(' · ')}
										</div>
									{/if}
								</td>
								<td
									><span
										class="text-[12.5px] font-semibold whitespace-nowrap"
										style="color:{COR[c[1]]}">{c[0]}</span
									></td
								>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}

		{#if o.resposta}
			<section class="card card-pad mt-4">
				<h2 class="heading mb-2 text-[15px] font-bold">Resumo da IA</h2>
				<p class="text-[14px] leading-relaxed whitespace-pre-wrap text-fg-muted">{o.resposta}</p>
				{#if o.uso}
					<p class="mt-3 text-[12px] text-fg-faint">
						Tokens: {o.uso.entrada ?? 0} de entrada · {o.uso.saida ?? 0} de saída · {o.uso.cache ??
							0} do cache
					</p>
				{/if}
			</section>
		{/if}
	{/if}

	{#if o.texto}
		<details class="card card-pad mt-4">
			<summary class="cursor-pointer text-[14px] font-medium">Texto enviado</summary>
			<pre class="mt-3 text-[12.5px] whitespace-pre-wrap text-fg-muted">{o.texto}</pre>
		</details>
	{/if}
{/if}

<ConfirmDialog
	bind:open={apagar}
	title="Excluir orçamento"
	text="Apaga o registro e o arquivo enviado desta aplicação. Nada muda no Sankhya."
	confirmLabel="Excluir"
	danger
	onconfirm={excluir}
/>

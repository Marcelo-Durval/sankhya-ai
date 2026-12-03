<script lang="ts">
	import { erroMsg } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import { executar, type Produto } from '$lib/sankhya';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import EmptyState from '$lib/components/ui/EmptyState.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	let termo = $state('');
	let somenteAtivos = $state(true);
	let buscando = $state(false);
	let produtos = $state<Produto[] | null>(null);
	let temMais = $state(false);
	let ambiente = $state('');

	const COLUNAS_FIXAS = ['CODPROD', 'DESCRPROD', 'REFERENCIA', 'REFFORN', 'MARCA', 'CODVOL'];
	const colunas = $derived.by(() => {
		const todas = new Set<string>();
		for (const p of produtos ?? []) Object.keys(p).forEach((k) => todas.add(k));
		const fixas = COLUNAS_FIXAS.filter((c) => todas.has(c));
		return [...fixas, ...[...todas].filter((c) => !fixas.includes(c) && c !== 'ATIVO')];
	});

	async function buscar(ev?: SubmitEvent) {
		ev?.preventDefault();
		if (!termo.trim()) return;
		buscando = true;
		try {
			const r = await executar<{ produtos: Produto[]; tem_mais?: boolean }>('buscar_produtos', {
				termo: termo.trim(),
				limite: 50,
				somente_ativos: somenteAtivos
			});
			produtos = r.resultado.produtos ?? [];
			temMais = !!r.resultado.tem_mais;
			ambiente = r.ambiente;
		} catch (e) {
			toast(erroMsg(e), 'error', 8000);
		} finally {
			buscando = false;
		}
	}

	async function copiar(v: unknown) {
		await navigator.clipboard.writeText(String(v ?? ''));
		toast(`Copiado: ${v}`, 'success', 2000);
	}
</script>

<svelte:head><title>Buscar produtos · Sankhya IA</title></svelte:head>

<PageHeader
	title="Buscar produtos"
	subtitle="Consulta direta ao cadastro de produtos do Sankhya: por descrição (todas as palavras), CODPROD ou referência do fornecedor."
/>

<form class="card card-pad mb-4 flex flex-wrap items-center gap-3" onsubmit={buscar}>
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
	<div class="card">
		<EmptyState
			icon="search"
			title="Nada encontrado"
			text="Tente menos palavras ou uma abreviação."
		/>
	</div>
{:else}
	<div class="card overflow-x-auto">
		<table class="table">
			<thead>
				<tr
					>{#each colunas as c (c)}<th>{c}</th>{/each}</tr
				>
			</thead>
			<tbody>
				{#each produtos as p, i (i)}
					<tr>
						{#each colunas as c (c)}
							<td class={c === 'CODPROD' ? 'mono font-semibold' : ''}>
								{#if c === 'CODPROD'}
									<button class="hover:underline" title="Copiar" onclick={() => copiar(p[c])}
										>{p[c]}</button
									>
								{:else}{p[c] ?? ''}{/if}
							</td>
						{/each}
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<p class="mt-2 text-[12px] text-fg-faint">
		{produtos.length} resultado(s){temMais ? ' — há mais; refine a busca' : ''}{ambiente ===
		'simulado'
			? ' · catálogo simulado (configure o Sankhya em Configurações)'
			: ''}
	</p>
{/if}

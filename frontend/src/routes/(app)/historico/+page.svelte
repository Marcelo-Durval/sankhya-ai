<script lang="ts">
	import { onMount } from 'svelte';
	import { pb } from '$lib/pocketbase';
	import { erroMsg, formatarDataHora } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import EmptyState from '$lib/components/ui/EmptyState.svelte';

	type Evento = {
		id: string;
		ator: string;
		acao: string;
		entidade: string;
		entidade_id: string;
		detalhe: Record<string, unknown> | null;
		created: string;
	};

	const ROTULO: Record<string, string> = {
		criar_solicitacao_compra: 'Solicitação criada',
		requisitar_material: 'Requisição criada',
		cadastrar_produto: 'Produto cadastrado',
		'modo.gravacao': 'Gravação liberada',
		'modo.somente_leitura': 'Voltou para somente leitura',
		'orcamento.processar': 'Orçamento processado',
		'config.salvar': 'Configuração alterada',
		'chave.criar': 'Chave criada'
	};

	let eventos = $state<Evento[]>([]);
	let pagina = $state(1);
	let total = $state(0);
	let carregando = $state(true);

	async function carregar(p = 1) {
		carregando = true;
		try {
			const r = await pb.collection('auditoria').getList<Evento>(p, 50, { sort: '-created' });
			eventos = r.items;
			pagina = r.page;
			total = r.totalPages;
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			carregando = false;
		}
	}
	onMount(() => carregar());

	function detalhe(e: Evento): string {
		const d = e.detalhe ?? {};
		const partes: string[] = [];
		if (d.origem) partes.push(`via ${String(d.origem)}`);
		const res = d.resultado as { nunota?: string } | undefined;
		if (res?.nunota) partes.push(`NUNOTA ${res.nunota}`);
		if (d.ambiente === 'simulado') partes.push('simulado');
		if (Array.isArray(d.nunotas) && d.nunotas.length) partes.push(`NUNOTA ${d.nunotas.join(', ')}`);
		if (d.itens !== undefined) partes.push(`${d.itens} itens`);
		if (Array.isArray(d.campos)) partes.push(d.campos.join(', '));
		if (d.nome) partes.push(String(d.nome));
		if (d.ok === false && d.erro) partes.push(`erro: ${d.erro}`);
		return partes.join(' · ');
	}
</script>

<svelte:head><title>Histórico · Sankhya IA</title></svelte:head>

<PageHeader
	title="Histórico"
	subtitle="Tudo o que foi criado no Sankhya e as mudanças de configuração, com quem fez e por qual caminho (tela, IA, MCP ou API)."
/>

<div class="card overflow-x-auto">
	{#if carregando}
		<div class="h-40 animate-pulse"></div>
	{:else if !eventos.length}
		<EmptyState icon="history" title="Nada registrado ainda" />
	{:else}
		<table class="table">
			<thead><tr><th>Quando</th><th>Quem</th><th>O quê</th><th>Detalhe</th></tr></thead>
			<tbody>
				{#each eventos as e (e.id)}
					<tr>
						<td class="whitespace-nowrap text-fg-dim">{formatarDataHora(e.created)}</td>
						<td>{e.ator || '—'}</td>
						<td class="whitespace-nowrap">
							{#if e.entidade === 'orcamentos' && e.entidade_id}
								<a class="underline" href="/orcamentos/{e.entidade_id}"
									>{ROTULO[e.acao] ?? e.acao}</a
								>
							{:else}{ROTULO[e.acao] ?? e.acao}{/if}
						</td>
						<td class="text-[13px] text-fg-muted">{detalhe(e)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}
</div>
{#if total > 1}
	<div class="mt-3 flex justify-end gap-2">
		<button class="btn btn-ghost btn-sm" disabled={pagina <= 1} onclick={() => carregar(pagina - 1)}
			>Anterior</button
		>
		<span class="self-center text-[13px] text-fg-dim">{pagina} / {total}</span>
		<button
			class="btn btn-ghost btn-sm"
			disabled={pagina >= total}
			onclick={() => carregar(pagina + 1)}>Próxima</button
		>
	</div>
{/if}

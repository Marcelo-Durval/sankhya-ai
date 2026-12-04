<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import ListaNotas from '$lib/components/sankhya/ListaNotas.svelte';

	const ABAS = [
		['pedidos', 'Pedidos de compra', 'listar_pedidos_compra', 'Nenhum pedido de compra'],
		['solicitacoes', 'Solicitações de compra', 'listar_solicitacoes_compra', 'Nenhuma solicitação']
	] as const;
	const aba = $derived(ABAS.find(([k]) => k === page.url.searchParams.get('aba')) ?? ABAS[0]);
	const codprod = $derived(page.url.searchParams.get('codprod') ?? '');
</script>

<svelte:head><title>Compras · Sankhya IA</title></svelte:head>

<PageHeader
	title="Compras"
	subtitle="Pedidos e solicitações de compra do Sankhya: quem pediu, a quem, o que já chegou e o que está pendente."
/>

<div class="abas" role="tablist">
	{#each ABAS as [k, r] (k)}
		<button
			role="tab"
			class="aba"
			aria-selected={aba[0] === k}
			onclick={() =>
				goto(`?aba=${k}${codprod ? '&codprod=' + codprod : ''}`, {
					replaceState: true,
					noScroll: true
				})}>{r}</button
		>
	{/each}
</div>

{#key aba[0]}
	<ListaNotas ferramenta={aba[2]} vazio={aba[3]} codprodInicial={codprod} />
{/key}

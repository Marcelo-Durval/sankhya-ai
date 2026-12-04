<script lang="ts">
	import { page } from '$app/state';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import ListaNotas from '$lib/components/sankhya/ListaNotas.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import { podeGravar } from '$lib/sankhya';
</script>

<svelte:head><title>Requisições · Sankhya IA</title></svelte:head>

<PageHeader
	title="Requisições ao almoxarifado"
	subtitle="Requisições de material lançadas no Sankhya. Para requisitar, escolha os produtos em Produtos e estoque."
>
	{#snippet actions()}
		{#if podeGravar('requisicao_material')}
			<a class="btn" href="/produtos"><Icon nome="plus" size={15} /> Nova requisição</a>
		{/if}
	{/snippet}
</PageHeader>

<ListaNotas
	ferramenta="listar_requisicoes"
	vazio="Nenhuma requisição"
	codprodInicial={page.url.searchParams.get('codprod') ?? ''}
/>

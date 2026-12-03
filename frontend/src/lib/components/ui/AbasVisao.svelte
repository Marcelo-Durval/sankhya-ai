<script lang="ts">
	/** Abas de navegação entre visões de uma mesma tela (ex.: por documento × por item). */
	let {
		abas,
		ativa,
		rotulo = 'Visões'
	}: {
		abas: { id: string; href: string; rotulo: string }[];
		ativa: string;
		rotulo?: string;
	} = $props();
</script>

<nav class="abas" aria-label={rotulo}>
	{#each abas as a (a.id)}
		<a href={a.href} class="aba" aria-current={ativa === a.id ? 'page' : undefined}>{a.rotulo}</a>
	{/each}
</nav>

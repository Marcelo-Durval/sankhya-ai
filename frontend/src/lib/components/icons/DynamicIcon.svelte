<script lang="ts">
	import { componenteIcone } from './icon-registry';

	let {
		nome = '',
		size = 18,
		class: className = ''
	}: { nome?: string | null; size?: number; class?: string } = $props();

	const Icone = $derived(componenteIcone(nome));
</script>

{#if Icone}
	<Icone {size} class={className} />
{/if}

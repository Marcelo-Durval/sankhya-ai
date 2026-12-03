<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		label,
		hint = '',
		error = '',
		required = false,
		children
	}: {
		label: string;
		hint?: string;
		error?: string;
		required?: boolean;
		children?: Snippet;
	} = $props();
</script>

<label class="block">
	<span class="field-label"
		>{label}{#if required}<span class="text-red"> *</span>{/if}</span
	>
	{@render children?.()}
	{#if error}<p class="mt-1.5 text-[12px] text-red">{error}</p>
	{:else if hint}<p class="field-hint">{hint}</p>{/if}
</label>

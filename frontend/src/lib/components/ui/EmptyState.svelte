<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	let {
		icon = 'package',
		title,
		text = '',
		children
	}: { icon?: string; title: string; text?: string; children?: Snippet } = $props();
</script>

<div class="flex flex-col items-center gap-2 px-6 py-12 text-center">
	<div class="flex h-12 w-12 items-center justify-center rounded-2xl bg-surface-5 text-fg-dim">
		<Icon nome={icon} size={22} />
	</div>
	<p class="heading text-[15px] font-bold">{title}</p>
	{#if text}<p class="max-w-sm text-[13px] text-fg-dim">{text}</p>{/if}
	{#if children}<div class="mt-2">{@render children()}</div>{/if}
</div>

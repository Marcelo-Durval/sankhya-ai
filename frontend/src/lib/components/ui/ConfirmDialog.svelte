<script lang="ts">
	import type { Snippet } from 'svelte';
	import Modal from './Modal.svelte';

	let {
		open = $bindable(false),
		title = 'Confirmar',
		text = '',
		confirmLabel = 'Confirmar',
		danger = false,
		loading = false,
		disabled = false,
		onconfirm,
		children
	}: {
		children?: Snippet;
		open?: boolean;
		title?: string;
		text?: string;
		confirmLabel?: string;
		danger?: boolean;
		loading?: boolean;
		disabled?: boolean;
		onconfirm: () => void | Promise<void>;
	} = $props();
</script>

<Modal bind:open {title} size="sm">
	<p class="text-[14px] leading-relaxed text-fg-muted">{text}</p>
	{@render children?.()}
	{#snippet footer()}
		<button class="btn btn-ghost" onclick={() => (open = false)} disabled={loading}>Cancelar</button
		>
		<button
			class="btn {danger ? 'btn-danger' : ''}"
			onclick={() => onconfirm()}
			disabled={loading || disabled}
		>
			{confirmLabel}
		</button>
	{/snippet}
</Modal>

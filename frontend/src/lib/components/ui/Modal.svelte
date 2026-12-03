<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	let {
		open = $bindable(false),
		title = '',
		subtitle = '',
		size = 'md',
		children,
		footer,
		onclose
	}: {
		open?: boolean;
		title?: string;
		subtitle?: string;
		size?: 'sm' | 'md' | 'lg' | 'xl';
		children?: Snippet;
		footer?: Snippet;
		onclose?: () => void;
	} = $props();

	const largura = { sm: 'max-w-md', md: 'max-w-xl', lg: 'max-w-3xl', xl: 'max-w-5xl' };

	function fechar() {
		open = false;
		onclose?.();
	}
</script>

<svelte:window onkeydown={(e) => open && e.key === 'Escape' && fechar()} />

{#if open}
	<div
		class="fixed inset-0 z-[90] flex items-end justify-center bg-black/60 backdrop-blur-[2px] sm:items-center sm:p-6"
		role="presentation"
		onmousedown={(e) => e.target === e.currentTarget && fechar()}
	>
		<div
			class={`card flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-b-none shadow-2xl sm:rounded-b-[18px] ${largura[size]}`}
			style="background: var(--surface); box-shadow: 0 30px 80px -20px rgba(0,0,0,.6)"
			role="dialog"
			aria-modal="true"
			aria-label={title}
		>
			<header class="flex items-start justify-between gap-3 border-b border-line-soft px-5 py-4">
				<div class="min-w-0">
					<h2 class="heading truncate text-[17px] font-bold">{title}</h2>
					{#if subtitle}<p class="mt-0.5 text-[12.5px] text-fg-dim">{subtitle}</p>{/if}
				</div>
				<button class="btn btn-ghost btn-icon shrink-0" onclick={fechar} aria-label="Fechar">
					<Icon nome="x" size={16} />
				</button>
			</header>
			<div class="min-h-0 flex-1 overflow-y-auto px-5 py-4">{@render children?.()}</div>
			{#if footer}
				<footer
					class="flex flex-wrap items-center justify-end gap-2 border-t border-line-soft px-5 py-3.5 pb-[max(0.875rem,env(safe-area-inset-bottom))]"
				>
					{@render footer()}
				</footer>
			{/if}
		</div>
	</div>
{/if}

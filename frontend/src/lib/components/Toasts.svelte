<script lang="ts">
	import { appState } from '$lib/state.svelte';
	import { hideToast } from '$lib/services/toast';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	const estilos: Record<string, { cor: string; icone: string }> = {
		success: { cor: 'var(--teal)', icone: 'circle-check' },
		error: { cor: 'var(--red)', icone: 'circle-alert' },
		warning: { cor: 'var(--yellow)', icone: 'alert' },
		info: { cor: 'var(--blue)', icone: 'info' }
	};
</script>

<div
	class="pointer-events-none fixed inset-x-0 top-4 z-[9999] flex flex-col items-center gap-2 px-4"
>
	{#each appState.toasts as t (t.id)}
		{@const e = estilos[t.type] ?? estilos.info}
		<div
			class="pointer-events-auto flex max-w-md items-center gap-2.5 rounded-xl border border-line px-4 py-3 text-[13.5px] font-medium shadow-2xl"
			style="background: var(--surface); border-left: 3px solid {e.cor}"
			role="status"
		>
			<span style="color:{e.cor}"><Icon nome={e.icone} size={17} /></span>
			<span class="min-w-0 break-words">{t.message}</span>
			<button
				class="ml-1 text-fg-dim hover:text-fg"
				onclick={() => hideToast(t.id)}
				aria-label="Fechar"
			>
				<Icon nome="x" size={14} />
			</button>
		</div>
	{/each}
</div>

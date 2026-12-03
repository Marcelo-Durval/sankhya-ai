<script lang="ts" module>
	export type Opcao = { valor: string; rotulo: string; detalhe?: string; desativada?: boolean };
</script>

<script lang="ts">
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	/**
	 * Seleção com busca (fornecedor, cliente, produto…): digite parte do nome, código ou documento,
	 * escolha com o mouse ou com as setas + Enter. Esc fecha.
	 */
	let {
		value = $bindable(''),
		opcoes,
		placeholder = 'Buscar…',
		vazio = '',
		disabled = false,
		ariaLabel = '',
		onchange
	}: {
		value?: string;
		opcoes: Opcao[];
		placeholder?: string;
		/** rótulo da opção "nenhum" (vazio = sem essa opção) */
		vazio?: string;
		disabled?: boolean;
		ariaLabel?: string;
		onchange?: (valor: string) => void;
	} = $props();

	let aberto = $state(false);
	let termo = $state('');
	let sel = $state(0);
	let campo = $state<HTMLInputElement | null>(null);
	let lista = $state<HTMLDivElement | null>(null);
	const idLista = `sb-${Math.random().toString(36).slice(2, 9)}`;

	const norm = (s: string) => s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
	const atual = $derived(opcoes.find((o) => o.valor === value));
	const filtradas = $derived.by(() => {
		const q = norm(termo.trim());
		const base = q
			? opcoes.filter((o) =>
					q.split(/\s+/).every((p) => norm(`${o.rotulo} ${o.detalhe ?? ''}`).includes(p))
				)
			: opcoes;
		const lim = base.slice(0, 80);
		return vazio && !q ? [{ valor: '', rotulo: vazio }, ...lim] : lim;
	});

	function abrir() {
		if (disabled) return;
		aberto = true;
		termo = '';
		sel = Math.max(
			0,
			filtradas.findIndex((o) => o.valor === value)
		);
	}
	function escolher(o: Opcao | undefined) {
		if (!o || o.desativada) return;
		value = o.valor;
		aberto = false;
		termo = '';
		campo?.blur();
		onchange?.(o.valor);
	}
	function tecla(e: KeyboardEvent) {
		if (!aberto && (e.key === 'ArrowDown' || e.key === 'Enter')) {
			e.preventDefault();
			abrir();
			return;
		}
		if (e.key === 'Escape') {
			aberto = false;
			campo?.blur();
		} else if (e.key === 'ArrowDown') {
			e.preventDefault();
			sel = Math.min(sel + 1, filtradas.length - 1);
			rolar();
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			sel = Math.max(sel - 1, 0);
			rolar();
		} else if (e.key === 'Enter') {
			e.preventDefault();
			escolher(filtradas[sel]);
		} else if (e.key === 'Tab') aberto = false;
	}
	function rolar() {
		queueMicrotask(() =>
			(lista?.children[sel] as HTMLElement | undefined)?.scrollIntoView({ block: 'nearest' })
		);
	}
</script>

<div class="relative">
	<input
		bind:this={campo}
		class="input pr-8 {aberto ? '' : 'cursor-pointer'}"
		role="combobox"
		aria-expanded={aberto}
		aria-controls={idLista}
		aria-autocomplete="list"
		aria-label={ariaLabel || placeholder}
		{disabled}
		placeholder={aberto ? atual?.rotulo || placeholder : vazio || placeholder}
		value={aberto ? termo : (atual?.rotulo ?? '')}
		oninput={(e) => {
			termo = e.currentTarget.value;
			sel = 0;
			aberto = true;
		}}
		onfocus={abrir}
		onclick={() => !aberto && abrir()}
		onblur={() => setTimeout(() => (aberto = false), 150)}
		onkeydown={tecla}
		autocomplete="off"
	/>
	<span class="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 text-fg-faint">
		<Icon nome={aberto ? 'search' : 'chevron-down'} size={14} />
	</span>
	{#if aberto}
		<div
			bind:this={lista}
			class="absolute right-0 left-0 z-50 mt-1 max-h-[280px] overflow-y-auto rounded-lg border border-line bg-surface py-1 shadow-xl"
			role="listbox"
			id={idLista}
		>
			{#each filtradas as o, i (o.valor + i)}
				<button
					type="button"
					role="option"
					aria-selected={o.valor === value}
					disabled={o.desativada}
					class="flex w-full items-baseline gap-2 px-3 py-1.5 text-left text-[13px] {i === sel
						? 'bg-accent-soft'
						: ''} {o.valor === value ? 'font-semibold text-accent' : ''} {o.desativada
						? 'cursor-not-allowed opacity-45'
						: ''}"
					onmousedown={(e) => e.preventDefault()}
					onmouseenter={() => (sel = i)}
					onclick={() => escolher(o)}
				>
					<span class="min-w-0 flex-1 truncate {o.valor === '' ? 'text-fg-dim' : ''}"
						>{o.rotulo}</span
					>
					{#if o.detalhe}<span class="shrink-0 text-[11.5px] text-fg-dim">{o.detalhe}</span>{/if}
				</button>
			{:else}
				<p class="px-3 py-2 text-[13px] text-fg-dim">Nada encontrado.</p>
			{/each}
		</div>
	{/if}
</div>

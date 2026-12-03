<script lang="ts">
	import { palettesFor, CUSTOM_BASES, CUSTOM_ID, type Palette } from '$lib/themes';
	import { theme, setTheme, setCustomTheme } from '$lib/theme.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	const claros = palettesFor('light');
	const escuros = palettesFor('dark');
	let cor = $state(theme.customAccent);
	let modoCustom = $state<'light' | 'dark'>(theme.mode);
	const baseCustom = $derived(CUSTOM_BASES[modoCustom]);
</script>

{#snippet grupo(titulo: string, icone: string, lista: Palette[])}
	<div
		class="mono mb-2.5 flex items-center gap-1.5 text-[10px] font-semibold tracking-[0.16em] text-fg-dim uppercase"
	>
		<Icon nome={icone} size={12} />{titulo}
	</div>
	<div class="mb-6 grid grid-cols-2 gap-3 sm:grid-cols-3">
		{#each lista as t (t.id)}
			{@const ativo = theme.id === t.id}
			<button
				class="relative overflow-hidden rounded-2xl border text-left transition"
				style="background:{t.preview.bg};border-color:{ativo
					? 'var(--accent)'
					: 'var(--border)'};box-shadow:{ativo ? '0 0 0 2px rgba(var(--accent-rgb),.3)' : 'none'}"
				onclick={() => setTheme(t.id)}
				aria-pressed={ativo}
			>
				<div class="flex gap-1.5 p-3 pb-2">
					<span class="h-9 flex-1 rounded-lg" style="background:{t.preview.surface}"></span>
					<span class="h-9 w-9 rounded-lg" style="background:{t.preview.accent}"></span>
				</div>
				<div class="px-3 pb-3 text-[13px] font-bold" style="color:{t.preview.text}">{t.name}</div>
				{#if ativo}
					<span
						class="absolute top-2 right-2 flex h-5 w-5 items-center justify-center rounded-full bg-accent text-accent-ink"
						><Icon nome="check" size={12} /></span
					>
				{/if}
			</button>
		{/each}
	</div>
{/snippet}

{@render grupo('Modo claro', 'sun', claros)}
{@render grupo('Modo escuro', 'moon', escuros)}

<div
	class="mono mb-2.5 flex items-center gap-1.5 text-[10px] font-semibold tracking-[0.16em] text-fg-dim uppercase"
>
	<Icon nome="palette" size={12} /> Personalizado
</div>
<div
	class="flex flex-wrap items-center gap-4 rounded-2xl border p-4"
	style="background:{baseCustom.preview.bg};border-color:{theme.id === CUSTOM_ID
		? 'var(--accent)'
		: 'var(--border)'}"
>
	<div class="flex overflow-hidden rounded-lg border border-line text-[12px] font-semibold">
		<button
			class="px-3 py-1.5"
			style="background:{modoCustom === 'light' ? '#ffffff' : 'transparent'};color:{modoCustom ===
			'light'
				? '#111'
				: baseCustom.preview.text}"
			onclick={() => (modoCustom = 'light')}>Claro</button
		>
		<button
			class="px-3 py-1.5"
			style="background:{modoCustom === 'dark' ? '#26262b' : 'transparent'};color:{baseCustom
				.preview.text}"
			onclick={() => (modoCustom = 'dark')}>Escuro</button
		>
	</div>
	<label
		class="flex items-center gap-2.5 text-[13px] font-semibold"
		style="color:{baseCustom.preview.text}"
	>
		Cor de destaque
		<input
			type="color"
			bind:value={cor}
			class="h-9 w-14 cursor-pointer rounded-lg border-0 bg-transparent p-0"
		/>
		<span class="mono text-[12px] opacity-70">{cor}</span>
	</label>
	<button class="btn btn-sm ml-auto" onclick={() => setCustomTheme(modoCustom, cor)}>
		{theme.id === CUSTOM_ID ? 'Atualizar tema' : 'Aplicar tema'}
	</button>
</div>

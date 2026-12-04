<script lang="ts">
	import Modal from '$lib/components/ui/Modal.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import { erroMsg } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import { executar, type Produto } from '$lib/sankhya';

	/** Cadastra um produto novo no Sankhya (confere duplicados antes). */
	let {
		open = $bindable(false),
		descricaoInicial = '',
		oncadastrado
	}: {
		open?: boolean;
		descricaoInicial?: string;
		oncadastrado?: (codprod: string) => void;
	} = $props();

	let f = $state({
		descricao: '',
		codvol: '',
		codgrupoprod: '',
		referencia: '',
		refforn: '',
		marca: '',
		ncm: ''
	});
	let existentes = $state<Produto[] | null>(null);
	let gravando = $state(false);

	$effect(() => {
		if (open) {
			f = {
				descricao: descricaoInicial.toUpperCase(),
				codvol: '',
				codgrupoprod: '',
				referencia: '',
				refforn: '',
				marca: '',
				ncm: ''
			};
			existentes = null;
		}
	});

	async function gravar(forcar = false) {
		gravando = true;
		try {
			const args: Record<string, unknown> = { descricao: f.descricao.trim() };
			for (const [k, v] of Object.entries(f)) if (k !== 'descricao' && v.trim()) args[k] = v.trim();
			if (forcar) args.forcar = true;
			const r = await executar<{ cadastrado: boolean; codprod?: string; existentes?: Produto[] }>(
				'cadastrar_produto',
				args
			);
			if (!r.resultado.cadastrado) {
				existentes = r.resultado.existentes ?? [];
				return;
			}
			toast(`Produto ${r.resultado.codprod} cadastrado no Sankhya.`, 'success', 8000);
			open = false;
			oncadastrado?.(String(r.resultado.codprod));
		} catch (e) {
			toast(erroMsg(e), 'error', 10000);
		} finally {
			gravando = false;
		}
	}
</script>

<Modal
	bind:open
	size="md"
	title="Cadastrar produto no Sankhya"
	subtitle="Antes de gravar, a aplicação procura produtos com a mesma descrição ou referência."
>
	<div class="grid gap-4">
		<label class="block">
			<span class="field-label">Descrição<span class="text-red"> *</span></span>
			<input
				class="input"
				bind:value={f.descricao}
				maxlength="120"
				style="text-transform: uppercase"
			/>
			<span class="field-hint">Siga o padrão do cadastro: tipo, medida, material, acabamento.</span>
		</label>
		<div class="grid gap-4 sm:grid-cols-2">
			<label class="block"
				><span class="field-label">Unidade (CODVOL)</span><input
					class="input"
					bind:value={f.codvol}
					maxlength="6"
					placeholder="padrão das Configurações"
				/></label
			>
			<label class="block"
				><span class="field-label">Grupo (CODGRUPOPROD)</span><input
					class="input num"
					inputmode="numeric"
					bind:value={f.codgrupoprod}
					placeholder="padrão das Configurações"
				/></label
			>
			<label class="block"
				><span class="field-label">Referência</span><input
					class="input"
					bind:value={f.referencia}
				/></label
			>
			<label class="block"
				><span class="field-label">Código no fornecedor</span><input
					class="input"
					bind:value={f.refforn}
				/></label
			>
			<label class="block"
				><span class="field-label">Marca</span><input class="input" bind:value={f.marca} /></label
			>
			<label class="block"
				><span class="field-label">NCM</span><input class="input num" bind:value={f.ncm} /></label
			>
		</div>
		{#if existentes}
			<div class="rounded-lg border p-3 text-[13px]" style="border-color: var(--yellow)">
				<p class="mb-2 font-semibold">
					<Icon nome="alert" size={13} /> Já existe produto parecido. Use o existente:
				</p>
				<ul class="grid gap-1">
					{#each existentes as p (p.CODPROD)}
						<li>
							<span class="mono font-semibold">{p.CODPROD}</span>
							{p.DESCRPROD} <span class="text-fg-dim">{p.REFERENCIA ?? ''}</span>
						</li>
					{/each}
				</ul>
			</div>
		{/if}
	</div>
	{#snippet footer()}
		<button class="btn btn-ghost" onclick={() => (open = false)} disabled={gravando}
			>Cancelar</button
		>
		{#if existentes}
			<button class="btn btn-danger" onclick={() => gravar(true)} disabled={gravando}
				>Cadastrar mesmo assim</button
			>
		{:else}
			<button class="btn" onclick={() => gravar()} disabled={gravando || !f.descricao.trim()}>
				{#if gravando}<Icon nome="loader" size={15} class="spin" />{/if} Cadastrar
			</button>
		{/if}
	{/snippet}
</Modal>

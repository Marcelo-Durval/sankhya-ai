<script lang="ts">
	import { podeGravar } from '$lib/sankhya';
	import { onMount, onDestroy } from 'svelte';
	import { goto } from '$app/navigation';
	import { pb } from '$lib/pocketbase';
	import { appState } from '$lib/state.svelte';
	import { getPerfil } from '$lib/services/auth';
	import { podeEscrever } from '$lib/config/app';
	import { erroMsg, formatarDataHora } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import type { Orcamento } from '$lib/sankhya';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import StatusBadge from '$lib/components/ui/StatusBadge.svelte';
	import EmptyState from '$lib/components/ui/EmptyState.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	const escreve = $derived(podeEscrever(getPerfil()) && podeGravar('solicitacao_compra'));

	let texto = $state('');
	let instrucoes = $state('');
	let modo = $state<'buscar' | 'criar'>('buscar');
	let arquivo = $state<File | null>(null);
	let arrastando = $state(false);
	let enviando = $state(false);
	let iaConfigurada = $state(true);

	let lista = $state<Orcamento[]>([]);
	let carregando = $state(true);
	let soMeus = $state(false);

	const ACEITOS = '.pdf,.png,.jpg,.jpeg,.webp,.gif,.txt,.csv';

	async function carregar() {
		try {
			const filtro =
				soMeus && appState.usuario?.id
					? pb.filter('usuario = {:u}', { u: appState.usuario.id })
					: '';
			const r = await pb.collection('orcamentos').getList<Orcamento>(1, 30, {
				sort: '-created',
				filter: filtro,
				fields:
					'id,collectionId,collectionName,titulo,modo,status,ambiente,itens,solicitacoes,created,origem,expand.usuario.nome',
				expand: 'usuario'
			});
			lista = r.items;
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			carregando = false;
		}
	}

	onMount(async () => {
		void carregar();
		pb.collection('orcamentos')
			.subscribe('*', () => void carregar())
			.catch(() => {});
		try {
			const st = await pb.send('/api/sankhya/status', {});
			iaConfigurada = !!st?.ia?.configurada;
		} catch {
			// segue; o envio mostra o erro
		}
	});
	onDestroy(() => {
		pb.collection('orcamentos')
			.unsubscribe('*')
			.catch(() => {});
	});

	function escolher(f: File | null | undefined) {
		if (!f) return;
		if (f.size > 20 * 1024 * 1024) {
			toast('O arquivo pode ter até 20 MB.', 'warning');
			return;
		}
		arquivo = f;
	}

	async function enviar(ev: SubmitEvent) {
		ev.preventDefault();
		if (!texto.trim() && !arquivo) {
			toast('Cole o texto do orçamento ou anexe o arquivo.', 'warning');
			return;
		}
		enviando = true;
		try {
			const fd = new FormData();
			fd.append('texto', texto);
			fd.append('instrucoes', instrucoes);
			fd.append('modo', modo);
			if (arquivo) fd.append('arquivo', arquivo);
			const r = await pb.send<Orcamento>('/api/sankhya/orcamentos', { method: 'POST', body: fd });
			texto = '';
			instrucoes = '';
			arquivo = null;
			goto(`/orcamentos/${r.id}`);
		} catch (e) {
			toast(erroMsg(e), 'error', 8000);
		} finally {
			enviando = false;
		}
	}

	function resumo(o: Orcamento): string {
		const itens = o.itens ?? [];
		if (o.status !== 'concluido') return '';
		const achados = itens.filter((i) => i.codprod).length;
		let s = `${achados}/${itens.length} encontrados`;
		const n = (o.solicitacoes ?? []).map((x) => x.nunota).filter(Boolean);
		if (n.length) s += ` · NUNOTA ${n.join(', ')}`;
		return s;
	}
</script>

<svelte:head><title>Orçamentos com IA · Sankhya IA</title></svelte:head>

<PageHeader
	title="Orçamentos com IA"
	subtitle="Envie um orçamento (texto, PDF ou foto). A IA procura cada item no cadastro do Sankhya e devolve os códigos; no modo criar, já lança a solicitação de compra, que fica pendente para você liberar no Sankhya."
/>

<div class="grid gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
	<form class="card card-pad grid content-start gap-4" onsubmit={enviar}>
		{#if !iaConfigurada}
			<div class="rounded-lg border px-3 py-2 text-[13px]" style="border-color: var(--yellow)">
				A chave da API da Anthropic ainda não foi cadastrada.
				{#if getPerfil() === 'admin'}<a class="underline" href="/configuracoes?aba=ia">Cadastrar</a
					>{:else}Peça ao administrador.{/if}
			</div>
		{/if}
		<label class="block">
			<span class="field-label">Texto do orçamento</span>
			<textarea
				class="input min-h-[180px] font-mono text-[13px]"
				bind:value={texto}
				placeholder={'Ex.:\n100 PARAFUSO SEXTAVADO M8X30 ZINCADO  R$ 0,45\n10 RL CABO FLEXIVEL 2,5MM AZUL\n...'}
			></textarea>
		</label>

		<div
			class="flex flex-wrap items-center gap-3 rounded-xl border border-dashed p-4 {arrastando
				? 'border-accent bg-[rgba(var(--accent-rgb),.06)]'
				: 'border-line-soft'}"
			role="region"
			aria-label="Arquivo do orçamento"
			ondragover={(e) => (e.preventDefault(), (arrastando = true))}
			ondragleave={() => (arrastando = false)}
			ondrop={(e) => {
				e.preventDefault();
				arrastando = false;
				escolher(e.dataTransfer?.files?.[0]);
			}}
		>
			<Icon nome="paperclip" size={16} />
			{#if arquivo}
				<span class="min-w-0 flex-1 truncate text-[13px] font-medium">{arquivo.name}</span>
				<button type="button" class="btn btn-ghost btn-sm" onclick={() => (arquivo = null)}
					>Remover</button
				>
			{:else}
				<span class="flex-1 text-[13px] text-fg-dim"
					>Arraste o PDF, a foto ou a planilha (CSV) aqui</span
				>
				<label class="btn btn-ghost btn-sm cursor-pointer"
					>Escolher arquivo
					<input
						class="hidden"
						type="file"
						accept={ACEITOS}
						onchange={(e) => escolher((e.currentTarget as HTMLInputElement).files?.[0])}
					/>
				</label>
			{/if}
		</div>

		<fieldset class="grid gap-2">
			<legend class="field-label">O que fazer</legend>
			<label class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-line p-3">
				<input type="radio" bind:group={modo} value="buscar" class="mt-0.5" />
				<span
					><span class="text-[14px] font-medium">Só buscar os códigos</span><br /><span
						class="text-[12.5px] text-fg-dim">Nada é criado no Sankhya.</span
					></span
				>
			</label>
			<label
				class="flex items-start gap-2.5 rounded-lg border border-line p-3 {escreve
					? 'cursor-pointer'
					: 'opacity-50'}"
			>
				<input type="radio" bind:group={modo} value="criar" class="mt-0.5" disabled={!escreve} />
				<span
					><span class="text-[14px] font-medium">Buscar e criar a solicitação de compra</span><br
					/><span class="text-[12.5px] text-fg-dim"
						>Lança a nota pela TOP configurada e deixa <strong>pendente de liberação</strong>. Só
						entram os itens com correspondência certa.{#if !podeGravar('solicitacao_compra')}
							<br /><Icon nome="lock" size={11} /> Indisponível no modo somente leitura.{/if}</span
					></span
				>
			</label>
		</fieldset>

		<label class="block">
			<span class="field-label">Instruções para a IA (opcional)</span>
			<input
				class="input"
				bind:value={instrucoes}
				maxlength="2000"
				placeholder="Ex.: fornecedor Distribuidora Alfa; incluir também itens com confiança média"
			/>
		</label>

		<div class="flex justify-end">
			<button class="btn" disabled={enviando}>
				{#if enviando}<Icon nome="loader" size={15} class="spin" />{:else}<Icon
						nome="sparkles"
						size={15}
					/>{/if}
				Processar orçamento
			</button>
		</div>
	</form>

	<section class="card min-w-0 overflow-hidden">
		<div class="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
			<h2 class="heading text-[15px] font-bold">Recentes</h2>
			<label class="flex items-center gap-2 text-[13px] text-fg-muted"
				><input type="checkbox" bind:checked={soMeus} onchange={carregar} /> Só os meus</label
			>
		</div>
		{#if carregando}
			<div class="h-40 animate-pulse"></div>
		{:else if !lista.length}
			<EmptyState
				icon="sparkles"
				title="Nenhum orçamento ainda"
				text="O primeiro que você enviar aparece aqui, com o andamento em tempo real."
			/>
		{:else}
			<ul class="divide-y divide-line">
				{#each lista as o (o.id)}
					<li>
						<a
							href="/orcamentos/{o.id}"
							class="flex items-center gap-3 px-4 py-3 hover:bg-[rgba(var(--text-rgb),.03)]"
						>
							<div class="min-w-0 flex-1">
								<div class="truncate text-[14px] font-medium">{o.titulo || 'Orçamento'}</div>
								<div class="truncate text-[12px] text-fg-dim">
									{formatarDataHora(o.created)} · {o.modo === 'criar'
										? 'Criar solicitação'
										: 'Buscar códigos'}
									{#if o.expand?.usuario?.nome}· {o.expand.usuario
											.nome}{:else if o.origem && !o.origem.startsWith('tela')}· via {o.origem
											.split(':')[0]
											.toUpperCase()}{/if}
									{#if resumo(o)}· {resumo(o)}{/if}
								</div>
							</div>
							<StatusBadge status={o.status} />
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
</div>

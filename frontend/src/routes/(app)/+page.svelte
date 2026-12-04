<script lang="ts">
	import { onMount, onDestroy, tick } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { pb } from '$lib/pocketbase';
	import { erroMsg, formatarDataHora } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import { getPerfil } from '$lib/services/auth';
	import { markdown } from '$lib/markdown';
	import {
		enviarChat,
		rotuloFerramenta,
		TITULO_ACAO,
		type Bloco,
		type Conversa,
		type Evento,
		type Mensagem
	} from '$lib/chat';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import ConfirmDialog from '$lib/components/ui/ConfirmDialog.svelte';

	type Segmento =
		| { tipo: 'texto'; texto: string }
		| {
				tipo: 'ferramenta';
				id: string;
				nome: string;
				entrada: Record<string, unknown>;
				estado: 'rodando' | 'ok' | 'erro' | 'pendente' | 'cancelado';
				resumo?: string;
		  };
	type Item =
		| { tipo: 'usuario'; texto: string; arquivos: string[]; quando?: string }
		| { tipo: 'assistente'; segmentos: Segmento[] };

	const ACEITOS = '.pdf,.png,.jpg,.jpeg,.webp,.gif,.txt,.csv';
	const SUGESTOES = [
		['search', 'Tem parafuso sextavado M8 no estoque?'],
		['truck', 'Quais pedidos de compra ainda estão pendentes?'],
		['package', 'Preciso de 2 resmas de papel A4 para o financeiro'],
		['clipboard-list', 'Já existe pedido ou solicitação de cabo flexível 2,5mm?']
	] as const;

	let conversas = $state<Conversa[]>([]);
	let atual = $state<Conversa | null>(null);
	let texto = $state('');
	let arquivo = $state<File | null>(null);
	let enviando = $state(false);
	let ao_vivo = $state<Item[]>([]);
	let listaAberta = $state(false);
	let iaConfigurada = $state(true);
	let apagar = $state<Conversa | null>(null);
	let apagarAberto = $state(false);
	let apagando = $state(false);
	let rolagem = $state<HTMLDivElement | null>(null);
	let campo = $state<HTMLTextAreaElement | null>(null);

	const id = $derived(page.url.searchParams.get('c') ?? '');
	const admin = $derived(getPerfil() === 'admin');

	// --- histórico guardado → itens da tela
	function montar(msgs: Mensagem[] | null | undefined, pendIds: Set<string>): Item[] {
		const resultados = new Map<string, Bloco>();
		for (const m of msgs ?? [])
			for (const b of m.blocos) if (b.tipo === 'resultado' && b.id) resultados.set(b.id, b);
		const itens: Item[] = [];
		for (const m of msgs ?? []) {
			if (m.papel === 'usuario') {
				const textos = m.blocos.filter((b) => b.tipo === 'texto').map((b) => b.texto ?? '');
				const arquivos = m.blocos
					.filter((b) => b.tipo === 'arquivo')
					.map((b) => b.nome ?? 'arquivo');
				if (textos.length || arquivos.length)
					itens.push({ tipo: 'usuario', texto: textos.join('\n'), arquivos, quando: m.quando });
				continue;
			}
			let ultimo = itens[itens.length - 1];
			if (!ultimo || ultimo.tipo !== 'assistente') {
				ultimo = { tipo: 'assistente', segmentos: [] };
				itens.push(ultimo);
			}
			for (const b of m.blocos) {
				if (b.tipo === 'texto') ultimo.segmentos.push({ tipo: 'texto', texto: b.texto ?? '' });
				else if (b.tipo === 'ferramenta') {
					const r = resultados.get(b.id ?? '');
					const cancelado = r?.erro && r.conteudo?.includes('CANCELOU');
					ultimo.segmentos.push({
						tipo: 'ferramenta',
						id: b.id ?? '',
						nome: b.nome ?? '',
						entrada: (b.entrada as Record<string, unknown>) ?? {},
						estado: pendIds.has(b.id ?? '')
							? 'pendente'
							: !r
								? 'cancelado'
								: cancelado
									? 'cancelado'
									: r.erro
										? 'erro'
										: 'ok',
						resumo: r?.conteudo
					});
				}
			}
		}
		return itens;
	}

	const pendIds = $derived(new Set((atual?.pendente?.acoes ?? []).map((a) => a.id ?? '')));
	const itens = $derived([...montar(atual?.mensagens, pendIds), ...ao_vivo]);
	const aguardando = $derived(
		!enviando && atual?.status === 'aguardando' && !!atual?.pendente?.acoes?.length
	);

	// --- dados
	async function carregarLista() {
		try {
			const r = await pb.collection('conversas').getList<Conversa>(1, 50, {
				sort: '-updated',
				fields: 'id,collectionId,collectionName,titulo,status,updated'
			});
			conversas = r.items;
		} catch {
			/* lista é auxiliar */
		}
	}

	async function abrir(cid: string) {
		if (!cid) {
			atual = null;
			return;
		}
		try {
			atual = await pb.collection('conversas').getOne<Conversa>(cid);
			await rolarFim();
		} catch {
			atual = null;
			goto('/', { replaceState: true });
		}
	}

	$effect(() => {
		if (!enviando) void abrir(id);
	});

	onMount(async () => {
		void carregarLista();
		pb.collection('conversas')
			.subscribe('*', () => void carregarLista())
			.catch(() => {});
		try {
			const st = await pb.send<{ ia: { configurada: boolean } }>('/api/sankhya/status', {});
			iaConfigurada = st.ia.configurada;
		} catch {
			/* sem status: segue */
		}
		campo?.focus();
	});
	onDestroy(() => {
		pb.collection('conversas')
			.unsubscribe('*')
			.catch(() => {});
	});

	async function rolarFim() {
		await tick();
		rolagem?.scrollTo({ top: rolagem.scrollHeight, behavior: 'smooth' });
	}

	// --- envio com stream
	function aplicarEvento(e: Evento, resp: { segmentos: Segmento[] }) {
		const segs = resp.segmentos;
		if (e.tipo === 'texto') {
			const u = segs[segs.length - 1];
			if (u?.tipo === 'texto') u.texto += e.texto ?? '';
			else segs.push({ tipo: 'texto', texto: e.texto ?? '' });
		} else if (e.tipo === 'ferramenta') {
			segs.push({
				tipo: 'ferramenta',
				id: e.id ?? '',
				nome: e.nome ?? '',
				entrada: e.entrada ?? {},
				estado: 'rodando'
			});
		} else if (e.tipo === 'resultado') {
			const s = segs.find((x) => x.tipo === 'ferramenta' && x.id === e.id);
			if (s && s.tipo === 'ferramenta') {
				s.estado = e.resumo === 'cancelado' ? 'cancelado' : e.erro ? 'erro' : 'ok';
				s.resumo = e.resumo;
			}
		} else if (e.tipo === 'confirmar') {
			for (const a of e.pendente?.acoes ?? []) {
				const s = segs.find((x) => x.tipo === 'ferramenta' && x.id === a.id);
				if (s && s.tipo === 'ferramenta') s.estado = 'pendente';
			}
		}
	}

	async function enviar(dados: {
		texto?: string;
		arquivo?: File | null;
		confirmar?: 'sim' | 'nao';
	}) {
		if (enviando) return;
		enviando = true;
		const vivo: Item[] = [];
		if (dados.texto || dados.arquivo)
			vivo.push({
				tipo: 'usuario',
				texto: dados.texto ?? '',
				arquivos: dados.arquivo ? [dados.arquivo.name] : []
			});
		vivo.push({ tipo: 'assistente', segmentos: [] });
		ao_vivo = vivo;
		if (atual && dados.confirmar) atual.pendente = null;
		await rolarFim();
		let conversa = atual?.id ?? '';
		let erro = '';
		try {
			await enviarChat({ conversa, ...dados }, (e) => {
				if (e.tipo === 'inicio' && e.conversa) conversa = e.conversa;
				else if (e.tipo === 'erro') erro = e.mensagem ?? 'Erro.';
				else {
					const resp = ao_vivo[ao_vivo.length - 1];
					if (resp?.tipo === 'assistente') aplicarEvento(e, resp);
				}
				void rolarFim();
			});
		} catch (e) {
			erro = erroMsg(e);
		}
		if (erro) toast(erro, 'error', 10000);
		try {
			if (conversa) atual = await pb.collection('conversas').getOne<Conversa>(conversa);
		} catch {
			/* mantém o que tem */
		}
		ao_vivo = [];
		enviando = false;
		if (conversa && conversa !== id)
			await goto(`/?c=${conversa}`, { replaceState: !id, noScroll: true });
		void carregarLista();
		await rolarFim();
		campo?.focus();
	}

	function submeter(ev?: SubmitEvent) {
		ev?.preventDefault();
		const t = texto.trim();
		if ((!t && !arquivo) || enviando) return;
		const a = arquivo;
		texto = '';
		arquivo = null;
		void enviar({ texto: t, arquivo: a });
	}

	function teclas(ev: KeyboardEvent) {
		if (ev.key === 'Enter' && !ev.shiftKey && !ev.isComposing) {
			ev.preventDefault();
			submeter();
		}
	}

	function escolherArquivo(ev: Event) {
		const f = (ev.currentTarget as HTMLInputElement).files?.[0];
		(ev.currentTarget as HTMLInputElement).value = '';
		if (!f) return;
		if (f.size > 20 * 1024 * 1024) return toast('O arquivo pode ter até 20 MB.', 'warning');
		arquivo = f;
		campo?.focus();
	}

	function nova() {
		listaAberta = false;
		ao_vivo = [];
		atual = null;
		goto('/', { noScroll: true });
		setTimeout(() => campo?.focus(), 50);
	}

	async function confirmarApagar() {
		if (!apagar) return;
		apagando = true;
		try {
			await pb.collection('conversas').delete(apagar.id);
			if (apagar.id === id) nova();
			apagar = null;
			apagarAberto = false;
			void carregarLista();
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			apagando = false;
		}
	}

	const formatoJSON = (s?: string) => {
		if (!s) return '';
		try {
			return JSON.stringify(JSON.parse(s), null, 2);
		} catch {
			return s;
		}
	};
	const itensAcao = (a: Bloco) =>
		((a.entrada as { itens?: Record<string, unknown>[] })?.itens ?? []) as Record<
			string,
			unknown
		>[];
	const COR_ESTADO: Record<string, string> = {
		erro: 'var(--red)',
		pendente: 'var(--yellow)',
		ok: 'var(--teal-text)'
	};
	const ICONE_ESTADO = {
		rodando: 'loader',
		ok: 'check',
		erro: 'circle-alert',
		pendente: 'clock',
		cancelado: 'x'
	} as const;
</script>

<svelte:head><title>Converse com a IA · Sankhya IA</title></svelte:head>

<div
	class="-mx-4 -mt-4 flex h-[calc(100dvh-3.5rem-6rem)] sm:-mx-6 lg:-mt-5 lg:-mb-10 lg:h-[calc(100dvh-3.5rem)]"
>
	<!-- conversas -->
	<aside
		class="{listaAberta
			? 'fixed inset-0 z-40 flex'
			: 'hidden'} w-full flex-col border-r border-line bg-surface lg:static lg:flex lg:w-72"
		aria-label="Conversas"
	>
		<div class="flex items-center gap-2 border-b border-line-soft p-3">
			<button class="btn flex-1" onclick={nova} data-tour="nova-conversa"
				><Icon nome="plus" size={15} /> Nova conversa</button
			>
			<button
				class="btn btn-ghost btn-icon lg:hidden"
				onclick={() => (listaAberta = false)}
				aria-label="Fechar"><Icon nome="x" size={16} /></button
			>
		</div>
		<nav class="min-h-0 flex-1 overflow-y-auto p-2">
			{#each conversas as c (c.id)}
				<div
					class="group flex items-center rounded-lg {c.id === id
						? 'bg-accent-soft'
						: 'hover:bg-surface-2'}"
				>
					<a
						href="/?c={c.id}"
						class="min-w-0 flex-1 px-3 py-2"
						onclick={() => (listaAberta = false)}
					>
						<div class="truncate text-[13.5px] {c.id === id ? 'font-semibold text-accent' : ''}">
							{c.titulo || 'Conversa'}
						</div>
						<div class="flex items-center gap-1.5 text-[11.5px] text-fg-faint">
							{#if c.status === 'aguardando'}<span style="color: var(--yellow)"
									>aguardando você ·</span
								>{/if}
							{formatarDataHora(c.updated)}
						</div>
					</a>
					<button
						class="btn btn-ghost btn-icon mr-1 opacity-0 group-hover:opacity-100 focus:opacity-100"
						aria-label="Apagar conversa"
						onclick={() => ((apagar = c), (apagarAberto = true))}
						><Icon nome="trash" size={14} /></button
					>
				</div>
			{:else}
				<p class="px-3 py-6 text-center text-[12.5px] text-fg-faint">
					Suas conversas aparecem aqui.
				</p>
			{/each}
		</nav>
	</aside>

	<!-- conversa -->
	<section class="flex min-w-0 flex-1 flex-col">
		<div class="flex items-center gap-2 border-b border-line-soft px-4 py-2.5 sm:px-6">
			<button
				class="btn btn-ghost btn-icon lg:hidden"
				onclick={() => (listaAberta = true)}
				aria-label="Conversas"><Icon nome="menu" size={16} /></button
			>
			<h1 class="heading min-w-0 flex-1 truncate text-[15px] font-bold">
				{atual?.titulo || 'Converse com a IA'}
			</h1>
			{#if atual}
				<button class="btn btn-ghost btn-sm" onclick={nova}
					><Icon nome="plus" size={14} /> Nova</button
				>
			{/if}
		</div>

		<div bind:this={rolagem} class="min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6">
			<div class="mx-auto grid max-w-3xl gap-5 [&>*]:min-w-0">
				{#if !itens.length}
					<div class="grid justify-items-center gap-3 pt-6 text-center sm:pt-14">
						<span
							class="flex h-12 w-12 items-center justify-center rounded-2xl bg-accent-soft text-accent"
							><Icon nome="sparkles" size={24} /></span
						>
						<h2 class="heading text-[20px] font-bold">Do que você precisa?</h2>
						<p class="max-w-lg text-[13.5px] text-fg-dim">
							Peça em linguagem normal: eu procuro no cadastro, confiro estoque, pedidos e
							solicitações, e lanço requisições ou solicitações no Sankhya quando você confirmar.
							Pode mandar também a foto ou o PDF de um orçamento.
						</p>
						{#if !iaConfigurada}
							<div
								class="card card-pad mt-2 max-w-lg text-[13px]"
								style="border-color: var(--yellow)"
							>
								A chave da IA ainda não foi cadastrada.
								{#if admin}<a class="text-accent underline" href="/configuracoes?aba=ia"
										>Cadastrar em Configurações → IA</a
									>{:else}Peça ao administrador para cadastrar em Configurações → IA.{/if}
							</div>
						{/if}
						<div class="mt-3 grid w-full max-w-2xl gap-2 sm:grid-cols-2">
							{#each SUGESTOES as [icone, s] (s)}
								<button
									class="card flex items-center gap-2.5 px-3.5 py-3 text-left text-[13.5px] hover:border-accent"
									onclick={() => void enviar({ texto: s })}
									disabled={enviando || !iaConfigurada}
									><Icon nome={icone} size={15} class="shrink-0 text-accent" />{s}</button
								>
							{/each}
						</div>
					</div>
				{/if}

				{#each itens as it, i (i)}
					{#if it.tipo === 'usuario'}
						<div class="flex justify-end">
							<div
								class="max-w-[85%] rounded-2xl rounded-br-md bg-accent px-4 py-2.5 text-[14px] text-white"
							>
								{#each it.arquivos as a (a)}
									<div class="mb-1 flex items-center gap-1.5 text-[12.5px] opacity-90">
										<Icon nome="paperclip" size={13} />{a}
									</div>
								{/each}
								{#if it.texto}<div class="whitespace-pre-wrap">{it.texto}</div>{/if}
							</div>
						</div>
					{:else}
						<div class="flex gap-3">
							<span
								class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent"
								><Icon nome="sparkles" size={15} /></span
							>
							<div class="grid min-w-0 flex-1 gap-2 [&>*]:min-w-0">
								{#each it.segmentos as s, j (j)}
									{#if s.tipo === 'texto'}
										<div class="md text-[14px] leading-relaxed">{@html markdown(s.texto)}</div>
									{:else}
										<details class="group/f rounded-lg border border-line-soft text-[12.5px]">
											<summary
												class="flex cursor-pointer items-center gap-2 px-3 py-1.5 text-fg-muted"
											>
												<span class="inline-flex shrink-0" style:color={COR_ESTADO[s.estado]}
													><Icon
														nome={ICONE_ESTADO[s.estado]}
														size={13}
														class={s.estado === 'rodando' ? 'spin' : ''}
													/></span
												>
												<span class="truncate">{rotuloFerramenta(s.nome, s.entrada)}</span>
												{#if s.estado === 'pendente'}<span
														class="ml-auto shrink-0"
														style="color: var(--yellow)">aguardando confirmação</span
													>
												{:else if s.estado === 'cancelado'}<span class="ml-auto shrink-0"
														>cancelado</span
													>
												{:else if s.estado === 'erro'}<span
														class="ml-auto shrink-0"
														style="color: var(--red)">erro</span
													>{/if}
											</summary>
											<div class="grid gap-2 border-t border-line-soft px-3 py-2">
												<div>
													<div class="field-label">Pedido</div>
													<pre
														class="mono overflow-x-auto text-[11.5px] whitespace-pre-wrap">{JSON.stringify(
															s.entrada,
															null,
															2
														)}</pre>
												</div>
												{#if s.resumo}
													<div>
														<div class="field-label">Resposta do Sankhya</div>
														<pre
															class="mono max-h-64 overflow-auto text-[11.5px] whitespace-pre-wrap">{formatoJSON(
																s.resumo
															)}</pre>
													</div>
												{/if}
											</div>
										</details>
									{/if}
								{/each}
								{#if enviando && i === itens.length - 1 && !it.segmentos.length}
									<div class="flex items-center gap-2 text-[13px] text-fg-dim">
										<Icon nome="loader" size={14} class="spin" /> Pensando…
									</div>
								{/if}
							</div>
						</div>
					{/if}
				{/each}

				{#if aguardando && atual?.pendente}
					<div
						class="card card-pad grid gap-3"
						style="border-color: rgba(var(--yellow-rgb), .6)"
						data-tour="confirmar"
					>
						<div class="flex items-center gap-2 font-semibold">
							<Icon nome="alert" size={16} /> Confirme antes de gravar no Sankhya
						</div>
						{#each atual.pendente.acoes as a (a.id)}
							<div class="rounded-lg border border-line-soft p-3">
								<div class="mb-2 text-[13.5px] font-semibold">
									{TITULO_ACAO[a.nome ?? ''] ?? a.nome}
								</div>
								{#if a.nome === 'cadastrar_produto'}
									<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[13px]">
										{#each Object.entries(a.entrada ?? {}) as [k, v] (k)}
											<dt class="text-fg-dim">{k}</dt>
											<dd>{String(v)}</dd>
										{/each}
									</dl>
								{:else}
									<div class="overflow-x-auto">
										<table class="table">
											<thead
												><tr
													><th>CODPROD</th><th class="text-right">Qtd.</th><th>Un.</th><th>Obs.</th
													></tr
												></thead
											>
											<tbody>
												{#each itensAcao(a) as item, k (k)}
													<tr>
														<td class="mono font-semibold">{item.codprod}</td>
														<td class="num text-right">{item.quantidade}</td>
														<td>{item.codvol ?? 'padrão'}</td>
														<td class="text-fg-dim">{item.observacao ?? ''}</td>
													</tr>
												{/each}
											</tbody>
										</table>
									</div>
									{#if a.entrada?.observacao || a.entrada?.codcencus || a.entrada?.codparc}
										<p class="mt-2 text-[12.5px] text-fg-dim">
											{#if a.entrada?.observacao}Observação: {a.entrada.observacao}.{/if}
											{#if a.entrada?.codcencus}Centro de resultado {a.entrada.codcencus}.{/if}
											{#if a.entrada?.codparc}Parceiro {a.entrada.codparc}.{/if}
										</p>
									{/if}
								{/if}
							</div>
						{/each}
						<p class="text-[12px] text-fg-dim">
							A nota fica pendente de liberação/atendimento no Sankhya. Para mudar algo, escreva
							abaixo (isso cancela este lançamento).
						</p>
						<div class="flex flex-wrap justify-end gap-2">
							<button class="btn btn-ghost" onclick={() => void enviar({ confirmar: 'nao' })}
								>Cancelar</button
							>
							<button class="btn" onclick={() => void enviar({ confirmar: 'sim' })}
								><Icon nome="check" size={15} /> Confirmar e gravar</button
							>
						</div>
					</div>
				{/if}

				{#if atual?.status === 'erro' && atual.erro && !enviando}
					<div class="card card-pad text-[13px]" style="border-color: var(--red)">
						<Icon nome="circle-alert" size={14} />
						{atual.erro} Escreva de novo para tentar outra vez.
					</div>
				{/if}
			</div>
		</div>

		<form
			class="border-t border-line-soft px-4 py-3 sm:px-6"
			onsubmit={submeter}
			data-tour="mensagem"
		>
			<div class="mx-auto max-w-3xl">
				{#if arquivo}
					<div
						class="mb-2 inline-flex items-center gap-2 rounded-lg border border-line px-2.5 py-1 text-[12.5px]"
					>
						<Icon nome="paperclip" size={13} />{arquivo.name}
						<button type="button" aria-label="Tirar arquivo" onclick={() => (arquivo = null)}
							><Icon nome="x" size={13} /></button
						>
					</div>
				{/if}
				<div
					class="flex items-end gap-2 rounded-2xl border border-line bg-surface px-2 py-1.5 focus-within:border-accent"
				>
					<label
						class="btn btn-ghost btn-icon shrink-0 cursor-pointer"
						title="Anexar orçamento (PDF, foto, CSV)"
					>
						<Icon nome="paperclip" size={16} />
						<input
							type="file"
							class="hidden"
							accept={ACEITOS}
							onchange={escolherArquivo}
							disabled={enviando}
						/>
					</label>
					<textarea
						bind:this={campo}
						bind:value={texto}
						onkeydown={teclas}
						rows="1"
						class="[field-sizing:content] max-h-40 min-h-[38px] flex-1 resize-none bg-transparent py-2 text-[14px] outline-none"
						placeholder={aguardando
							? 'Ou escreva o que mudar (cancela o lançamento acima)'
							: 'Escreva o que precisa… (Enter envia, Shift+Enter quebra linha)'}
						aria-label="Mensagem"
						disabled={!iaConfigurada}></textarea>
					<button
						class="btn btn-icon shrink-0"
						disabled={enviando || (!texto.trim() && !arquivo)}
						aria-label="Enviar"
					>
						{#if enviando}<Icon nome="loader" size={16} class="spin" />{:else}<Icon
								nome="send"
								size={16}
							/>{/if}
					</button>
				</div>
				<p class="mt-1.5 text-center text-[11px] text-fg-faint">
					A IA consulta o Sankhya por você. Nada é gravado sem a sua confirmação.
				</p>
			</div>
		</form>
	</section>
</div>

<ConfirmDialog
	bind:open={apagarAberto}
	title="Apagar conversa?"
	text="A conversa some do seu histórico. O que já foi lançado no Sankhya não é desfeito."
	confirmLabel="Apagar"
	danger
	loading={apagando}
	onconfirm={confirmarApagar}
/>

<script lang="ts">
	import { onMount } from 'svelte';
	import { pb } from '$lib/pocketbase';
	import { getPerfil } from '$lib/services/auth';
	import { erroMsg, formatarDataHora } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import ConfirmDialog from '$lib/components/ui/ConfirmDialog.svelte';
	import EmptyState from '$lib/components/ui/EmptyState.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	type Chave = {
		id: string;
		nome: string;
		prefixo: string;
		papel: string;
		ultimo_uso?: string;
		created: string;
	};

	const admin = $derived(getPerfil() === 'admin');
	let urlMcp = $state('');
	let urlApi = $state('');
	let chaves = $state<Chave[]>([]);
	let carregando = $state(true);
	let nova = $state(false);
	let f = $state({ nome: '', papel: 'operador' });
	let criando = $state(false);
	let gerada = $state<{ valor: string; nome: string } | null>(null);
	let revogar = $state<Chave | null>(null);
	let aba = $state<'claude' | 'code' | 'api'>('claude');

	type Conexao = {
		id: string;
		cliente_nome: string;
		ultimo_uso?: string;
		created: string;
		usuario: string;
		expand?: { usuario?: { nome?: string; email?: string; username?: string } };
	};
	let conexoes = $state<Conexao[]>([]);
	let desconectar = $state<Conexao | null>(null);
	let desconectarAberto = $state(false);
	const meuId = $derived(pb.authStore.record?.id ?? '');
	const urlLocal = $derived(urlMcp.startsWith('http://'));

	const valor = $derived(gerada?.valor ?? 'SUA_CHAVE');

	onMount(async () => {
		try {
			const st = await pb.send('/api/sankhya/status', {});
			urlMcp = st.url_mcp;
			urlApi = st.url_api;
			conexoes = await pb
				.collection('oauth_conexoes')
				.getFullList<Conexao>({ sort: '-created', expand: 'usuario' });
			if (admin) {
				chaves = await pb.collection('chaves_api').getFullList<Chave>({ sort: '-created' });
			}
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			carregando = false;
		}
	});

	async function criar(ev: SubmitEvent) {
		ev.preventDefault();
		criando = true;
		try {
			const r = await pb.send('/api/sankhya/chaves', { method: 'POST', body: f });
			gerada = { valor: r.valor, nome: r.nome };
			chaves = [{ ...r, created: new Date().toISOString() }, ...chaves];
			nova = false;
			f = { nome: '', papel: 'operador' };
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			criando = false;
		}
	}

	async function confirmarRevogar() {
		if (!revogar) return;
		try {
			await pb.collection('chaves_api').delete(revogar.id);
			chaves = chaves.filter((c) => c.id !== revogar!.id);
			toast('Chave revogada.', 'success');
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			revogar = null;
		}
	}

	async function confirmarDesconectar() {
		if (!desconectar) return;
		try {
			await pb.collection('oauth_conexoes').delete(desconectar.id);
			conexoes = conexoes.filter((c) => c.id !== desconectar!.id);
			toast('Desconectado. O Claude vai pedir para entrar de novo.', 'success');
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			desconectar = null;
			desconectarAberto = false;
		}
	}

	async function copiar(t: string) {
		await navigator.clipboard.writeText(t);
		toast('Copiado.', 'success', 2000);
	}

	const exemploCurl = $derived(
		`curl -X POST ${urlApi}/ferramentas/buscar_produtos \\\n  -H "Authorization: Bearer ${valor}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"termo":"parafuso m8"}'`
	);
	const exemploOrc = $derived(
		`curl -X POST "${urlApi}/orcamentos?aguardar=1" \\\n  -H "Authorization: Bearer ${valor}" \\\n  -F modo=buscar -F arquivo=@orcamento.pdf`
	);
	const exemploCode = $derived(`claude mcp add --transport http sankhya ${urlMcp}`);
	const exemploCodeChave = $derived(
		`claude mcp add --transport http sankhya ${urlMcp} \\\n  --header "Authorization: Bearer ${valor}"`
	);
</script>

<svelte:head><title>Conectar ao Claude · Sankhya IA</title></svelte:head>

<PageHeader
	title="Conectar ao Claude"
	subtitle="Ligue o Claude direto nas funções desta aplicação (servidor MCP): consultar produtos, estoque e compras e, se a gravação estiver liberada, criar solicitações e requisições. No Claude você entra com o seu próprio usuário, sem chave."
/>

<div class="grid max-w-4xl gap-5">
	<section class="card card-pad grid gap-3">
		<h2 class="heading text-[16px] font-bold">Endereços</h2>
		<div class="grid gap-2 text-[13.5px]">
			<div class="flex flex-wrap items-center gap-2">
				<span class="w-28 text-fg-dim">Servidor MCP</span>
				<code class="code flex-1 break-all">{urlMcp || '…'}</code>
				<button class="btn btn-ghost btn-sm" onclick={() => copiar(urlMcp)}
					><Icon nome="copy" size={14} /></button
				>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<span class="w-28 text-fg-dim">API REST</span>
				<code class="code flex-1 break-all">{urlApi || '…'}</code>
				<button class="btn btn-ghost btn-sm" onclick={() => copiar(urlApi)}
					><Icon nome="copy" size={14} /></button
				>
			</div>
		</div>
	</section>

	{#if gerada}
		<section class="card card-pad grid gap-3" style="border-color: var(--yellow)">
			<h2 class="heading text-[16px] font-bold">Chave “{gerada.nome}” criada</h2>
			<p class="text-[13.5px] text-fg-muted">
				Copie agora: por segurança ela <strong>não aparece de novo</strong>. Guarde como uma senha.
			</p>
			<div class="flex items-center gap-2">
				<code class="code flex-1 break-all">{gerada.valor}</code>
				<button class="btn btn-sm" onclick={() => copiar(gerada!.valor)}
					><Icon nome="copy" size={14} /> Copiar</button
				>
			</div>
		</section>
	{/if}

	<section class="card card-pad grid gap-4">
		<h2 class="heading text-[16px] font-bold">Como conectar</h2>
		<div class="abas" role="tablist">
			<button
				class="aba"
				role="tab"
				aria-selected={aba === 'claude'}
				onclick={() => (aba = 'claude')}>Claude (app/web)</button
			>
			<button class="aba" role="tab" aria-selected={aba === 'code'} onclick={() => (aba = 'code')}
				>Claude Code</button
			>
			<button class="aba" role="tab" aria-selected={aba === 'api'} onclick={() => (aba = 'api')}
				>API REST</button
			>
		</div>
		{#if aba === 'claude'}
			{#if urlLocal}
				<div
					class="rounded-xl px-3.5 py-2.5 text-[13px]"
					style="background:var(--yellow-soft);color:var(--yellow)"
				>
					O endereço acima não é HTTPS público. O claude.ai se conecta pela internet: use o endereço
					publicado pelo SaaS Hub (variável <code>APP_ORIGIN</code>).
				</div>
			{/if}
			<ol class="grid list-decimal gap-2.5 pl-5 text-[13.5px] text-fg-muted">
				<li>
					No Claude (web, app do computador ou celular), abra <strong
						>Configurações → Conectores → Adicionar conector personalizado</strong
					>. Em planos Team/Enterprise, quem adiciona é o administrador da organização.
				</li>
				<li>
					Nome: <strong>Sankhya IA</strong>. Em URL, cole:
					<div class="mt-1 flex items-center gap-2">
						<code class="code flex-1 break-all">{urlMcp}</code>
						<button class="btn btn-ghost btn-sm" onclick={() => copiar(urlMcp)}
							><Icon nome="copy" size={14} /></button
						>
					</div>
					Deixe as opções avançadas (Client ID/Secret) em branco.
				</li>
				<li>
					Clique em <strong>Conectar</strong>: abre a tela desta aplicação. Entre com seu usuário e
					clique em <strong>Permitir</strong>.
				</li>
				<li>
					Numa conversa, ligue o conector no menu de ferramentas e peça normalmente, por exemplo:
					“Tem parafuso M8 no estoque? Se não tiver, veja se já existe pedido de compra” ou anexe um
					orçamento e peça os códigos.
				</li>
			</ol>
			<p class="text-[12.5px] text-fg-dim">
				O Claude age com o seu papel: leitor só consulta; operador grava se o modo de operação
				permitir. Tudo entra no Histórico com o seu nome.
			</p>
		{:else if aba === 'code'}
			<p class="text-[13.5px] text-fg-muted">
				Com login (depois rode <code class="code">/mcp</code> no Claude Code e escolha
				<strong>Authenticate</strong>):
			</p>
			<div class="flex items-start gap-2">
				<pre class="code flex-1 overflow-x-auto text-[12.5px]">{exemploCode}</pre>
				<button class="btn btn-ghost btn-sm" onclick={() => copiar(exemploCode)}
					><Icon nome="copy" size={14} /></button
				>
			</div>
			<p class="text-[13.5px] text-fg-muted">
				Ou com uma chave de acesso (automação, servidor sem navegador):
			</p>
			<div class="flex items-start gap-2">
				<pre class="code flex-1 overflow-x-auto text-[12.5px]">{exemploCodeChave}</pre>
				<button class="btn btn-ghost btn-sm" onclick={() => copiar(exemploCodeChave)}
					><Icon nome="copy" size={14} /></button
				>
			</div>
		{:else}
			<p class="text-[13.5px] text-fg-muted">
				Lista das funções: <code class="code">GET {urlApi}/ferramentas</code>. Executar uma função:
			</p>
			<div class="flex items-start gap-2">
				<pre class="code flex-1 overflow-x-auto text-[12.5px]">{exemploCurl}</pre>
				<button class="btn btn-ghost btn-sm" onclick={() => copiar(exemploCurl)}
					><Icon nome="copy" size={14} /></button
				>
			</div>
			<p class="text-[13.5px] text-fg-muted">Processar um orçamento com a IA desta aplicação:</p>
			<div class="flex items-start gap-2">
				<pre class="code flex-1 overflow-x-auto text-[12.5px]">{exemploOrc}</pre>
				<button class="btn btn-ghost btn-sm" onclick={() => copiar(exemploOrc)}
					><Icon nome="copy" size={14} /></button
				>
			</div>
		{/if}
		<p class="text-[12.5px] text-fg-dim">
			A solicitação criada por qualquer caminho fica <strong>pendente de liberação</strong> no Sankhya:
			esta aplicação nunca confirma nem libera notas.
		</p>
	</section>

	<section class="card overflow-hidden">
		<div class="border-b border-line px-4 py-3">
			<h2 class="heading text-[15px] font-bold">
				{admin ? 'Conexões do Claude (todas)' : 'Minhas conexões do Claude'}
			</h2>
		</div>
		{#if carregando}
			<div class="h-20 animate-pulse"></div>
		{:else if !conexoes.length}
			<EmptyState
				icon="plug"
				title="Nenhuma conexão"
				text="Quando você conectar o Claude pelo passo a passo acima, a conexão aparece aqui."
			/>
		{:else}
			<table class="table">
				<thead
					><tr
						><th>Cliente</th>{#if admin}<th>Pessoa</th>{/if}<th>Conectado em</th><th>Último uso</th
						><th></th></tr
					></thead
				>
				<tbody>
					{#each conexoes as c (c.id)}
						<tr>
							<td class="font-medium">{c.cliente_nome || 'Claude'}</td>
							{#if admin}
								<td
									>{c.usuario === meuId
										? 'Você'
										: c.expand?.usuario?.nome ||
											c.expand?.usuario?.username ||
											c.expand?.usuario?.email}</td
								>
							{/if}
							<td class="text-fg-dim">{formatarDataHora(c.created)}</td>
							<td class="text-fg-dim">{c.ultimo_uso ? formatarDataHora(c.ultimo_uso) : 'nunca'}</td>
							<td class="text-right"
								><button
									class="btn btn-ghost btn-sm"
									onclick={() => {
										desconectar = c;
										desconectarAberto = true;
									}}>Desconectar</button
								></td
							>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>

	{#if admin}
		<section class="card overflow-hidden">
			<div class="flex items-center justify-between border-b border-line px-4 py-3">
				<h2 class="heading text-[15px] font-bold">Chaves de acesso (automações)</h2>
				<button class="btn btn-sm" onclick={() => (nova = true)}
					><Icon nome="plus" size={14} /> Nova chave</button
				>
			</div>
			{#if carregando}
				<div class="h-24 animate-pulse"></div>
			{:else if !chaves.length}
				<EmptyState
					icon="key"
					title="Nenhuma chave"
					text="Crie uma chave para cada ferramenta ou pessoa que vai se conectar."
				/>
			{:else}
				<table class="table">
					<thead
						><tr><th>Nome</th><th>Chave</th><th>Permissão</th><th>Último uso</th><th></th></tr
						></thead
					>
					<tbody>
						{#each chaves as c (c.id)}
							<tr>
								<td class="font-medium">{c.nome}</td>
								<td class="mono text-fg-dim">{c.prefixo}…</td>
								<td>{c.papel === 'leitor' ? 'Só consulta' : 'Consulta e cria solicitações'}</td>
								<td class="text-fg-dim"
									>{c.ultimo_uso ? formatarDataHora(c.ultimo_uso) : 'nunca'}</td
								>
								<td class="text-right"
									><button class="btn btn-ghost btn-sm" onclick={() => (revogar = c)}
										>Revogar</button
									></td
								>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</section>
	{:else}
		<p class="text-[13px] text-fg-dim">As chaves de acesso são criadas pelo administrador.</p>
	{/if}
</div>

<Modal bind:open={nova} title="Nova chave de acesso" size="sm">
	<form id="form-chave" class="grid gap-4" onsubmit={criar}>
		<label class="block">
			<span class="field-label">Nome (para quem ou o quê)</span>
			<input
				class="input"
				bind:value={f.nome}
				required
				maxlength="80"
				placeholder="Ex.: Claude do João"
			/>
		</label>
		<label class="block">
			<span class="field-label">Permissão</span>
			<select class="input" bind:value={f.papel}>
				<option value="operador">Consulta e cria solicitações (pendentes)</option>
				<option value="leitor">Só consulta</option>
			</select>
		</label>
	</form>
	{#snippet footer()}
		<button class="btn btn-ghost" onclick={() => (nova = false)}>Cancelar</button>
		<button class="btn" form="form-chave" disabled={criando}>Criar chave</button>
	{/snippet}
</Modal>

<ConfirmDialog
	open={!!revogar}
	title="Revogar chave"
	text={`A chave “${revogar?.nome ?? ''}” para de funcionar imediatamente.`}
	confirmLabel="Revogar"
	danger
	onconfirm={confirmarRevogar}
/>

<ConfirmDialog
	bind:open={desconectarAberto}
	title="Desconectar o Claude"
	text={`A conexão “${desconectar?.cliente_nome ?? 'Claude'}” para de funcionar imediatamente.`}
	confirmLabel="Desconectar"
	danger
	onconfirm={confirmarDesconectar}
/>

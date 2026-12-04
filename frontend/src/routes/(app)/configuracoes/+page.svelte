<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { pb } from '$lib/pocketbase';
	import { carregarConfiguracaoNoEstado } from '$lib/services/configEmpresa';
	import { erroMsg } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import PageHeader from '$lib/components/ui/PageHeader.svelte';
	import UsuariosAdmin from '$lib/components/UsuariosAdmin.svelte';
	import ConfirmDialog from '$lib/components/ui/ConfirmDialog.svelte';
	import { OPERACOES } from '$lib/sankhya';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	const ABAS = [
		['empresa', 'Empresa'],
		['modo', 'Modo de operação'],
		['sankhya', 'Conexão Sankhya'],
		['compras', 'Compras e almoxarifado'],
		['ia', 'IA'],
		['equipe', 'Equipe']
	] as const;
	const aba = $derived.by(() => {
		const q = page.url.searchParams.get('aba');
		if (q === 'solicitacao') return 'compras'; // endereço antigo
		return ABAS.some(([k]) => k === q) ? q! : 'empresa';
	});
	const irPara = (k: string) => goto(`?aba=${k}`, { replaceState: true, noScroll: true });

	type Status = {
		ambiente: string;
		conexao: {
			base_url: string;
			auth: string;
			auth_path: string;
			client_id: string;
			usuario: string;
		};
		solicitacao: Record<string, string>;
		requisicao: Record<string, string>;
		cadastro: {
			codgrupoprod?: string;
			codvol?: string;
			usoprod?: string;
			extras?: Record<string, string>;
		};
		compras: { tops_pedido?: string; tops_solicitacao?: string; tops_requisicao?: string };
		modo: { gravacao: boolean; operacoes: Record<string, boolean> };
		segredos: Record<string, boolean>;
		ia: { configurada: boolean; modelo: string; esforco: string };
		permitir_sql: boolean;
		erro_segredo?: string;
	};

	let cfgId = $state('');
	let carregando = $state(true);
	let salvando = $state(false);
	let st = $state<Status | null>(null);

	// empresa
	let nomeEmpresa = $state('');
	let logoUrl = $state<string | null>(null);
	let logoArquivo = $state<File | null>(null);
	let removerLogo = $state(false);

	// sankhya
	let conexao = $state({ base_url: '', auth: 'oauth', auth_path: '', client_id: '', usuario: '' });
	let segredo = $state({ token: '', client_secret: '', appkey: '', senha: '' });
	let teste = $state<{ ok: boolean; ambiente: string; erro?: string; amostra?: unknown[] } | null>(
		null
	);
	let testando = $state(false);

	// solicitação
	const CAMPOS_SOL = [
		[
			'codtipoper',
			'TOP (tipo de operação) da solicitação',
			'Obrigatória para criar. Ex.: a TOP de “Solicitação de compra” do seu Sankhya.'
		],
		['codemp', 'Empresa (CODEMP)', ''],
		['codtipvenda', 'Tipo de negociação (CODTIPVENDA)', ''],
		['codparc', 'Parceiro padrão (CODPARC)', 'Usado quando o orçamento não indica o fornecedor.'],
		['codcencus', 'Centro de resultado (CODCENCUS)', ''],
		['codnat', 'Natureza (CODNAT)', ''],
		['codvend', 'Comprador/vendedor (CODVEND)', ''],
		['codlocalorig', 'Local (CODLOCALORIG)', '']
	] as const;
	let sol = $state<Record<string, string>>({});
	const CAMPOS_REQ = [
		[
			'codtipoper',
			'TOP da requisição de material',
			'A TOP de “Requisição” do almoxarifado no seu Sankhya.',
			true
		],
		['codlocalorig', 'Local do almoxarifado (CODLOCALORIG)', 'De onde o material sai.', true],
		['codemp', 'Empresa (CODEMP)', '', false],
		[
			'codcencus',
			'Centro de resultado padrão (CODCENCUS)',
			'Quem consome; pode ser informado em cada requisição.',
			false
		],
		['codnat', 'Natureza (CODNAT)', '', false],
		['codparc', 'Parceiro (CODPARC)', 'Se a TOP exigir (ex.: a própria empresa).', false],
		['codtipvenda', 'Tipo de negociação (CODTIPVENDA)', '', false],
		['codvend', 'Requisitante/vendedor (CODVEND)', '', false]
	] as const;
	let req = $state<Record<string, string>>({});
	let compras = $state({ tops_pedido: '', tops_solicitacao: '', tops_requisicao: '' });
	let cadastro = $state({ codgrupoprod: '', codvol: '', usoprod: '' });
	let extrasTexto = $state('');
	type TopConferida = {
		codtipoper: string;
		existe?: boolean;
		descricao?: string;
		tipmov?: string;
		erro?: string;
	};
	let conferidas = $state<TopConferida[] | null>(null);
	let conferindo = $state(false);

	// modo de operação
	let modoGravacao = $state(false);
	let operacoes = $state<Record<string, boolean>>({});
	let confirmarGravacao = $state(false);
	let entendi = $state(false);

	// ia
	let ia = $state({ modelo: 'claude-opus-5-5', esforco: 'medium' });
	let chaveIA = $state('');

	async function carregar() {
		try {
			const [lista, status] = await Promise.all([
				pb.collection('configuracoes').getList(1, 1, {
					fields: 'id,collectionId,collectionName,nome_empresa,logo'
				}),
				pb.send<Status>('/api/sankhya/status', {})
			]);
			const r = lista.items[0];
			cfgId = r?.id ?? '';
			nomeEmpresa = r?.nome_empresa ?? '';
			logoUrl = r?.logo ? pb.files.getURL(r, r.logo) : null;
			aplicar(status);
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			carregando = false;
		}
	}

	function aplicar(s: Status) {
		st = s;
		conexao = { ...conexao, ...s.conexao };
		sol = { ...s.solicitacao };
		req = { ...s.requisicao };
		compras = { tops_pedido: '', tops_solicitacao: '', tops_requisicao: '', ...s.compras };
		cadastro = { codgrupoprod: '', codvol: '', usoprod: '', ...s.cadastro };
		extrasTexto = Object.entries(s.cadastro?.extras ?? {})
			.map(([k, v]) => `${k}=${v}`)
			.join('\n');
		modoGravacao = s.modo.gravacao;
		operacoes = { ...s.modo.operacoes };
		ia = { modelo: s.ia.modelo, esforco: s.ia.esforco };
	}

	onMount(carregar);

	async function recarregarStatus() {
		aplicar(await pb.send<Status>('/api/sankhya/status', {}));
		await carregarConfiguracaoNoEstado();
	}

	async function salvarEmpresa(ev: SubmitEvent) {
		ev.preventDefault();
		salvando = true;
		try {
			const fd = new FormData();
			fd.append('nome_empresa', nomeEmpresa.trim());
			if (logoArquivo) fd.append('logo', logoArquivo);
			else if (removerLogo) fd.append('logo', '');
			const r = await pb.collection('configuracoes').update(cfgId, fd);
			logoUrl = r.logo ? pb.files.getURL(r, r.logo) : null;
			logoArquivo = null;
			removerLogo = false;
			await carregarConfiguracaoNoEstado();
			toast('Dados da empresa salvos.', 'success');
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			salvando = false;
		}
	}

	function escolherLogo(ev: Event) {
		const arq = (ev.currentTarget as HTMLInputElement).files?.[0];
		if (!arq) return;
		if (arq.size > 2 * 1024 * 1024) {
			toast('A logo pode ter até 2 MB.', 'warning');
			return;
		}
		logoArquivo = arq;
		removerLogo = false;
		logoUrl = URL.createObjectURL(arq);
	}

	async function enviar(body: Record<string, unknown>, ok: string) {
		salvando = true;
		try {
			await pb.send('/api/sankhya/config', { method: 'POST', body });
			await recarregarStatus();
			toast(ok, 'success');
			return true;
		} catch (e) {
			toast(erroMsg(e), 'error', 8000);
			return false;
		} finally {
			salvando = false;
		}
	}

	async function salvarSankhya(ev: SubmitEvent) {
		ev.preventDefault();
		// vazio = manter o que já está gravado
		const s: Record<string, string> = {};
		for (const [k, v] of Object.entries(segredo)) if (v.trim()) s[k] = v.trim();
		if (await enviar({ conexao, segredo: s }, 'Conexão salva.')) {
			segredo = { token: '', client_secret: '', appkey: '', senha: '' };
			teste = null;
		}
	}

	async function apagarSegredo(k: string) {
		await enviar({ segredo: { [k]: null } }, 'Credencial apagada.');
	}

	async function testar() {
		testando = true;
		teste = null;
		try {
			teste = await pb.send('/api/sankhya/testar', { method: 'POST' });
		} catch (e) {
			teste = { ok: false, ambiente: '', erro: erroMsg(e) };
		} finally {
			testando = false;
		}
	}

	async function salvarCompras(ev: SubmitEvent) {
		ev.preventDefault();
		const extras: Record<string, string> = {};
		for (const linha of extrasTexto.split('\n')) {
			const i = linha.indexOf('=');
			if (i > 0) extras[linha.slice(0, i).trim()] = linha.slice(i + 1).trim();
		}
		await enviar(
			{ solicitacao: sol, requisicao: req, compras, cadastro: { ...cadastro, extras } },
			'Compras e almoxarifado salvos.'
		);
	}

	async function conferirTops() {
		const tops = [
			sol.codtipoper,
			req.codtipoper,
			compras.tops_pedido,
			compras.tops_solicitacao,
			compras.tops_requisicao
		]
			.join(',')
			.split(/[\s,;]+/)
			.filter((t) => /^\d+$/.test(t));
		if (!tops.length) {
			toast('Preencha ao menos uma TOP.', 'warning');
			return;
		}
		conferindo = true;
		try {
			const r = await pb.send<{ tops: TopConferida[] }>('/api/sankhya/tops', {
				method: 'POST',
				body: { tops: [...new Set(tops)] }
			});
			conferidas = r.tops;
		} catch (e) {
			toast(erroMsg(e), 'error', 8000);
		} finally {
			conferindo = false;
		}
	}

	async function salvarModo(gravacao: boolean, msg: string) {
		const ok = await enviar({ modo: { gravacao, operacoes } }, msg);
		if (ok) confirmarGravacao = false;
	}

	function escolherModo(gravacao: boolean) {
		if (gravacao === st?.modo.gravacao) return;
		if (gravacao) {
			entendi = false;
			confirmarGravacao = true;
		} else {
			salvarModo(false, 'Modo somente leitura ativado: nada será gravado no Sankhya.');
		}
	}

	async function salvarIA(ev: SubmitEvent) {
		ev.preventDefault();
		const body: Record<string, unknown> = { ia };
		if (chaveIA.trim()) body.chave_ia = chaveIA.trim();
		if (await enviar(body, 'Configuração da IA salva.')) chaveIA = '';
	}

	const SEGREDOS_OAUTH = [
		['token', 'X-Token (token do gateway)'],
		['client_secret', 'Client secret']
	] as const;
	const SEGREDOS_LEGADO = [
		['token', 'Token do gateway'],
		['appkey', 'AppKey'],
		['senha', 'Senha do usuário']
	] as const;
	const segredosVisiveis = $derived(conexao.auth === 'legado' ? SEGREDOS_LEGADO : SEGREDOS_OAUTH);
</script>

<svelte:head><title>Configurações · Sankhya IA</title></svelte:head>

<PageHeader
	title="Configurações"
	subtitle="Empresa, modo de operação, conexão com o Sankhya, compras e almoxarifado, IA e equipe."
/>

<div class="abas flex-nowrap overflow-x-auto" role="tablist" aria-label="Seções">
	{#each ABAS as [k, r] (k)}
		<button role="tab" aria-selected={aba === k} class="aba" onclick={() => irPara(k)}>{r}</button>
	{/each}
</div>

{#if carregando}
	<div class="card h-48 max-w-3xl animate-pulse"></div>
{:else}
	<div class="grid max-w-3xl gap-5">
		{#if st?.erro_segredo}
			<div class="card card-pad text-[13.5px]" style="border-color: var(--red)">
				Não foi possível ler as credenciais gravadas ({st.erro_segredo}). Confira a variável
				SANKHYA_MASTER_KEY do servidor ou grave as credenciais de novo.
			</div>
		{/if}

		{#if aba === 'empresa'}
			<form class="card card-pad grid gap-4" onsubmit={salvarEmpresa}>
				<h2 class="heading text-[16px] font-bold">Identidade</h2>
				<div class="flex flex-wrap items-center gap-4">
					<div
						class="flex h-20 w-40 items-center justify-center overflow-hidden rounded-xl border border-dashed border-line-soft bg-white"
					>
						{#if logoUrl && !removerLogo}
							<img src={logoUrl} alt="Logo" class="max-h-full max-w-full object-contain" />
						{:else}
							<span class="text-[12px] text-gray-500">sem logo</span>
						{/if}
					</div>
					<div class="grid gap-2">
						<label class="btn btn-ghost btn-sm cursor-pointer">
							<Icon nome="image" size={14} /> Escolher logo
							<input
								class="hidden"
								type="file"
								accept="image/png,image/jpeg,image/webp,image/svg+xml"
								onchange={escolherLogo}
							/>
						</label>
						{#if logoUrl && !removerLogo}
							<button
								type="button"
								class="btn btn-ghost btn-sm"
								onclick={() => ((removerLogo = true), (logoArquivo = null))}>Remover</button
							>
						{/if}
						<span class="field-hint">PNG, JPG, WebP ou SVG até 2 MB. Aparece no menu.</span>
					</div>
				</div>
				<label class="block">
					<span class="field-label">Nome da empresa</span>
					<input class="input" bind:value={nomeEmpresa} maxlength="160" />
				</label>
				<div class="flex justify-end"><button class="btn" disabled={salvando}>Salvar</button></div>
			</form>
		{:else if aba === 'sankhya'}
			<div
				class="card card-pad flex items-center gap-3 text-[13.5px]"
				style="border-color: {st?.ambiente === 'sankhya'
					? 'rgba(var(--teal-rgb), .5)'
					: 'var(--yellow)'}"
			>
				<Icon nome={st?.ambiente === 'sankhya' ? 'circle-check' : 'info'} size={18} />
				{#if st?.ambiente === 'sankhya'}
					Credenciais completas: as consultas e solicitações vão para o seu Sankhya.
				{:else}
					<span
						>Sem credenciais completas a aplicação usa um <strong>Sankhya simulado</strong> (catálogo
						de exemplo) para você testar o fluxo. Preencha abaixo para ligar no Sankhya de verdade.</span
					>
				{/if}
			</div>

			<form class="card card-pad grid gap-4" onsubmit={salvarSankhya}>
				<h2 class="heading text-[16px] font-bold">API Gateway do Sankhya</h2>
				<label class="block">
					<span class="field-label">URL do gateway</span>
					<input
						class="input"
						bind:value={conexao.base_url}
						placeholder="https://api.sankhya.com.br"
					/>
					<span class="field-hint"
						>Produção: https://api.sankhya.com.br · Sandbox: https://api.sandbox.sankhya.com.br</span
					>
				</label>
				<label class="block">
					<span class="field-label">Tipo de autenticação</span>
					<select class="input" bind:value={conexao.auth}>
						<option value="oauth">OAuth 2.0 (client_id + client_secret + X-Token)</option>
						<option value="legado">Login legado (token + appkey + usuário + senha)</option>
					</select>
				</label>
				{#if conexao.auth === 'oauth'}
					<label class="block">
						<span class="field-label">Client ID</span>
						<input class="input" bind:value={conexao.client_id} autocomplete="off" />
					</label>
				{:else}
					<label class="block">
						<span class="field-label">Usuário do Sankhya</span>
						<input class="input" bind:value={conexao.usuario} autocomplete="off" />
					</label>
				{/if}
				{#each segredosVisiveis as [k, rotulo] (k)}
					<div class="block">
						<label class="field-label" for="seg-{k}">{rotulo}</label>
						<div class="flex gap-2">
							<input
								id="seg-{k}"
								class="input flex-1"
								type="password"
								autocomplete="new-password"
								bind:value={segredo[k]}
								placeholder={st?.segredos?.[k]
									? '•••••••• (gravado — deixe vazio para manter)'
									: 'não informado'}
							/>
							{#if st?.segredos?.[k]}
								<button type="button" class="btn btn-ghost btn-sm" onclick={() => apagarSegredo(k)}
									>Apagar</button
								>
							{/if}
						</div>
					</div>
				{/each}
				<details>
					<summary class="cursor-pointer text-[13px] text-fg-dim">Avançado</summary>
					<label class="mt-3 block">
						<span class="field-label">Caminho de autenticação</span>
						<input
							class="input"
							bind:value={conexao.auth_path}
							placeholder={conexao.auth === 'legado' ? '/login' : '/authenticate'}
						/>
						<span class="field-hint">Só mude se o seu gateway usar outro endereço de login.</span>
					</label>
				</details>
				<p class="field-hint">
					As credenciais ficam cifradas no servidor e nunca voltam para a tela.
				</p>
				<div class="flex flex-wrap justify-end gap-2">
					<button type="button" class="btn btn-ghost" onclick={testar} disabled={testando}>
						{#if testando}<Icon nome="loader" size={15} class="spin" />{/if} Testar conexão
					</button>
					<button class="btn" disabled={salvando}>Salvar</button>
				</div>
				{#if teste}
					<div
						class="rounded-lg border px-3 py-2 text-[13px]"
						style="border-color: {teste.ok ? 'rgba(var(--teal-rgb), .5)' : 'var(--red)'}"
					>
						{#if teste.ok}
							Conexão OK{teste.ambiente === 'simulado' ? ' (Sankhya simulado)' : ''} — {teste
								.amostra?.length ?? 0} produto(s) lido(s).
						{:else}
							Falhou: {teste.erro}
						{/if}
					</div>
				{/if}
			</form>
		{:else if aba === 'modo'}
			<div class="card card-pad grid gap-4">
				<div>
					<h2 class="heading text-[16px] font-bold">O que a aplicação pode fazer no Sankhya</h2>
					<p class="field-hint">
						Vale para todos os caminhos: telas, IA dos orçamentos, Claude conectado (MCP) e API.
						Consultas (produtos, estoque, solicitações, pedidos, requisições) funcionam sempre.
					</p>
				</div>
				<div class="grid gap-3 sm:grid-cols-2" role="radiogroup" aria-label="Modo de operação">
					<button
						type="button"
						role="radio"
						aria-checked={!modoGravacao}
						class="rounded-xl border p-4 text-left transition"
						style={!modoGravacao
							? 'border-color: rgba(var(--teal-rgb), .6); background: rgba(var(--teal-rgb), .07)'
							: 'border-color: var(--border)'}
						disabled={salvando}
						onclick={() => escolherModo(false)}
					>
						<div class="flex items-center gap-2 font-semibold">
							<Icon nome="lock" size={16} /> Somente leitura
							<span class="ml-auto text-[11.5px] font-medium text-teal-text">Recomendado</span>
						</div>
						<p class="mt-1.5 text-[13px] text-fg-muted">
							Só consulta. Nada é criado nem alterado no Sankhya, por ninguém, nem pela IA.
						</p>
					</button>
					<button
						type="button"
						role="radio"
						aria-checked={modoGravacao}
						class="rounded-xl border p-4 text-left transition"
						style={modoGravacao
							? 'border-color: rgba(var(--red-rgb), .6); background: rgba(var(--red-rgb), .07)'
							: 'border-color: var(--border)'}
						disabled={salvando}
						onclick={() => escolherModo(true)}
					>
						<div class="flex items-center gap-2 font-semibold">
							<Icon nome="pencil" size={16} /> Permitir gravação
							<span class="ml-auto text-[11.5px] font-medium" style="color: var(--red)"
								><Icon nome="alert" size={12} /> Atenção</span
							>
						</div>
						<p class="mt-1.5 text-[13px] text-fg-muted">
							Operadores e administradores (e a IA, quando pedirem) podem lançar solicitações,
							requisições e cadastrar produtos no Sankhya.
						</p>
					</button>
				</div>

				{#if modoGravacao}
					<div class="grid gap-2 rounded-xl border border-line-soft p-4">
						<div class="text-[13.5px] font-semibold">Operações liberadas</div>
						{#each OPERACOES as [k, rotulo, dica] (k)}
							<label class="flex items-start gap-2.5 text-[13.5px]">
								<input
									type="checkbox"
									class="mt-0.5"
									checked={operacoes[k] !== false}
									onchange={(e) => (operacoes[k] = e.currentTarget.checked)}
								/>
								<span>{rotulo}<span class="block text-[12px] text-fg-dim">{dica}</span></span>
							</label>
						{/each}
						<p class="field-hint">
							Nada é confirmado nem liberado automaticamente: as notas ficam pendentes para uma
							pessoa liberar no Sankhya.
						</p>
						<div class="flex justify-end">
							<button
								class="btn btn-sm"
								disabled={salvando}
								onclick={() => salvarModo(true, 'Operações atualizadas.')}>Salvar operações</button
							>
						</div>
					</div>
				{/if}
				<p class="field-hint">Toda mudança de modo fica registrada no Histórico.</p>
			</div>

			<ConfirmDialog
				bind:open={confirmarGravacao}
				title="Permitir gravação no Sankhya?"
				text="A partir de agora a aplicação poderá CRIAR registros no ERP de verdade: solicitações de compra, requisições ao almoxarifado e cadastros de produto. Isso vale para as telas, para a IA dos orçamentos, para o Claude conectado (MCP) e para as chaves de API com papel operador. As permissões finais são as do usuário integrador do Sankhya."
				confirmLabel="Permitir gravação"
				danger
				loading={salvando}
				disabled={!entendi}
				onconfirm={() =>
					salvarModo(true, 'Gravação liberada. Confira as operações permitidas abaixo.')}
			>
				<ul class="mt-3 list-disc pl-5 text-[13px] text-fg-muted">
					<li>Nada é confirmado nem liberado: as notas ficam pendentes no Sankhya.</li>
					<li>Teste antes no sandbox ou no modo simulado.</li>
					<li>Você pode voltar para “Somente leitura” a qualquer momento.</li>
				</ul>
				<label class="mt-4 flex items-start gap-2 text-[13.5px] font-medium">
					<input type="checkbox" class="mt-0.5" bind:checked={entendi} />
					Entendi que a aplicação vai gravar no Sankhya da empresa.
				</label>
			</ConfirmDialog>
		{:else if aba === 'compras'}
			<form class="grid gap-5" onsubmit={salvarCompras}>
				<section class="card card-pad grid gap-4">
					<div>
						<h2 class="heading text-[16px] font-bold">Solicitação de compra</h2>
						<p class="field-hint">
							Cabeçalho da nota criada pela tela, pela IA e pelo Claude. Fica pendente de liberação.
						</p>
					</div>
					<div class="grid gap-4 sm:grid-cols-2">
						{#each CAMPOS_SOL as [k, rotulo, dica] (k)}
							<label class="block">
								<span class="field-label"
									>{rotulo}{#if k === 'codtipoper'}<span class="text-red"> *</span>{/if}</span
								>
								<input class="input num" inputmode="numeric" pattern="[0-9]*" bind:value={sol[k]} />
								{#if dica}<span class="field-hint">{dica}</span>{/if}
							</label>
						{/each}
					</div>
				</section>

				<section class="card card-pad grid gap-4">
					<div>
						<h2 class="heading text-[16px] font-bold">Requisição ao almoxarifado</h2>
						<p class="field-hint">
							Nota de requisição de material, saindo do local do almoxarifado. Fica pendente de
							atendimento: a aplicação não baixa estoque.
						</p>
					</div>
					<div class="grid gap-4 sm:grid-cols-2">
						{#each CAMPOS_REQ as [k, rotulo, dica, obrig] (k)}
							<label class="block">
								<span class="field-label"
									>{rotulo}{#if obrig}<span class="text-red"> *</span>{/if}</span
								>
								<input class="input num" inputmode="numeric" pattern="[0-9]*" bind:value={req[k]} />
								{#if dica}<span class="field-hint">{dica}</span>{/if}
							</label>
						{/each}
					</div>
				</section>

				<section class="card card-pad grid gap-4">
					<div>
						<h2 class="heading text-[16px] font-bold">TOPs das consultas</h2>
						<p class="field-hint">
							Quais TOPs aparecem em cada lista. Separe por vírgula. As TOPs de criação acima já
							entram nas listas de solicitações e requisições.
						</p>
					</div>
					<label class="block">
						<span class="field-label">Pedidos de compra<span class="text-red"> *</span></span>
						<input class="input" bind:value={compras.tops_pedido} placeholder="Ex.: 1301, 1302" />
					</label>
					<div class="grid gap-4 sm:grid-cols-2">
						<label class="block">
							<span class="field-label">Outras TOPs de solicitação</span>
							<input class="input" bind:value={compras.tops_solicitacao} />
						</label>
						<label class="block">
							<span class="field-label">Outras TOPs de requisição</span>
							<input class="input" bind:value={compras.tops_requisicao} />
						</label>
					</div>
					<div class="flex flex-wrap items-center gap-2">
						<button
							type="button"
							class="btn btn-ghost btn-sm"
							onclick={conferirTops}
							disabled={conferindo}
						>
							{#if conferindo}<Icon nome="loader" size={14} class="spin" />{:else}<Icon
									nome="check-check"
									size={14}
								/>{/if} Conferir TOPs no Sankhya
						</button>
						<span class="field-hint">Confere o que está digitado (sem precisar salvar).</span>
					</div>
					{#if conferidas}
						<div class="overflow-x-auto rounded-lg border border-line-soft">
							<table class="table">
								<thead><tr><th>TOP</th><th>Descrição</th><th>TIPMOV</th></tr></thead>
								<tbody>
									{#each conferidas as t (t.codtipoper)}
										<tr>
											<td class="mono">{t.codtipoper}</td>
											<td>
												{#if t.erro}<span class="text-red">{t.erro}</span>
												{:else if !t.existe}<span class="text-red">não existe no Sankhya</span>
												{:else}{t.descricao}{/if}
											</td>
											<td class="mono">{t.tipmov ?? ''}</td>
										</tr>
									{/each}
								</tbody>
							</table>
						</div>
					{/if}
				</section>

				<section class="card card-pad grid gap-4">
					<div>
						<h2 class="heading text-[16px] font-bold">Cadastro de produto</h2>
						<p class="field-hint">
							Valores usados quando um produto novo é cadastrado pela aplicação.
						</p>
					</div>
					<div class="grid gap-4 sm:grid-cols-3">
						<label class="block">
							<span class="field-label">Grupo (CODGRUPOPROD)<span class="text-red"> *</span></span>
							<input class="input num" inputmode="numeric" bind:value={cadastro.codgrupoprod} />
						</label>
						<label class="block">
							<span class="field-label">Unidade padrão (CODVOL)</span>
							<input class="input" bind:value={cadastro.codvol} maxlength="6" placeholder="UN" />
						</label>
						<label class="block">
							<span class="field-label">Uso (USOPROD)</span>
							<input class="input" bind:value={cadastro.usoprod} maxlength="1" placeholder="C" />
							<span class="field-hint">C = consumo, R = revenda…</span>
						</label>
					</div>
					<label class="block">
						<span class="field-label">Campos obrigatórios extras</span>
						<textarea
							class="input mono min-h-[80px]"
							bind:value={extrasTexto}
							placeholder={'ORIGPROD=0\nAD_CAMPO=valor'}></textarea>
						<span class="field-hint"
							>Um por linha, no formato CAMPO=valor, para os campos que o seu Sankhya exige no
							cadastro.</span
						>
					</label>
				</section>
				<div class="flex justify-end"><button class="btn" disabled={salvando}>Salvar</button></div>
			</form>
		{:else if aba === 'ia'}
			<form class="card card-pad grid gap-4" onsubmit={salvarIA}>
				<h2 class="heading text-[16px] font-bold">Claude (API da Anthropic)</h2>
				<div class="block">
					<label class="field-label" for="chave-ia">Chave da API</label>
					<div class="flex gap-2">
						<input
							id="chave-ia"
							class="input flex-1"
							type="password"
							autocomplete="new-password"
							bind:value={chaveIA}
							placeholder={st?.ia.configurada
								? '•••••••• (configurada — deixe vazio para manter)'
								: 'sk-ant-…'}
						/>
						{#if st?.ia.configurada}
							<button
								type="button"
								class="btn btn-ghost btn-sm"
								onclick={() => enviar({ chave_ia: '' }, 'Chave removida.')}>Apagar</button
							>
						{/if}
					</div>
					<span class="field-hint">Crie em console.anthropic.com. Fica cifrada no servidor.</span>
				</div>
				<div class="grid gap-4 sm:grid-cols-2">
					<label class="block">
						<span class="field-label">Modelo</span>
						<select class="input" bind:value={ia.modelo}>
							<option value="claude-opus-5-5">Claude Opus 5.5 (mais preciso)</option>
							<option value="claude-sonnet-5-5">Claude Sonnet 5.5 (equilíbrio)</option>
							<option value="claude-haiku-5-5">Claude Haiku 5.5 (mais rápido e barato)</option>
						</select>
					</label>
					<label class="block">
						<span class="field-label">Esforço</span>
						<select class="input" bind:value={ia.esforco}>
							<option value="low">Baixo</option>
							<option value="medium">Médio</option>
							<option value="high">Alto</option>
							<option value="xhigh">Muito alto</option>
						</select>
						<span class="field-hint">Mais esforço = busca mais variações, demora e custa mais.</span
						>
					</label>
				</div>
				<div class="flex justify-end"><button class="btn" disabled={salvando}>Salvar</button></div>
			</form>
		{:else if aba === 'equipe'}
			<UsuariosAdmin />
		{/if}
	</div>
{/if}

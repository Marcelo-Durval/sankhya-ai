<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { pb } from '$lib/pocketbase';
	import { erroMsg } from '$lib/format';
	import { appConfig, rotuloPerfil, podeEscrever } from '$lib/config/app';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import ThemeToggle from '$lib/components/ThemeToggle.svelte';

	// Tela de consentimento do conector MCP (OAuth): o Claude manda a pessoa para cá; ela entra
	// com o próprio usuário e permite. O Claude passa a agir com o papel dela.
	const CAMPOS = [
		'client_id',
		'redirect_uri',
		'response_type',
		'code_challenge',
		'code_challenge_method',
		'state',
		'scope',
		'resource'
	];

	let pedido = $state<Record<string, string>>({});
	let cliente = $state<{ nome: string; destino: string } | null>(null);
	let gravacao = $state(false);
	let erro = $state('');
	let enviando = $state(false);
	let usuario = $state<{ nome?: string; email?: string; username?: string; papel?: string }>({});

	onMount(async () => {
		if (!pb.authStore.isValid) {
			goto('/login?voltar=' + encodeURIComponent(location.pathname + location.search), {
				replaceState: true
			});
			return;
		}
		usuario = (pb.authStore.record ?? {}) as typeof usuario;
		const q = new URLSearchParams(location.search);
		const p: Record<string, string> = {};
		for (const k of CAMPOS) p[k] = q.get(k) ?? '';
		pedido = p;
		try {
			cliente = await pb.send('/api/sankhya/oauth/cliente?' + q.toString(), {});
			const st = await pb.send('/api/sankhya/status', {}).catch(() => null);
			gravacao = !!st?.modo?.gravacao;
		} catch (e) {
			erro = erroMsg(e);
		}
	});

	async function responder(permitir: boolean) {
		enviando = true;
		try {
			const r = await pb.send('/api/sankhya/oauth/aprovar', {
				method: 'POST',
				body: { ...pedido, permitir }
			});
			location.href = r.redirect;
		} catch (e) {
			erro = erroMsg(e);
			enviando = false;
		}
	}

	function trocarConta() {
		pb.authStore.clear();
		goto('/login?voltar=' + encodeURIComponent(location.pathname + location.search));
	}

	const escreve = $derived(podeEscrever(usuario.papel));
</script>

<svelte:head><title>Autorizar acesso | {appConfig.nome}</title></svelte:head>

<div class="relative flex min-h-screen items-center justify-center p-4">
	<div class="absolute top-4 right-4"><ThemeToggle /></div>

	<div class="w-full max-w-[460px]">
		<div class="mb-6 flex items-center justify-center gap-3">
			<div
				class="heading flex h-12 w-12 items-center justify-center rounded-2xl bg-accent text-[17px] font-extrabold text-accent-ink"
			>
				{appConfig.sigla}
			</div>
			<span class="text-fg-dim"><Icon nome="plug" size={18} /></span>
			<div
				class="flex h-12 w-12 items-center justify-center rounded-2xl border border-line bg-surface-2"
			>
				<Icon nome="sparkles" size={22} />
			</div>
		</div>

		<div class="card grid gap-5 p-6" style="box-shadow: 0 30px 80px -40px rgba(0,0,0,.6)">
			{#if erro}
				<div class="grid gap-2 text-center">
					<h1 class="heading text-[19px] font-bold">Não foi possível conectar</h1>
					<p class="text-[13.5px] text-fg-muted">{erro}</p>
				</div>
			{:else if !cliente}
				<div class="h-40 animate-pulse rounded-xl bg-surface-2"></div>
			{:else}
				<div class="grid gap-1.5 text-center">
					<h1 class="heading text-[19px] leading-snug font-bold">
						{cliente.nome} quer acessar o {appConfig.nome}
					</h1>
					<p class="text-[13px] text-fg-dim">
						Ele vai usar as funções desta aplicação como você, com as suas permissões.
					</p>
				</div>

				<div class="flex items-center gap-3 rounded-xl border border-line px-3.5 py-3">
					<span class="text-fg-dim"><Icon nome="user" size={18} /></span>
					<div class="min-w-0 flex-1">
						<div class="truncate text-[14px] font-semibold">
							{usuario.nome || usuario.username || usuario.email}
						</div>
						<div class="text-[12.5px] text-fg-dim">
							{rotuloPerfil[usuario.papel ?? ''] ?? usuario.papel}
						</div>
					</div>
					<button class="btn btn-ghost btn-sm" onclick={trocarConta}>Trocar</button>
				</div>

				<ul class="grid gap-2.5 text-[13.5px]">
					<li class="flex gap-2.5">
						<span class="mt-0.5" style="color: var(--green)"><Icon nome="check" size={16} /></span>
						Consultar produtos, estoque, solicitações, pedidos de compra e requisições no Sankhya
					</li>
					{#if escreve && gravacao}
						<li class="flex gap-2.5">
							<span class="mt-0.5" style="color: var(--yellow)"
								><Icon nome="alert" size={16} /></span
							>
							<span
								>Criar solicitações de compra, requisições e cadastros
								<strong>quando você pedir</strong>. As notas ficam pendentes de liberação no
								Sankhya.</span
							>
						</li>
					{:else}
						<li class="flex gap-2.5 text-fg-dim">
							<span class="mt-0.5"><Icon nome="lock" size={16} /></span>
							{escreve
								? 'Gravação desligada (modo somente leitura): nada será gravado no Sankhya.'
								: 'Seu perfil é só de consulta: nada será gravado no Sankhya.'}
						</li>
					{/if}
					<li class="flex gap-2.5 text-fg-dim">
						<span class="mt-0.5"><Icon nome="key" size={16} /></span>
						Você pode desconectar quando quiser em “Conectar ao Claude”.
					</li>
				</ul>

				<div class="grid grid-cols-2 gap-2.5">
					<button class="btn btn-ghost" disabled={enviando} onclick={() => responder(false)}
						>Negar</button
					>
					<button class="btn" disabled={enviando} onclick={() => responder(true)}>Permitir</button>
				</div>
				{#if cliente.destino}
					<p class="text-center text-[12px] text-fg-dim">
						Depois de permitir você volta para <strong>{cliente.destino}</strong>.
					</p>
				{/if}
			{/if}
		</div>
	</div>
</div>

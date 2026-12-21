<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { pb, SESSAO_EXPIRADA_KEY } from '$lib/pocketbase';
	import { login } from '$lib/services/auth';
	import { appConfig, rotaInicialParaPapel } from '$lib/config/app';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
	import ThemeToggle from '$lib/components/ThemeToggle.svelte';

	let usuario = $state('');
	let senha = $state('');
	let erro = $state('');
	let carregando = $state(false);
	let mostrar = $state(false);
	let expirada = $state(false);

	// volta para onde a pessoa estava (ex.: autorizar o conector do Claude); só caminho interno
	function destino(padrao: string): string {
		const v = new URLSearchParams(location.search).get('voltar') || '';
		return v.startsWith('/') && !v.startsWith('//') && !v.startsWith('/\\') ? v : padrao;
	}

	onMount(() => {
		if (pb.authStore.isValid) {
			goto(destino('/'));
			return;
		}
		try {
			if (sessionStorage.getItem(SESSAO_EXPIRADA_KEY) === '1') {
				expirada = true;
				sessionStorage.removeItem(SESSAO_EXPIRADA_KEY);
			}
		} catch {
			// sessionStorage indisponível — só não mostra o aviso
		}
	});

	async function entrar(ev: SubmitEvent) {
		ev.preventDefault();
		erro = '';
		carregando = true;
		try {
			const u = await login(usuario.trim(), senha);
			goto(destino(rotaInicialParaPapel(u?.papel)));
		} catch (e) {
			erro = e instanceof Error ? e.message : 'Não foi possível entrar.';
		} finally {
			carregando = false;
		}
	}
</script>

<svelte:head><title>Entrar | {appConfig.nome}</title></svelte:head>

<div class="relative flex min-h-screen items-center justify-center p-4">
	<div class="absolute top-4 right-4"><ThemeToggle /></div>

	<div class="w-full max-w-[420px]">
		<div class="mb-7 flex flex-col items-center gap-3 text-center">
			<div
				class="heading flex h-16 w-16 items-center justify-center rounded-2xl bg-accent text-[22px] font-extrabold text-accent-ink shadow-lg"
			>
				{appConfig.sigla}
			</div>
			<div>
				<h1 class="heading text-[26px] leading-tight font-extrabold">{appConfig.nome}</h1>
				<p class="label-caps mt-1.5">{appConfig.descricao}</p>
			</div>
		</div>

		<form
			class="card grid gap-4 p-6"
			onsubmit={entrar}
			style="box-shadow: 0 30px 80px -40px rgba(0,0,0,.6)"
		>
			{#if expirada && !erro}
				<div
					class="rounded-xl px-3.5 py-2.5 text-[13px]"
					style="background:var(--yellow-soft);color:var(--yellow)"
					role="alert"
				>
					Sua sessão expirou. Entre novamente.
				</div>
			{/if}

			<label class="block">
				<span class="field-label">Usuário ou e-mail</span>
				<div class="relative">
					<span class="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-fg-dim"
						><Icon nome="user" size={16} /></span
					>
					<input
						class="input"
						style="padding-left: 40px"
						type="text"
						autocomplete="username"
						bind:value={usuario}
						required
						placeholder="voce@empresa.com"
					/>
				</div>
			</label>

			<label class="block">
				<span class="field-label">Senha</span>
				<div class="relative">
					<span class="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-fg-dim"
						><Icon nome="lock" size={16} /></span
					>
					<input
						class="input"
						style="padding-left: 40px; padding-right: 42px"
						type={mostrar ? 'text' : 'password'}
						autocomplete="current-password"
						bind:value={senha}
						required
						placeholder="••••••••"
					/>
					<button
						type="button"
						class="absolute top-1/2 right-3 -translate-y-1/2 text-fg-dim hover:text-fg"
						onclick={() => (mostrar = !mostrar)}
						aria-label={mostrar ? 'Ocultar senha' : 'Mostrar senha'}
					>
						<Icon nome={mostrar ? 'eye-off' : 'eye'} size={16} />
					</button>
				</div>
			</label>

			{#if erro}
				<div
					class="rounded-xl px-3.5 py-2.5 text-[13px]"
					style="background:var(--red-soft);color:var(--red-text)"
					role="alert"
				>
					{erro}
				</div>
			{/if}

			<button class="btn w-full py-3" type="submit" disabled={carregando}>
				{#if carregando}<span class="spin"><Icon nome="loader" size={15} /></span> Entrando…{:else}Entrar{/if}
			</button>
		</form>
	</div>
</div>

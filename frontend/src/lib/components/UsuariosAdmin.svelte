<script lang="ts">
	import { onMount } from 'svelte';
	import { pb } from '$lib/pocketbase';
	import { appState } from '$lib/state.svelte';
	import { rotuloPerfil, PAPEIS } from '$lib/config/app';
	import { erroMsg } from '$lib/format';
	import { toast } from '$lib/services/toast';
	import type { AppUser } from '$lib/stores/authStore';
	import Modal from '$lib/components/ui/Modal.svelte';
	import Avatar from '$lib/components/ui/Avatar.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';

	let usuarios = $state<AppUser[]>([]);
	let carregando = $state(true);
	let aberto = $state(false);
	let salvando = $state(false);
	let f = $state({ nome: '', email: '', username: '', papel: 'operador', senha: '' });

	const eu = $derived(appState.usuario?.id);

	onMount(async () => {
		try {
			usuarios = await pb.collection('users').getFullList<AppUser>({ sort: 'nome' });
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			carregando = false;
		}
	});

	function novo() {
		f = { nome: '', email: '', username: '', papel: 'operador', senha: gerarSenha() };
		aberto = true;
	}

	function gerarSenha(): string {
		const alfabeto = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789';
		const bytes = crypto.getRandomValues(new Uint8Array(12));
		return Array.from(bytes, (b) => alfabeto[b % alfabeto.length]).join('');
	}

	async function criar(ev: SubmitEvent) {
		ev.preventDefault();
		salvando = true;
		try {
			const u = await pb.collection('users').create<AppUser>({
				nome: f.nome.trim(),
				email: f.email.trim().toLowerCase(),
				username: f.username.trim().toLowerCase(),
				papel: f.papel,
				ativo: true,
				password: f.senha,
				passwordConfirm: f.senha
			});
			usuarios = [...usuarios, u];
			// a senha só aparece agora: quem cria entrega para a pessoa
			toast(`Usuário criado. Senha inicial: ${f.senha}`, 'success', 20000);
			aberto = false;
		} catch (e) {
			toast(erroMsg(e), 'error');
		} finally {
			salvando = false;
		}
	}

	async function alterar(u: AppUser, campos: Record<string, unknown>) {
		try {
			const r = await pb.collection('users').update<AppUser>(u.id, campos);
			usuarios = usuarios.map((x) => (x.id === r.id ? r : x));
		} catch (e) {
			toast(erroMsg(e), 'error');
		}
	}
</script>

<section class="card card-pad grid gap-4">
	<div class="flex items-center justify-between gap-2">
		<h2 class="heading text-[16px] font-bold">Equipe</h2>
		<button class="btn btn-sm" onclick={novo}><Icon nome="plus" size={14} /> Novo usuário</button>
	</div>

	{#if carregando}
		<div class="h-20 animate-pulse rounded-xl bg-surface-5"></div>
	{:else}
		<ul class="grid gap-2">
			{#each usuarios as u (u.id)}
				<li
					class="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-surface-5 px-3 py-2.5"
				>
					<span class="flex min-w-0 items-center gap-2.5">
						<Avatar nome={u.nome || u.email} size={30} />
						<span class="min-w-0">
							<span class="block truncate text-[13.5px] font-semibold">
								{u.nome || u.email}{#if u.ativo === false}<span
										class="ml-1.5 text-[11px] text-fg-dim">(inativo)</span
									>{/if}
							</span>
							<span class="block truncate text-[12px] text-fg-muted">
								{u.email}{u.username ? ' · @' + u.username : ''}
							</span>
						</span>
					</span>
					<span class="flex items-center gap-2">
						<select
							class="input py-1 text-[12.5px]"
							value={u.papel}
							disabled={u.id === eu}
							onchange={(e) => alterar(u, { papel: e.currentTarget.value })}
							aria-label="Papel"
						>
							{#each Object.values(PAPEIS) as p (p)}<option value={p}>{rotuloPerfil[p]}</option
								>{/each}
						</select>
						{#if u.id !== eu}
							<button
								class="btn btn-ghost btn-sm"
								onclick={() => alterar(u, { ativo: u.ativo === false })}
							>
								{u.ativo === false ? 'Reativar' : 'Desativar'}
							</button>
						{/if}
					</span>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<Modal bind:open={aberto} title="Novo usuário" size="sm">
	<form onsubmit={criar} class="grid gap-3.5">
		<label class="block">
			<span class="field-label">Nome</span>
			<input class="input" bind:value={f.nome} required maxlength="120" />
		</label>
		<label class="block">
			<span class="field-label">E-mail</span>
			<input class="input" type="email" bind:value={f.email} required />
		</label>
		<label class="block">
			<span class="field-label">Usuário (opcional, para entrar sem e-mail)</span>
			<input class="input" bind:value={f.username} pattern="[a-z0-9._\-]*" maxlength="60" />
		</label>
		<label class="block">
			<span class="field-label">Papel</span>
			<select class="input" bind:value={f.papel}>
				{#each Object.values(PAPEIS) as p (p)}<option value={p}>{rotuloPerfil[p]}</option>{/each}
			</select>
		</label>
		<label class="block">
			<span class="field-label">Senha inicial</span>
			<input class="input mono" bind:value={f.senha} required minlength="8" />
		</label>
		<button class="btn" type="submit" disabled={salvando}>Criar usuário</button>
	</form>
</Modal>

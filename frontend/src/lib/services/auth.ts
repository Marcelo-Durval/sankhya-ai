import { goto } from '$app/navigation';
import { pb, encerrarSessaoExpirada } from '$lib/pocketbase';
import { authStore, type AppUser } from '$lib/stores/authStore';
import { appState } from '$lib/state.svelte';

/**
 * Traduz o erro do PocketBase pra uma mensagem que ajude a pessoa a saber o
 * que fazer: sem `status` normalmente é falha de rede (servidor fora do ar,
 * sem internet) — bem diferente de senha errada (400), então merece um
 * aviso diferente em vez de cair tudo em "usuário ou senha inválidos".
 */
function extrairMensagemErro(error: unknown): string {
	const err = error as {
		status?: number;
		response?: { message?: string };
		data?: { message?: string };
		message?: string;
	} | null;

	// Erros que a gente mesmo lança (ex.: "Seu acesso está inativo...") já
	// vêm com a mensagem certa pra pessoa e não têm o formato de erro do
	// PocketBase (status/response/data) — usa como está, sem reclassificar.
	const pareceErroPocketBase =
		!!err && typeof err === 'object' && ('status' in err || 'response' in err || 'data' in err);
	if (!pareceErroPocketBase) {
		return error instanceof Error && error.message
			? error.message
			: 'Não foi possível realizar o login.';
	}

	if (err?.status === 429) {
		return err?.response?.message || 'Muitas tentativas. Aguarde alguns minutos.';
	}

	if (err?.status === 400) {
		return 'Usuário ou senha inválidos.';
	}

	if (!err?.status) {
		return 'Não foi possível conectar ao servidor. Verifique sua internet ou tente novamente em instantes.';
	}

	return (
		err?.response?.message ||
		err?.data?.message ||
		err?.message ||
		'Não foi possível realizar o login. Tente novamente.'
	);
}

function usuarioPodeAcessar(usuario: AppUser | null | undefined): boolean {
	if (!usuario) return false;
	if (usuario.ativo === false) return false;
	return true;
}

function aplicarUsuario(usuario: AppUser): void {
	appState.usuario = usuario;
	authStore.set(usuario);
}

/** Login com username ou e-mail, conforme os Identity Fields configurados no PocketBase. */
/** O usuário tem 2FA: repita o login informando o código do autenticador (ou de recuperação). */
export class OtpNecessario extends Error {
	constructor() {
		super('Informe o código do aplicativo autenticador.');
	}
}

export async function login(identity: string, password: string, otp?: string): Promise<AppUser> {
	// e-mail e nome de usuário são guardados em minúsculas; quem digita "Carla" entra igual
	let usuarioLogin = String(identity || '').trim();
	if (!usuarioLogin.includes('@')) usuarioLogin = usuarioLogin.toLowerCase();

	if (!usuarioLogin) throw new Error('Informe o usuário.');
	if (!password) throw new Error('Informe a senha.');

	try {
		const authData = await pb.collection('users').authWithPassword(
			usuarioLogin,
			password,
			// o SDK troca o corpo padrão por este: identity/password precisam ir junto
			otp ? { body: { identity: usuarioLogin, password, otp: otp.trim() } } : undefined
		);
		const usuario = (authData?.record || pb.authStore.record) as AppUser;

		if (!usuarioPodeAcessar(usuario)) {
			pb.authStore.clear();
			appState.usuario = null;
			authStore.set(null);
			throw new Error('Seu acesso está inativo. Fale com o administrador.');
		}

		aplicarUsuario(usuario);
		return usuario;
	} catch (error) {
		const cod = (error as { response?: { data?: { otp?: { code?: string } } } })?.response?.data
			?.otp?.code;
		if (cod === 'otp_required') throw new OtpNecessario();
		if (cod === 'otp_invalid') throw new Error('Código inválido ou expirado.');
		console.error('Erro no login:', error);
		throw new Error(extrairMensagemErro(error));
	}
}

/** Carrega sessão existente do PocketBase (chamar no mount do layout raiz). */
export function carregarSessao(): AppUser | null {
	if (pb.authStore.isValid && pb.authStore.record) {
		const usuario = pb.authStore.record as AppUser;

		if (usuarioPodeAcessar(usuario)) {
			aplicarUsuario(usuario);
			return usuario;
		}

		pb.authStore.clear();
	}

	appState.usuario = null;
	authStore.set(null);
	return null;
}

export function logout(): void {
	pb.authStore.clear();
	appState.usuario = null;
	authStore.set(null);
}

/** Encerra por sessão expirada (ex.: chamado externamente); ver src/lib/pocketbase.ts. */
export function encerrarPorSessaoExpirada(): void {
	encerrarSessaoExpirada();
	appState.usuario = null;
	authStore.set(null);
}

export function usuarioAtual(): AppUser | null {
	return (appState.usuario as AppUser) || (pb.authStore.record as AppUser) || null;
}

export function getPerfil(usuario?: AppUser | null): string {
	return String((usuario ?? usuarioAtual())?.papel || '').trim();
}

export function temPerfil(perfis: string | string[]): boolean {
	const perfil = getPerfil().toLowerCase();
	const lista = Array.isArray(perfis) ? perfis : [perfis];
	return lista.map((p) => String(p).toLowerCase()).includes(perfil);
}

/**
 * Guarda de acesso pro lado do cliente: chame no `onMount` de uma rota
 * restrita (ex.: área /configuracoes, só pro perfil admin). A permissão de
 * verdade é sempre a regra do PocketBase (ver migrations) — isso aqui só
 * evita mostrar uma tela quebrada/vazia pra quem não devia nem estar nela.
 */
export function exigirPerfil(perfis: string | string[]): boolean {
	if (temPerfil(perfis)) return true;
	goto('/');
	return false;
}

/** Troca a senha do usuário logado (exige a senha atual). */
export async function trocarSenha(params: {
	senhaAtual: string;
	novaSenha: string;
	confirmarNovaSenha: string;
}): Promise<void> {
	const usuarioId = usuarioAtual()?.id;
	if (!usuarioId) throw new Error('Usuário autenticado não identificado.');

	await pb.collection('users').update(usuarioId, {
		oldPassword: params.senhaAtual,
		password: params.novaSenha,
		passwordConfirm: params.confirmarNovaSenha
	});
}

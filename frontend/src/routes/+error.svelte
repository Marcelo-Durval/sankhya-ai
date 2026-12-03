<script lang="ts">
	import { page } from '$app/state';
	import { appConfig } from '$lib/config/app';
	import { AlertTriangle } from '@lucide/svelte';

	/**
	 * Página de erro global do SvelteKit (404, 500, erros lançados em
	 * load/actions). Sem isso, o SvelteKit cai na página padrão dele — sem
	 * estilo nenhum, destoando do resto do app. Fica em src/routes (fora dos
	 * grupos de rota) porque cobre qualquer página, autenticada ou não.
	 */
	const status = $derived(page.status);
	const mensagem = $derived(page.error?.message || 'Algo deu errado.');

	const titulo = $derived(status === 404 ? 'Página não encontrada' : 'Algo deu errado');
</script>

<svelte:head>
	<title>{status} | {appConfig.nome}</title>
</svelte:head>

<div
	class="relative flex min-h-screen items-center justify-center overflow-hidden bg-slate-100 p-4 dark:bg-slate-950"
>
	<div
		class="pointer-events-none absolute -top-24 -left-24 h-80 w-80 rounded-full bg-blue-200/50 blur-3xl dark:bg-indigo-500/20"
	></div>
	<div
		class="pointer-events-none absolute -right-24 -bottom-24 h-80 w-80 rounded-full bg-indigo-200/40 blur-3xl dark:bg-sky-500/10"
	></div>

	<div class="relative flex w-full max-w-md flex-col items-center">
		<div
			class="w-full overflow-hidden rounded-[28px] border border-white/60 bg-white/80 shadow-[0_25px_80px_-30px_rgba(15,23,42,0.5)] backdrop-blur-2xl dark:border-slate-700/70 dark:bg-slate-900/80"
		>
			<div class="h-1.5 w-full bg-gradient-to-r from-blue-500 via-indigo-500 to-sky-400"></div>

			<div class="flex flex-col items-center gap-3 px-8 pt-9 pb-8 text-center">
				<div
					class="flex h-16 w-16 items-center justify-center rounded-2xl bg-gradient-to-br from-blue-600 via-indigo-600 to-sky-500 text-white shadow-lg"
				>
					<AlertTriangle class="h-7 w-7" />
				</div>

				<div>
					<p
						class="text-sm font-semibold tracking-widest text-blue-600 uppercase dark:text-blue-400"
					>
						Erro {status}
					</p>
					<h1 class="mt-1 text-xl font-semibold tracking-tight text-slate-900 dark:text-white">
						{titulo}
					</h1>
					<p class="mt-2 text-sm text-slate-500 dark:text-slate-400">
						{mensagem}
					</p>
				</div>

				<a
					href="/"
					class="mt-3 inline-flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-slate-900 to-slate-800 px-4 py-2.5 text-sm font-semibold text-white shadow-lg transition hover:from-slate-800 hover:to-slate-700 dark:from-blue-600 dark:to-indigo-600 dark:hover:from-blue-500 dark:hover:to-indigo-500"
				>
					Voltar ao início
				</a>
			</div>
		</div>
	</div>
</div>

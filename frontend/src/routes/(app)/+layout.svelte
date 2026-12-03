<script lang="ts">
	import type { Snippet } from 'svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { pb, encerrarSessaoExpirada } from '$lib/pocketbase';
	import { authStore, type AppUser } from '$lib/stores/authStore';
	import { appState } from '$lib/state.svelte';
	import { rotaInicialParaPapel } from '$lib/config/app';
	import { rotaPermitida } from '$lib/config/nav';
	import AppShell from '$lib/components/AppShell.svelte';
	import { iniciarTour } from '$lib/tour/tour.svelte';
	import { tourParaPapel } from '$lib/tour/tours';

	let { children }: { children?: Snippet } = $props();

	// Guarda de rota + hidratação de sessão deste grupo (só o que exige estar autenticado).
	let isValid = $state(false);
	let ready = $state(false);

	function refreshAuth() {
		isValid = pb.authStore.isValid;
		const usuario = isValid ? (pb.authStore.record as AppUser) : null;
		authStore.set(usuario);
		appState.usuario = usuario;
	}

	// Uma aba aberta além da expiração do token só descobriria ao carregar algo: reavalia
	// periodicamente e ao voltar para a aba.
	function reavaliarSessao(): void {
		if (pb.authStore.isValid) return;
		if (!pb.authStore.token && !pb.authStore.record) return;
		encerrarSessaoExpirada();
	}

	onMount(() => {
		refreshAuth();
		ready = true;
		const unsubscribe = pb.authStore.onChange(() => refreshAuth());
		const intervalId = setInterval(reavaliarSessao, 60_000);
		const onVisibility = () => {
			if (document.visibilityState === 'visible') reavaliarSessao();
		};
		document.addEventListener('visibilitychange', onVisibility);
		window.addEventListener('focus', reavaliarSessao);
		return () => {
			unsubscribe();
			clearInterval(intervalId);
			document.removeEventListener('visibilitychange', onVisibility);
			window.removeEventListener('focus', reavaliarSessao);
		};
	});

	$effect(() => {
		if (ready && !isValid) goto('/login');
	});

	// Tour guiado: 1º acesso (iniciarTour não faz nada se a pessoa já viu).
	let tourTentado = false;
	$effect(() => {
		if (!ready || !isValid || tourTentado) return;
		const p = String((appState.usuario as AppUser | null)?.papel ?? '');
		if (!p) return;
		tourTentado = true;
		const tour = tourParaPapel(p);
		if (tour) iniciarTour(tour);
	});

	// Guarda de interface por papel (ver rotaPermitida em src/lib/config/nav.ts).
	const papel = $derived(String((appState.usuario as AppUser | null)?.papel ?? ''));
	const permitido = $derived(!papel || rotaPermitida(page.url.pathname, papel));
	$effect(() => {
		if (ready && isValid && papel && !permitido) {
			goto(rotaInicialParaPapel(papel), { replaceState: true });
		}
	});
</script>

{#if ready && isValid && permitido}
	<AppShell>
		{@render children?.()}
	</AppShell>
{/if}

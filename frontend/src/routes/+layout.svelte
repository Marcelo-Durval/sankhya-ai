<script lang="ts">
	import '../app.css';
	import type { Snippet } from 'svelte';
	import Toasts from '$lib/components/Toasts.svelte';
	import { initTheme } from '$lib/theme.svelte';

	let { children }: { children?: Snippet } = $props();

	// Aplica o tema salvo antes de qualquer tela pintar (ssr=false → roda só no navegador).
	initTheme();
</script>

{@render children?.()}
<Toasts />

<script lang="ts">
	import { theme, toggleMode } from '$lib/theme.svelte';
	import Icon from '$lib/components/icons/DynamicIcon.svelte';
</script>

<button
	class="btn btn-ghost btn-icon"
	onclick={toggleMode}
	aria-label={theme.mode === 'dark' ? 'Usar tema claro' : 'Usar tema escuro'}
	title={theme.mode === 'dark' ? 'Tema claro' : 'Tema escuro'}
>
	<Icon nome={theme.mode === 'dark' ? 'sun' : 'moon'} size={16} />
</button>

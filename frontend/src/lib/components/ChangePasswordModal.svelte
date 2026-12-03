<script lang="ts">
	import { pb } from '$lib/pocketbase';
	import { trocarSenha, usuarioAtual } from '$lib/services/auth';
	import { toast } from '$lib/services/toast';
	import { erroMsg } from '$lib/format';
	import Modal from '$lib/components/ui/Modal.svelte';
	import Field from '$lib/components/ui/Field.svelte';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	let atual = $state('');
	let nova = $state('');
	let confirma = $state('');
	let enviando = $state(false);

	function limpar() {
		atual = nova = confirma = '';
	}

	async function salvar(ev: SubmitEvent) {
		ev.preventDefault();
		if (nova.length < 8) return toast('A nova senha precisa ter pelo menos 8 caracteres.', 'error');
		if (nova !== confirma) return toast('A confirmação não confere.', 'error');
		if (nova === atual) return toast('A nova senha precisa ser diferente da atual.', 'error');
		enviando = true;
		try {
			await trocarSenha({ senhaAtual: atual, novaSenha: nova, confirmarNovaSenha: confirma });
			// trocar a senha invalida o token atual — entra de novo em silêncio
			const email = usuarioAtual()?.email;
			if (email) await pb.collection('users').authWithPassword(email, nova);
			toast('Senha alterada.', 'success');
			open = false;
			limpar();
		} catch (e) {
			toast(erroMsg(e, 'Não foi possível trocar a senha.'), 'error');
		} finally {
			enviando = false;
		}
	}
</script>

<Modal bind:open title="Trocar senha" size="sm" onclose={limpar}>
	<form id="form-senha" class="grid gap-3.5" onsubmit={salvar}>
		<Field label="Senha atual" required
			><input
				class="input"
				type="password"
				autocomplete="current-password"
				bind:value={atual}
				required
			/></Field
		>
		<Field label="Nova senha" hint="Mínimo de 8 caracteres." required
			><input
				class="input"
				type="password"
				autocomplete="new-password"
				bind:value={nova}
				required
				minlength="8"
			/></Field
		>
		<Field label="Confirmar nova senha" required
			><input
				class="input"
				type="password"
				autocomplete="new-password"
				bind:value={confirma}
				required
			/></Field
		>
	</form>
	{#snippet footer()}
		<button class="btn btn-ghost" onclick={() => (open = false)} disabled={enviando}
			>Cancelar</button
		>
		<button class="btn" type="submit" form="form-senha" disabled={enviando}
			>{enviando ? 'Salvando…' : 'Salvar'}</button
		>
	{/snippet}
</Modal>

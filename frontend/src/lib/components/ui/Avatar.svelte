<script lang="ts">
	import { iniciais } from '$lib/format';
	let { nome = '', size = 34 }: { nome?: string; size?: number } = $props();
</script>

<div
	class="flex shrink-0 items-center justify-center rounded-full font-bold"
	style="width:{size}px;height:{size}px;font-size:{Math.round(
		size * 0.36
	)}px;background:var(--avatar-bg);color:var(--avatar-text)"
>
	{iniciais(nome)}
</div>

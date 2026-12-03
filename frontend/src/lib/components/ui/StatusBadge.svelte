<script lang="ts">
	let { status = '' }: { status?: string } = $props();

	type Cor = 'teal' | 'yellow' | 'blue' | 'red' | 'muted' | 'accent';
	const MAPA: Record<string, [string, Cor]> = {
		// instâncias
		pendente: ['Pendente', 'yellow'],
		provisionando: ['Provisionando', 'blue'],
		ativa: ['Ativa', 'teal'],
		parada: ['Parada', 'muted'],
		suspensa: ['Suspensa', 'yellow'],
		erro: ['Erro', 'red'],
		removida: ['Inativa', 'muted'],
		// financeiro
		atrasada: ['Atrasada', 'red'],
		vence_hoje: ['Vence hoje', 'yellow'],
		// comissões
		prevista: ['Prevista', 'muted'],
		liberada: ['A pagar', 'yellow'],
		paga: ['Paga', 'teal'],
		cancelada: ['Cancelada', 'red'],
		// chamados
		aberto: ['Aberto', 'blue'],
		em_analise: ['Em análise', 'blue'],
		escalado: ['Com o dev', 'accent'],
		resolvido: ['Resolvido', 'teal'],
		fechado: ['Fechado', 'muted'],
		// prioridade
		baixa: ['Baixa', 'muted'],
		media: ['Média', 'blue'],
		alta: ['Alta', 'yellow'],
		urgente: ['Urgente', 'red'],
		// notas fiscais
		rascunho: ['Rascunho', 'muted'],
		processando: ['Processando', 'blue'],
		concluido: ['Concluído', 'teal'],
		autorizada: ['Autorizada', 'teal'],
		rejeitada: ['Rejeitada', 'red'],
		denegada: ['Denegada', 'red'],
		// cotações
		enviada: ['Enviada', 'blue'],
		aprovada: ['Aprovada', 'teal'],
		recusada: ['Recusada', 'red'],
		convertida: ['Virou nota', 'teal'],
		// vendas e financeiro
		parcial: ['Parcial', 'yellow'],
		faturado: ['Faturado', 'teal'],
		previsto: ['Previsto', 'muted'],
		confirmado: ['Confirmado', 'blue'],
		pago: ['Baixado', 'teal'],
		atrasado: ['Atrasado', 'red'],
		// compras
		aberta: ['Aberta', 'blue'],
		atendida: ['Virou pedido', 'teal'],
		recebida: ['Preço recebido', 'blue'],
		escolhida: ['Escolhida', 'blue'],
		concluida: ['Concluída', 'teal'],
		descartada: ['Descartada', 'muted'],
		enviado: ['Enviado', 'blue'],
		recebido: ['Recebido', 'teal'],
		cancelado: ['Cancelado', 'red'],
		// genérico / containers
		ativo: ['Ativo', 'teal'],
		inativo: ['Inativo', 'red'],
		running: ['Rodando', 'teal'],
		exited: ['Parado', 'muted'],
		restarting: ['Reiniciando', 'yellow'],
		paused: ['Pausado', 'yellow'],
		created: ['Criado', 'muted'],
		dead: ['Morto', 'red']
	};
	const CORES: Record<Cor, [string, string]> = {
		teal: ['var(--teal-text)', 'rgba(var(--teal-rgb), .14)'],
		yellow: ['var(--yellow)', 'rgba(var(--yellow-rgb), .14)'],
		blue: ['var(--blue)', 'rgba(var(--blue-rgb), .16)'],
		red: ['var(--red)', 'rgba(var(--red-rgb), .14)'],
		muted: ['var(--text-muted)', 'rgba(var(--text-rgb), .08)'],
		accent: ['var(--accent)', 'rgba(var(--accent-rgb), .14)']
	};

	const [rotulo, cor] = $derived(MAPA[status] ?? [status || '—', 'muted' as Cor]);
	const [fg, bg] = $derived(CORES[cor]);
</script>

<span
	class="inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-[12px] font-medium whitespace-nowrap"
	style="color:{fg};background:{bg}"
>
	<span
		class="h-1.5 w-1.5 rounded-full {status === 'provisionando' || status === 'processando'
			? 'animate-pulse'
			: ''}"
		style="background:{fg}"
	></span>
	{rotulo}
</span>

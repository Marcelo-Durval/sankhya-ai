// Ferramentas (funções) expostas por esta ferramenta. Uma única definição
// serve aos três caminhos: API REST, servidor MCP (para o Claude usar
// direto) e o modo IA interno (Claude via API da Anthropic).

const prop = {
	termo: { type: 'string', description: 'Texto a procurar (descrição, referência ou código).' },
	codprod: { type: 'integer', description: 'Código interno do produto no Sankhya (CODPROD).' }
};

export const FERRAMENTAS = [
	{
		nome: 'buscar_produtos',
		descricao:
			'Procura produtos no cadastro do Sankhya por descrição (todas as palavras precisam aparecer), ' +
			'pelo código interno (CODPROD) ou pela referência/código do fornecedor. Devolve CODPROD, descrição, ' +
			'referências, marca e unidade (CODVOL). Use termos curtos e o núcleo do nome (ex.: "PARAFUSO M8") e ' +
			'tente variações/sinônimos/abreviações se nada vier.',
		escrita: false,
		schema: {
			type: 'object',
			properties: {
				termo: prop.termo,
				limite: {
					type: 'integer',
					minimum: 1,
					maximum: 50,
					description: 'Máximo de resultados (padrão 15).'
				},
				somente_ativos: { type: 'boolean', description: 'Só produtos ativos (padrão true).' }
			},
			required: ['termo'],
			additionalProperties: false
		},
		executar: (c, a) =>
			c.sankhya.buscarProdutos({
				termo: a.termo,
				limite: a.limite ?? 15,
				somenteAtivos: a.somente_ativos ?? true
			})
	},
	{
		nome: 'obter_produto',
		descricao: 'Lê um produto do Sankhya pelo CODPROD exato.',
		escrita: false,
		schema: {
			type: 'object',
			properties: { codprod: prop.codprod },
			required: ['codprod'],
			additionalProperties: false
		},
		executar: async (c, a) =>
			(await c.sankhya.obterProduto({ codprod: a.codprod })) || { encontrado: false }
	},
	{
		nome: 'buscar_parceiros',
		descricao:
			'Procura parceiros (fornecedores/clientes) no Sankhya por nome, razão social, CNPJ/CPF ou CODPARC.',
		escrita: false,
		schema: {
			type: 'object',
			properties: {
				termo: prop.termo,
				limite: { type: 'integer', minimum: 1, maximum: 30 }
			},
			required: ['termo'],
			additionalProperties: false
		},
		executar: (c, a) => c.sankhya.buscarParceiros({ termo: a.termo, limite: a.limite ?? 10 })
	},
	{
		nome: 'criar_solicitacao_compra',
		descricao:
			'Cria no Sankhya uma solicitação de compra (nota pela TOP configurada) com os itens informados. ' +
			'A nota fica PENDENTE DE LIBERAÇÃO: esta ferramenta nunca confirma nem libera — isso é feito por uma ' +
			'pessoa no Sankhya. Só use com CODPROD confirmados por buscar_produtos/obter_produto. ' +
			'Campos de cabeçalho não informados usam os padrões configurados.',
		escrita: true,
		schema: {
			type: 'object',
			properties: {
				itens: {
					type: 'array',
					minItems: 1,
					maxItems: 200,
					items: {
						type: 'object',
						properties: {
							codprod: prop.codprod,
							quantidade: { type: 'number', exclusiveMinimum: 0 },
							codvol: {
								type: 'string',
								description: 'Unidade (ex.: UN, CX). Padrão: a do produto.'
							},
							valor_unitario: {
								type: 'number',
								minimum: 0,
								description: 'Preço unitário do orçamento, se houver.'
							},
							observacao: { type: 'string', description: 'Texto do item como veio no orçamento.' }
						},
						required: ['codprod', 'quantidade'],
						additionalProperties: false
					}
				},
				codparc: {
					type: 'integer',
					description: 'Parceiro (fornecedor) da solicitação, se aplicável.'
				},
				observacao: {
					type: 'string',
					description: 'Observação do cabeçalho (ex.: origem do orçamento).'
				},
				codtipoper: { type: 'integer', description: 'TOP. Omitir para usar a configurada.' },
				codemp: { type: 'integer' },
				codcencus: { type: 'integer', description: 'Centro de resultado.' },
				codnat: { type: 'integer', description: 'Natureza.' }
			},
			required: ['itens'],
			additionalProperties: false
		},
		executar: async (c, a) => {
			const dados = {
				itens: a.itens.map((i) => ({
					codprod: i.codprod,
					quantidade: i.quantidade,
					codvol: i.codvol,
					valorUnitario: i.valor_unitario,
					observacao: i.observacao
				})),
				observacao: a.observacao
			};
			if (a.codparc != null) dados.codParc = String(a.codparc);
			if (a.codtipoper != null) dados.codTipOper = String(a.codtipoper);
			if (a.codemp != null) dados.codEmp = String(a.codemp);
			if (a.codcencus != null) dados.codCenCus = String(a.codcencus);
			if (a.codnat != null) dados.codNat = String(a.codnat);
			return c.sankhya.criarSolicitacao(dados);
		}
	},
	{
		nome: 'consultar_nota',
		descricao:
			'Consulta o cabeçalho de uma nota/solicitação pelo número único (NUNOTA): status, pendência, valor.',
		escrita: false,
		schema: {
			type: 'object',
			properties: { nunota: { type: 'integer' } },
			required: ['nunota'],
			additionalProperties: false
		},
		executar: async (c, a) =>
			(await c.sankhya.consultarNota({ nunota: a.nunota })) || { encontrada: false }
	},
	{
		nome: 'consultar_sql',
		descricao:
			'Executa uma consulta SELECT somente-leitura no banco do Sankhya (DbExplorer). Use só quando as outras ' +
			'ferramentas não bastarem. Limite os resultados (ex.: FETCH FIRST 50 ROWS ONLY / TOP 50).',
		escrita: false,
		sql: true,
		schema: {
			type: 'object',
			properties: {
				sql: { type: 'string' },
				limite: { type: 'integer', minimum: 1, maximum: 500 }
			},
			required: ['sql'],
			additionalProperties: false
		},
		executar: (c, a) => c.sankhya.consultarSql({ sql: a.sql, limite: a.limite ?? 100 })
	}
];

/** Ferramentas disponíveis conforme a configuração. */
export function ferramentasAtivas({ permitirSql = false, somenteLeitura = false } = {}) {
	return FERRAMENTAS.filter((f) => (permitirSql || !f.sql) && (!somenteLeitura || !f.escrita));
}

/** Validação simples dos argumentos contra o schema (tipos e obrigatórios). */
export function validarArgs(schema, args, caminho = '') {
	const erros = [];
	const tipoOk = (s, x) => {
		switch (s.type) {
			case 'string':
				return typeof x === 'string';
			case 'integer':
				return Number.isInteger(x);
			case 'number':
				return typeof x === 'number' && Number.isFinite(x);
			case 'boolean':
				return typeof x === 'boolean';
			case 'array':
				return Array.isArray(x);
			case 'object':
				return x && typeof x === 'object' && !Array.isArray(x);
			default:
				return true;
		}
	};
	if (!tipoOk(schema, args)) return [`${caminho || 'argumentos'}: tipo esperado ${schema.type}`];
	if (schema.type === 'object') {
		for (const r of schema.required || [])
			if (args[r] === undefined || args[r] === null) erros.push(`${caminho}${r}: obrigatório`);
		for (const [k, val] of Object.entries(args)) {
			const s = schema.properties?.[k];
			if (!s) {
				if (schema.additionalProperties === false) erros.push(`${caminho}${k}: campo desconhecido`);
				continue;
			}
			if (val === undefined || val === null) continue;
			erros.push(...validarArgs(s, val, `${caminho}${k}.`).map((e) => e.replace(/\.:/, ':')));
		}
	} else if (schema.type === 'array') {
		if (schema.minItems && args.length < schema.minItems)
			erros.push(`${caminho}: mínimo ${schema.minItems} item(ns)`);
		if (schema.maxItems && args.length > schema.maxItems)
			erros.push(`${caminho}: máximo ${schema.maxItems} itens`);
		args.forEach((x, i) =>
			erros.push(...validarArgs(schema.items, x, `${caminho.replace(/\.$/, '')}[${i}].`))
		);
	} else if (typeof args === 'number') {
		if (schema.minimum != null && args < schema.minimum)
			erros.push(`${caminho}: mínimo ${schema.minimum}`);
		if (schema.maximum != null && args > schema.maximum)
			erros.push(`${caminho}: máximo ${schema.maximum}`);
		if (schema.exclusiveMinimum != null && args <= schema.exclusiveMinimum)
			erros.push(`${caminho}: deve ser maior que ${schema.exclusiveMinimum}`);
	}
	return erros;
}

/**
 * Executa uma ferramenta pelo nome, com validação, bloqueios e auditoria.
 * @param ctx { sankhya, armazem, permitirSql, somenteLeitura, origem }
 */
export async function executarFerramenta(ctx, nome, args = {}) {
	const f = ferramentasAtivas(ctx).find((x) => x.nome === nome);
	if (!f) {
		const err = new Error(`Ferramenta indisponível: ${nome}`);
		err.status = 404;
		throw err;
	}
	const erros = validarArgs(f.schema, args ?? {});
	if (erros.length) {
		const err = new Error('Argumentos inválidos: ' + erros.join('; '));
		err.status = 400;
		throw err;
	}
	const inicio = Date.now();
	try {
		const r = await f.executar(ctx, args ?? {});
		if (f.escrita)
			ctx.armazem?.auditar({
				acao: nome,
				origem: ctx.origem,
				ok: true,
				args,
				resultado: r,
				ms: Date.now() - inicio
			});
		return r;
	} catch (e) {
		if (f.escrita)
			ctx.armazem?.auditar({
				acao: nome,
				origem: ctx.origem,
				ok: false,
				args,
				erro: e.message,
				ms: Date.now() - inicio
			});
		throw e;
	}
}

// Modo IA: o Claude (API da Anthropic) lê o orçamento, procura cada item no
// Sankhya usando as ferramentas desta aplicação e, se pedido, monta a
// solicitação de compra — que fica pendente para liberação manual.
import Anthropic from '@anthropic-ai/sdk';
import { betaTool } from '@anthropic-ai/sdk/helpers/beta/json-schema';
import { ferramentasAtivas, executarFerramenta } from './ferramentas.mjs';

const SISTEMA = `Você é um assistente de compras integrado ao ERP Sankhya de uma empresa brasileira.
Você recebe um orçamento (texto, PDF ou imagem) e trabalha com as ferramentas disponíveis, que consultam o Sankhya de verdade.

Como trabalhar:
1. Leia o orçamento inteiro e liste cada item: descrição como veio, quantidade, unidade, preço unitário (se houver) e qualquer código/referência impresso.
2. Para cada item, procure o produto com buscar_produtos. Comece pela referência/código impresso, se houver; depois pelo núcleo da descrição (tipo + medida principal, ex.: "PARAFUSO M8"). Se nada vier, tente variações: sinônimos, abreviações comuns de cadastro (ex.: "PARAF", "SEXT", "ZINC"), sem acentos, menos palavras. Faça várias buscas em paralelo quando forem independentes.
3. Escolha o produto cujo cadastro corresponde ao item (tipo, medida, material, marca quando relevante). Nunca invente um CODPROD: só use códigos devolvidos pelas ferramentas. Se houver mais de um candidato plausível, marque a confiança como "media" e cite as alternativas.
4. Confiança: "alta" = mesmo produto sem dúvida; "media" = provável, mas com diferença ou ambiguidade a conferir; "baixa" = só parecido; "nao_encontrado" = nenhum candidato.

{{MODO}}

Resposta final, em português: um resumo curto (quantos itens, quantos encontrados, pontos de atenção) e, no fim, um bloco \`\`\`json com exatamente este formato:
{"itens":[{"item_orcamento":"...","quantidade":0,"unidade":"...","valor_unitario":null,"codprod":null,"descricao_sankhya":null,"codvol":null,"confianca":"alta|media|baixa|nao_encontrado","alternativas":[{"codprod":0,"descricao":"..."}],"observacao":"..."}],"nunota":null}`;

const MODO_BUSCAR = `Modo: SOMENTE CONSULTA. Não crie nada no Sankhya; apenas identifique os códigos.`;

const MODO_CRIAR = `Modo: CRIAR SOLICITAÇÃO. Depois de identificar os itens, chame criar_solicitacao_compra UMA vez, incluindo somente os itens com confiança "alta" (e "media" apenas se o usuário pediu explicitamente), com a quantidade, a unidade do cadastro (codvol) e o valor unitário do orçamento quando houver; em observacao de cada item coloque o texto original do orçamento. Itens fora da solicitação devem ser listados na resposta. A solicitação fica pendente de liberação — deixe isso claro e informe o NUNOTA devolvido.`;

/** Extrai o último bloco ```json da resposta, tolerando falhas. */
export function extrairJson(texto) {
	const blocos = [...String(texto || '').matchAll(/```json\s*([\s\S]*?)```/g)];
	if (!blocos.length) return null;
	try {
		return JSON.parse(blocos[blocos.length - 1][1]);
	} catch {
		return null;
	}
}

const TIPOS_DOC = { 'application/pdf': 'document' };
const TIPOS_IMG = ['image/png', 'image/jpeg', 'image/gif', 'image/webp'];

/** Monta o conteúdo da mensagem do usuário a partir de texto e/ou arquivo. */
export function montarConteudo({ texto, arquivo, instrucoes }) {
	const blocos = [];
	if (arquivo?.base64) {
		const tipo = String(arquivo.tipo || '').toLowerCase();
		const dados = String(arquivo.base64)
			.replace(/^data:[^,]*,/, '')
			.replace(/\s+/g, '');
		if (TIPOS_DOC[tipo]) {
			blocos.push({
				type: 'document',
				source: { type: 'base64', media_type: tipo, data: dados },
				title: arquivo.nome || 'orcamento.pdf'
			});
		} else if (TIPOS_IMG.includes(tipo)) {
			blocos.push({ type: 'image', source: { type: 'base64', media_type: tipo, data: dados } });
		} else if (tipo.startsWith('text/') || /\.(csv|txt|tsv)$/i.test(arquivo.nome || '')) {
			const txt = Buffer.from(dados, 'base64').toString('utf8');
			blocos.push({ type: 'text', text: `Arquivo "${arquivo.nome || 'orcamento'}":\n\n${txt}` });
		} else {
			const err = new Error(
				'Formato não suportado. Envie PDF, imagem (PNG/JPG/WEBP), CSV/TXT ou cole o texto. Planilhas Excel: salve como CSV ou PDF.'
			);
			err.status = 400;
			throw err;
		}
	}
	if (texto && String(texto).trim())
		blocos.push({ type: 'text', text: `Orçamento:\n\n${String(texto).trim()}` });
	if (!blocos.length) {
		const err = new Error('Envie o texto do orçamento ou um arquivo.');
		err.status = 400;
		throw err;
	}
	if (instrucoes && String(instrucoes).trim())
		blocos.push({
			type: 'text',
			text: `Instruções adicionais do usuário: ${String(instrucoes).trim()}`
		});
	return blocos;
}

/**
 * @param {object} p
 * @param {string} p.apiKey     chave da API da Anthropic
 * @param {object} p.ctx        contexto das ferramentas ({ sankhya, armazem, permitirSql, origem })
 * @param {'buscar'|'criar'} p.modo
 * @param {object} p.iaCfg      { modelo, esforco, maxIteracoes }
 * @param {Anthropic} [p.cliente]  (testes)
 */
export async function processarOrcamento({
	apiKey,
	ctx,
	modo = 'buscar',
	entrada,
	iaCfg,
	cliente
}) {
	const client = cliente || new Anthropic({ apiKey });
	const criar = modo === 'criar';
	const solicitacoes = [];
	const chamadas = [];

	const tools = ferramentasAtivas({ permitirSql: ctx.permitirSql, somenteLeitura: !criar }).map(
		(f) =>
			betaTool({
				name: f.nome,
				description: f.descricao,
				inputSchema: f.schema,
				run: async (input) => {
					const r = await executarFerramenta({ ...ctx, somenteLeitura: !criar }, f.nome, input);
					chamadas.push(f.nome);
					if (f.nome === 'criar_solicitacao_compra') solicitacoes.push(r);
					return JSON.stringify(r);
				}
			})
	);

	const final = await client.beta.messages.toolRunner({
		model: iaCfg.modelo,
		max_tokens: 16000,
		max_iterations: iaCfg.maxIteracoes,
		// Recusa de segurança é re-executada automaticamente em outro modelo.
		betas: ['server-side-fallback-2026-07-01'],
		fallbacks: 'default',
		output_config: { effort: iaCfg.esforco },
		cache_control: { type: 'ephemeral' },
		system: SISTEMA.replace('{{MODO}}', criar ? MODO_CRIAR : MODO_BUSCAR),
		tools,
		messages: [{ role: 'user', content: montarConteudo(entrada) }]
	});

	if (final.stop_reason === 'refusal') {
		const err = new Error('A IA recusou processar este conteúdo.');
		err.status = 422;
		throw err;
	}
	const texto = final.content
		.filter((b) => b.type === 'text')
		.map((b) => b.text)
		.join('\n')
		.trim();
	const estruturado = extrairJson(texto);
	return {
		resposta: texto.replace(/```json[\s\S]*?```\s*$/, '').trim(),
		itens: estruturado?.itens || [],
		solicitacoes,
		incompleto: final.stop_reason === 'max_tokens' || final.stop_reason === 'tool_use',
		ferramentasUsadas: chamadas.length,
		uso: final.usage
			? {
					entrada: final.usage.input_tokens,
					saida: final.usage.output_tokens,
					cache: final.usage.cache_read_input_tokens
				}
			: null
	};
}

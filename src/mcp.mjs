// Servidor MCP (Model Context Protocol), transporte "Streamable HTTP" sem
// estado: cada POST /mcp traz uma mensagem JSON-RPC e recebe a resposta em
// JSON. É assim que o Claude (claude.ai, Claude Desktop, Claude Code) se
// conecta a esta ferramenta e usa as funções dela diretamente.
import { ferramentasAtivas, executarFerramenta } from './ferramentas.mjs';

const VERSOES = ['2025-11-25', '2025-06-18', '2025-03-26', '2024-11-05'];

const INSTRUCOES = `Ferramenta de integração com o ERP Sankhya.
- Para achar códigos de produto de um orçamento: use buscar_produtos item a item (tente variações de termo se nada vier) e confirme com obter_produto quando preciso. Nunca invente CODPROD.
- criar_solicitacao_compra cria a solicitação PENDENTE DE LIBERAÇÃO; a liberação é sempre manual no Sankhya. Antes de criar, mostre ao usuário a lista de itens e códigos encontrados, a menos que ele já tenha pedido para criar direto.`;

function resultado(id, result) {
	return { jsonrpc: '2.0', id, result };
}
function erro(id, code, message) {
	return { jsonrpc: '2.0', id: id ?? null, error: { code, message } };
}

/**
 * Trata uma mensagem JSON-RPC. Devolve a resposta, ou null para notificações.
 * @param ctx contexto das ferramentas ({ sankhya, armazem, permitirSql, origem, versao })
 */
export async function tratarMensagemMcp(msg, ctx) {
	if (!msg || msg.jsonrpc !== '2.0' || typeof msg.method !== 'string')
		return erro(msg?.id, -32600, 'Requisição JSON-RPC inválida.');
	const { id, method, params = {} } = msg;
	const notificacao = id === undefined || id === null;
	if (notificacao) return null; // notifications/initialized, cancelled… nada a fazer

	switch (method) {
		case 'initialize': {
			const pedida = params.protocolVersion;
			return resultado(id, {
				protocolVersion: VERSOES.includes(pedida) ? pedida : VERSOES[0],
				capabilities: { tools: { listChanged: false } },
				serverInfo: { name: 'sankhya-ia', title: 'Sankhya IA', version: ctx.versao || '0.1.0' },
				instructions: INSTRUCOES
			});
		}
		case 'ping':
			return resultado(id, {});
		case 'tools/list':
			return resultado(id, {
				tools: ferramentasAtivas(ctx).map((f) => ({
					name: f.nome,
					title: f.nome.replace(/_/g, ' '),
					description: f.descricao,
					inputSchema: f.schema,
					annotations: {
						readOnlyHint: !f.escrita,
						destructiveHint: false,
						idempotentHint: !f.escrita,
						openWorldHint: false
					}
				}))
			});
		case 'tools/call': {
			const nome = params.name;
			if (!ferramentasAtivas(ctx).some((f) => f.nome === nome))
				return erro(id, -32602, `Ferramenta desconhecida: ${nome}`);
			try {
				const r = await executarFerramenta(ctx, nome, params.arguments || {});
				return resultado(id, {
					content: [{ type: 'text', text: JSON.stringify(r, null, 2) }],
					structuredContent: r && typeof r === 'object' && !Array.isArray(r) ? r : { resultado: r },
					isError: false
				});
			} catch (e) {
				// Erro de execução volta como resultado (o modelo lê e pode corrigir).
				return resultado(id, {
					content: [{ type: 'text', text: 'Erro: ' + e.message }],
					isError: true
				});
			}
		}
		case 'resources/list':
			return resultado(id, { resources: [] });
		case 'prompts/list':
			return resultado(id, { prompts: [] });
		default:
			return erro(id, -32601, `Método não suportado: ${method}`);
	}
}

/** Aceita mensagem única ou lote; devolve { status, corpo }. */
export async function tratarCorpoMcp(corpo, ctx) {
	if (Array.isArray(corpo)) {
		const rs = (await Promise.all(corpo.map((m) => tratarMensagemMcp(m, ctx)))).filter(Boolean);
		return rs.length ? { status: 200, corpo: rs } : { status: 202, corpo: null };
	}
	const r = await tratarMensagemMcp(corpo, ctx);
	return r ? { status: 200, corpo: r } : { status: 202, corpo: null };
}

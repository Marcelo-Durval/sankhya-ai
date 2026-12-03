import { test, describe, before, after } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import Anthropic from '@anthropic-ai/sdk';
import { criarClienteSankhya, parseLoadRecords, ErroSankhya } from '../src/sankhya.mjs';
import { criarGatewaySimulado } from '../src/simulado.mjs';
import { validarArgs, FERRAMENTAS } from '../src/ferramentas.mjs';
import { lerConfig } from '../src/config.mjs';
import { criarApp } from '../src/app.mjs';
import { extrairJson, montarConteudo } from '../src/ia.mjs';

const CRED = {
	baseUrl: 'https://simulado.local',
	auth: 'oauth',
	token: 'x',
	clientId: 'id',
	clientSecret: 'seg'
};

describe('cliente Sankhya', () => {
	test('parseLoadRecords: objeto único, lista, nulos e vazio', () => {
		const meta = { fields: { field: [{ name: 'CODPROD' }, { name: 'DESCRPROD' }] } };
		assert.deepEqual(
			parseLoadRecords({
				entities: { total: '1', metadata: meta, entity: { f0: { $: '1' }, f1: {} } }
			}).registros,
			[{ CODPROD: '1', DESCRPROD: null }]
		);
		const r = parseLoadRecords({
			entities: {
				total: '2',
				hasMoreResult: 'true',
				metadata: meta,
				entity: [
					{ f0: { $: '1' }, f1: { $: 'A' } },
					{ f0: { $: '2' }, f1: { $: 'B' } }
				]
			}
		});
		assert.equal(r.registros.length, 2);
		assert.equal(r.temMais, true);
		assert.deepEqual(parseLoadRecords({}).registros, []);
	});

	test('autentica por OAuth (X-Token + client_credentials) e busca produtos', async () => {
		const g = criarGatewaySimulado();
		const c = criarClienteSankhya(CRED, g.fetch);
		const r = await c.buscarProdutos({ termo: 'parafuso m8' });
		assert.deepEqual(
			r.produtos.map((p) => p.CODPROD),
			['1001']
		);
		const auth = g.chamadas.find((x) => x.tipo === 'auth');
		assert.equal(auth.headers['x-token'], 'x');
		assert.match(auth.body, /grant_type=client_credentials/);
		const sv = g.chamadas.find((x) => x.tipo === 'servico');
		assert.equal(sv.nome, 'CRUDServiceProvider.loadRecords');
		assert.equal(sv.modulo, 'mge');
		// O termo vai como parâmetro, nunca concatenado na expressão.
		assert.doesNotMatch(sv.corpo.requestBody.dataSet.criteria.expression.$, /PARAFUSO/i);
		assert.match(sv.corpo.requestBody.dataSet.criteria.expression.$, /UPPER\(this\.REFFORN\) = \?/);
		assert.match(sv.corpo.requestBody.dataSet.entity.fieldset.list, /REFFORN/);
	});

	test('login legado usa headers token/appkey/username/password', async () => {
		const g = criarGatewaySimulado();
		const c = criarClienteSankhya(
			{
				baseUrl: 'https://simulado.local',
				auth: 'legado',
				token: 't',
				appKey: 'a',
				usuario: 'u',
				senha: 's'
			},
			g.fetch
		);
		await c.buscarProdutos({ termo: 'PSZ-M8X30' });
		const l = g.chamadas.find((x) => x.tipo === 'login');
		assert.deepEqual(
			[l.headers.token, l.headers.appkey, l.headers.username, l.headers.password],
			['t', 'a', 'u', 's']
		);
	});

	test('busca por referência do fornecedor e por CODPROD', async () => {
		const c = criarClienteSankhya(CRED, criarGatewaySimulado().fetch);
		assert.equal((await c.buscarProdutos({ termo: '5SL1120-7' })).produtos[0].CODPROD, '2003');
		assert.equal(
			(await c.buscarProdutos({ termo: '3003' })).produtos[0].DESCRPROD,
			'PAPEL A4 75G RESMA 500 FOLHAS'
		);
		assert.equal((await c.obterProduto({ codprod: 2001 })).CODVOL, 'RL');
	});

	test('cria solicitação via CACSP.incluirNota (mgecom) e nunca confirma', async () => {
		const g = criarGatewaySimulado();
		const c = criarClienteSankhya(
			{ ...CRED, solicitacao: { codTipOper: '1800', codEmp: '1', codCenCus: '101' } },
			g.fetch
		);
		const r = await c.criarSolicitacao({
			itens: [{ codprod: 1001, quantidade: 10, valorUnitario: 1.5, observacao: 'paraf M8' }],
			observacao: 'Orç 123'
		});
		assert.equal(r.situacao, 'pendente de liberação');
		const sv = g.chamadas.filter((x) => x.tipo === 'servico');
		assert.deepEqual(
			sv.map((x) => x.nome),
			['CACSP.incluirNota']
		);
		assert.equal(sv[0].modulo, 'mgecom');
		const nota = sv[0].corpo.requestBody.nota;
		assert.equal(nota.cabecalho.CODTIPOPER.$, '1800');
		assert.equal(nota.cabecalho.CODCENCUS.$, '101');
		assert.deepEqual(nota.cabecalho.NUNOTA, {});
		assert.equal(nota.itens.INFORMARPRECO, 'True');
		assert.equal(nota.itens.item[0].QTDNEG.$, '10');
		assert.equal(nota.itens.item[0].VLRUNIT.$, '1.5');
		const cab = await c.consultarNota({ nunota: Number(r.nunota) });
		assert.equal(cab.STATUSNOTA, 'A');
	});

	test('sem TOP configurada, recusa criar', async () => {
		const c = criarClienteSankhya(CRED, criarGatewaySimulado().fetch);
		await assert.rejects(c.criarSolicitacao({ itens: [{ codprod: 1001, quantidade: 1 }] }), /TOP/);
	});

	test('serviços fora da lista (ex.: confirmarNota) são bloqueados', async () => {
		const c = criarClienteSankhya(CRED, criarGatewaySimulado().fetch);
		await assert.rejects(c.servico('CACSP.confirmarNota', {}), ErroSankhya);
		await assert.rejects(c.servico('DatasetSP.save', {}), /não permitido/);
		// nome de campo configurado vai na expressão: só identificador simples
		assert.throws(
			() => criarClienteSankhya({ ...CRED, camposReferencia: ['X) OR 1=1 --'] }),
			/inválido/
		);
	});

	test('renova o login quando o gateway responde 401', async () => {
		const g = criarGatewaySimulado();
		let primeira = true;
		const f = async (url, init) => {
			if (primeira && String(url).includes('service.sbr')) {
				primeira = false;
				return new Response(JSON.stringify({ status: '3', statusMessage: 'expirou' }), {
					status: 401
				});
			}
			return g.fetch(url, init);
		};
		const c = criarClienteSankhya(CRED, f);
		assert.equal((await c.buscarProdutos({ termo: 'disjuntor' })).produtos.length, 2);
		assert.equal(g.chamadas.filter((x) => x.tipo === 'auth').length, 2);
	});

	test('erro de negócio do Sankhya vira ErroSankhya com a mensagem', async () => {
		const c = criarClienteSankhya(
			{ ...CRED, solicitacao: { codTipOper: '1' } },
			criarGatewaySimulado().fetch
		);
		await assert.rejects(
			c.criarSolicitacao({ itens: [{ codprod: 999999, quantidade: 1 }] }),
			/Produto 999999 não encontrado/
		);
	});

	test('consultarSql só aceita SELECT único', async () => {
		const c = criarClienteSankhya(CRED, criarGatewaySimulado().fetch);
		await assert.rejects(c.consultarSql({ sql: 'DELETE FROM TGFPRO' }), /SELECT/);
		await assert.rejects(c.consultarSql({ sql: 'SELECT 1 FROM DUAL; DROP TABLE X' }), /SELECT/);
		assert.equal(
			(await c.consultarSql({ sql: 'SELECT CODPROD, DESCRPROD FROM TGFPRO' })).colunas.length,
			2
		);
	});
});

describe('ferramentas', () => {
	test('validação de argumentos', () => {
		const criar = FERRAMENTAS.find((f) => f.nome === 'criar_solicitacao_compra');
		assert.deepEqual(validarArgs(criar.schema, { itens: [{ codprod: 1, quantidade: 2 }] }), []);
		assert.ok(validarArgs(criar.schema, { itens: [] }).length);
		assert.ok(validarArgs(criar.schema, { itens: [{ codprod: 1, quantidade: 0 }] }).length);
		assert.ok(validarArgs(criar.schema, { itens: [{ codprod: '1', quantidade: 1 }] }).length);
		assert.ok(
			validarArgs(criar.schema, { itens: [{ codprod: 1, quantidade: 1 }], hack: true }).length
		);
	});

	test('extrairJson e montarConteudo', () => {
		assert.deepEqual(extrairJson('texto\n```json\n{"itens":[],"nunota":null}\n```'), {
			itens: [],
			nunota: null
		});
		assert.equal(extrairJson('sem json'), null);
		const b = montarConteudo({
			arquivo: {
				nome: 'o.pdf',
				tipo: 'application/pdf',
				base64: 'data:application/pdf;base64,QUJD'
			},
			texto: 'x'
		});
		assert.equal(b[0].type, 'document');
		assert.equal(b[0].source.data, 'QUJD');
		assert.throws(
			() =>
				montarConteudo({
					arquivo: { nome: 'a.xlsx', tipo: 'application/vnd.ms-excel', base64: 'QQ==' }
				}),
			/não suportado/
		);
	});
});

describe('aplicação HTTP', () => {
	let dir, base, app, chaveApi;
	// Respostas roteirizadas da API da Anthropic (o SDK real faz as chamadas).
	const roteiro = [];
	const pedidosIa = [];
	const fetchAnthropic = async (url, init) => {
		pedidosIa.push(JSON.parse(init.body));
		const corpo = roteiro.shift();
		return new Response(JSON.stringify(corpo), {
			status: 200,
			headers: { 'content-type': 'application/json', 'request-id': 'req_teste' }
		});
	};
	const msgApi = (content, stop_reason) => ({
		id: 'msg_' + Math.random().toString(36).slice(2),
		type: 'message',
		role: 'assistant',
		model: 'claude-opus-5-5',
		content,
		stop_reason,
		stop_sequence: null,
		usage: { input_tokens: 10, output_tokens: 10 }
	});

	before(async () => {
		dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sankhya-ia-'));
		const cfg = lerConfig({
			DATA_DIR: dir,
			APP_MASTER_KEY: 'chave-mestra-para-testes-123',
			HUB_ADMIN_EMAIL: 'admin@cliente.com',
			HUB_ADMIN_PASSWORD: 'senha-inicial-123',
			BRIDGE_API_KEYS: 'chave-do-ambiente-0123456789'
		});
		app = criarApp(cfg, {
			anthropicFactory: () =>
				new Anthropic({ apiKey: 'sk-teste', fetch: fetchAnthropic, maxRetries: 0 })
		});
		await new Promise((r) => app.servidor.listen(0, '127.0.0.1', r));
		base = `http://127.0.0.1:${app.servidor.address().port}`;
	});
	after(() => {
		app.servidor.close();
		fs.rmSync(dir, { recursive: true, force: true });
	});

	const req = (p, { metodo = 'GET', corpo, headers = {} } = {}) =>
		fetch(base + p, {
			method: metodo,
			headers: { 'Content-Type': 'application/json', ...headers },
			body: corpo === undefined ? undefined : JSON.stringify(corpo)
		});

	let cookie = '';
	const painel = (p, o = {}) =>
		req(p, { ...o, headers: { cookie, 'X-Requested-With': 'sankhya-ia', ...(o.headers || {}) } });

	test('health e tela', async () => {
		assert.equal((await req('/health')).status, 200);
		const html = await (await req('/')).text();
		assert.match(html, /Sankhya IA/);
	});

	test('API exige autenticação', async () => {
		assert.equal((await req('/api/ferramentas')).status, 401);
		assert.equal((await req('/mcp', { metodo: 'POST', corpo: {} })).status, 401);
	});

	test('login com HUB_ADMIN_* e cookie de sessão', async () => {
		assert.equal(
			(
				await req('/api/sessao', {
					metodo: 'POST',
					corpo: { email: 'admin@cliente.com', senha: 'errada' }
				})
			).status,
			401
		);
		const r = await req('/api/sessao', {
			metodo: 'POST',
			corpo: { email: 'ADMIN@cliente.com', senha: 'senha-inicial-123' }
		});
		assert.equal(r.status, 200);
		cookie = r.headers.get('set-cookie').split(';')[0];
		const c = await (await painel('/api/config')).json();
		assert.equal(c.modo, 'simulado');
	});

	test('painel: proteção CSRF em escrita', async () => {
		const r = await req('/api/chaves', {
			metodo: 'POST',
			corpo: { nome: 'x' },
			headers: { cookie }
		});
		assert.equal(r.status, 403);
	});

	test('cria chave de API; ela acessa ferramentas mas não a configuração', async () => {
		const r = await painel('/api/chaves', { metodo: 'POST', corpo: { nome: 'Claude' } });
		assert.equal(r.status, 201);
		chaveApi = (await r.json()).valor;
		assert.match(chaveApi, /^sk_sankhya_/);
		const auth = { Authorization: 'Bearer ' + chaveApi };
		assert.equal((await req('/api/config', { headers: auth })).status, 403);
		const b = await (
			await req('/api/ferramentas/buscar_produtos', {
				metodo: 'POST',
				corpo: { termo: 'cabo flexivel' },
				headers: auth
			})
		).json();
		assert.equal(b.resultado.produtos.length, 2);
		const ruim = await req('/api/ferramentas/buscar_produtos', {
			metodo: 'POST',
			corpo: { limite: 3 },
			headers: auth
		});
		assert.equal(ruim.status, 400);
		// chave do ambiente também vale
		assert.equal(
			(await req('/api/ferramentas', { headers: { 'X-Api-Key': 'chave-do-ambiente-0123456789' } }))
				.status,
			200
		);
	});

	test('configuração: segredos nunca voltam ao navegador', async () => {
		const r = await painel('/api/config/sankhya', {
			metodo: 'PUT',
			corpo: { sankhya: { auth: 'oauth', clientId: 'meu-id' }, solicitacao: { codTipOper: '1800' } }
		});
		const c = await r.json();
		assert.equal(c.sankhya.clientId, 'meu-id');
		assert.equal(c.modo, 'simulado'); // ainda faltam X-Token/secret
		await painel('/api/config/sankhya', {
			metodo: 'PUT',
			corpo: { sankhya: { token: 'tok-secreto', clientSecret: 'seg-secreto' } }
		});
		const c2 = await (await painel('/api/config')).json();
		assert.equal(c2.sankhya.token, '••••••');
		assert.equal(c2.modo, 'sankhya');
		const disco = fs.readFileSync(path.join(dir, 'config.json'), 'utf8');
		assert.doesNotMatch(disco, /tok-secreto|seg-secreto/);
		// volta ao simulado para os próximos testes
		await painel('/api/config/sankhya', {
			metodo: 'PUT',
			corpo: { sankhya: { token: null, clientSecret: null } }
		});
		assert.equal((await (await painel('/api/config')).json()).modo, 'simulado');
	});

	test('MCP: initialize, tools/list, tools/call e notificação', async () => {
		const h = { Authorization: 'Bearer ' + chaveApi };
		const ini = await (
			await req('/mcp', {
				metodo: 'POST',
				headers: h,
				corpo: {
					jsonrpc: '2.0',
					id: 1,
					method: 'initialize',
					params: {
						protocolVersion: '2025-06-18',
						capabilities: {},
						clientInfo: { name: 't', version: '1' }
					}
				}
			})
		).json();
		assert.equal(ini.result.protocolVersion, '2025-06-18');
		assert.ok(ini.result.capabilities.tools);
		const n = await req('/mcp', {
			metodo: 'POST',
			headers: h,
			corpo: { jsonrpc: '2.0', method: 'notifications/initialized' }
		});
		assert.equal(n.status, 202);
		const lista = await (
			await req('/mcp', {
				metodo: 'POST',
				headers: h,
				corpo: { jsonrpc: '2.0', id: 2, method: 'tools/list' }
			})
		).json();
		const nomes = lista.result.tools.map((t) => t.name);
		assert.ok(nomes.includes('buscar_produtos') && nomes.includes('criar_solicitacao_compra'));
		assert.ok(!nomes.includes('consultar_sql')); // desligada por padrão
		// chave na URL (para clientes sem header)
		const call = await (
			await req('/mcp/k/' + chaveApi, {
				metodo: 'POST',
				corpo: {
					jsonrpc: '2.0',
					id: 3,
					method: 'tools/call',
					params: { name: 'buscar_produtos', arguments: { termo: 'luva' } }
				}
			})
		).json();
		assert.equal(call.result.isError, false);
		assert.equal(call.result.structuredContent.produtos[0].CODPROD, '3001');
		const criar = await (
			await req('/mcp', {
				metodo: 'POST',
				headers: h,
				corpo: {
					jsonrpc: '2.0',
					id: 4,
					method: 'tools/call',
					params: {
						name: 'criar_solicitacao_compra',
						arguments: { itens: [{ codprod: 3001, quantidade: 2 }] }
					}
				}
			})
		).json();
		assert.equal(criar.result.isError, false);
		assert.match(criar.result.structuredContent.nunota, /^\d+$/);
		const errado = await (
			await req('/mcp', {
				metodo: 'POST',
				headers: h,
				corpo: {
					jsonrpc: '2.0',
					id: 5,
					method: 'tools/call',
					params: { name: 'buscar_produtos', arguments: {} }
				}
			})
		).json();
		assert.equal(errado.result.isError, true);
	});

	test('modo IA (buscar): usa a ferramenta, não oferece criação e devolve a tabela', async () => {
		pedidosIa.length = 0;
		roteiro.push(
			msgApi(
				[
					{
						type: 'tool_use',
						id: 'toolu_1',
						name: 'buscar_produtos',
						input: { termo: 'disjuntor 20A' }
					}
				],
				'tool_use'
			),
			msgApi(
				[
					{
						type: 'text',
						text: '1 item encontrado.\n```json\n{"itens":[{"item_orcamento":"disjuntor 20A","quantidade":3,"unidade":"un","codprod":2003,"descricao_sankhya":"DISJUNTOR MONOPOLAR 20A CURVA C","codvol":"UN","confianca":"alta"}],"nunota":null}\n```'
					}
				],
				'end_turn'
			)
		);
		const r = await (
			await painel('/api/ia/orcamento', {
				metodo: 'POST',
				corpo: { modo: 'buscar', texto: '3 disjuntor 20A' }
			})
		).json();
		assert.equal(r.ok, true, JSON.stringify(r));
		assert.equal(r.itens[0].codprod, 2003);
		assert.equal(r.solicitacoes.length, 0);
		assert.equal(pedidosIa[0].model, 'claude-opus-5-5');
		assert.equal(pedidosIa[0].fallbacks, 'default');
		assert.equal(pedidosIa[0].output_config.effort, 'medium');
		assert.equal(pedidosIa[0].messages[0].content[0].type, 'text');
		assert.ok(!pedidosIa[0].tools.some((t) => t.name === 'criar_solicitacao_compra'));
		// o resultado da ferramenta voltou para o modelo
		const resultado = pedidosIa[1].messages.at(-1).content[0];
		assert.equal(resultado.type, 'tool_result');
		assert.match(JSON.stringify(resultado.content), /DISJUNTOR MONOPOLAR 20A/);
	});

	test('modo IA (criar): cria a solicitação e audita', async () => {
		pedidosIa.length = 0;
		roteiro.push(
			msgApi(
				[
					{
						type: 'tool_use',
						id: 'toolu_2',
						name: 'criar_solicitacao_compra',
						input: { itens: [{ codprod: 1001, quantidade: 10 }] }
					}
				],
				'tool_use'
			),
			msgApi(
				[
					{ type: 'text', text: 'Solicitação criada.\n```json\n{"itens":[],"nunota":"50002"}\n```' }
				],
				'end_turn'
			)
		);
		const r = await (
			await painel('/api/ia/orcamento', {
				metodo: 'POST',
				corpo: { modo: 'criar', texto: '10 parafusos M8x30' }
			})
		).json();
		assert.equal(r.solicitacoes.length, 1);
		assert.ok(pedidosIa[0].tools.some((t) => t.name === 'criar_solicitacao_compra'));
		const { eventos } = await (await painel('/api/auditoria')).json();
		assert.ok(
			eventos.some((e) => e.acao === 'criar_solicitacao_compra' && e.ok && e.origem === 'painel:ia')
		);
		assert.ok(eventos.some((e) => e.acao === 'ia_orcamento' && e.modo === 'criar'));
	});

	test('troca de senha passa a valer no lugar da senha do ambiente', async () => {
		assert.equal(
			(
				await painel('/api/config/senha', {
					metodo: 'PUT',
					corpo: { atual: 'senha-inicial-123', nova: 'curta' }
				})
			).status,
			400
		);
		assert.equal(
			(
				await painel('/api/config/senha', {
					metodo: 'PUT',
					corpo: { atual: 'senha-inicial-123', nova: 'nova-senha-forte-1' }
				})
			).status,
			200
		);
		assert.equal(
			(
				await req('/api/sessao', {
					metodo: 'POST',
					corpo: { email: 'admin@cliente.com', senha: 'senha-inicial-123' }
				})
			).status,
			401
		);
		assert.equal(
			(
				await req('/api/sessao', {
					metodo: 'POST',
					corpo: { email: 'admin@cliente.com', senha: 'nova-senha-forte-1' }
				})
			).status,
			200
		);
	});

	test('revogar chave corta o acesso', async () => {
		const c = await (await painel('/api/config')).json();
		await painel('/api/chaves/' + c.chaves[0].id, { metodo: 'DELETE' });
		assert.equal(
			(await req('/api/ferramentas', { headers: { Authorization: 'Bearer ' + chaveApi } })).status,
			401
		);
	});
});

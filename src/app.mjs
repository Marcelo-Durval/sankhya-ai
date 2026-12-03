// Aplicação HTTP: tela (login + painel), API REST, endpoint MCP e modo IA.
import http from 'node:http';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { criarArmazem, CAMPOS_SECRETOS } from './armazem.mjs';
import { criarClienteSankhya } from './sankhya.mjs';
import { criarGatewaySimulado } from './simulado.mjs';
import { ferramentasAtivas, executarFerramenta } from './ferramentas.mjs';
import { tratarCorpoMcp } from './mcp.mjs';
import { processarOrcamento } from './ia.mjs';

const aqui = path.dirname(fileURLToPath(import.meta.url));
const VERSAO = JSON.parse(fs.readFileSync(path.join(aqui, '..', 'package.json'), 'utf8')).version;
const PUBLIC = path.join(aqui, '..', 'public');
const LIMITE_CORPO = 25 * 1024 * 1024; // PDFs/imagens de orçamento em base64
const COOKIE = 'sankhya_ia_sessao';
const DURACAO_SESSAO = 12 * 3600 * 1000;

function credenciaisCompletas(s) {
	if ((s.auth || 'oauth') === 'legado') return !!(s.token && s.appKey && s.usuario && s.senha);
	return !!(s.token && s.clientId && s.clientSecret);
}

/**
 * @param cfg  resultado de lerConfig()
 * @param opcoes { anthropicFactory?, fetchSankhya? } (testes)
 */
export function criarApp(cfg, opcoes = {}) {
	const armazem = criarArmazem({ dataDir: cfg.dataDir, masterKey: cfg.masterKey });
	const segredoSessao = armazem.segredoSessao();
	const simulado = criarGatewaySimulado();
	let clienteCache = null; // { chave, cliente }
	const tentativasLogin = new Map();

	/** Configuração efetiva do Sankhya: tela > variáveis de ambiente. */
	function sankhyaCfg() {
		const salvo = armazem.sankhya();
		const env = cfg.sankhyaEnv;
		const r = { ...salvo };
		for (const k of Object.keys(env)) if (!r[k] && env[k]) r[k] = env[k];
		r.auth = (r.auth || 'oauth').toLowerCase();
		r.camposProduto = cfg.camposProduto;
		r.camposReferencia = cfg.camposReferencia;
		return r;
	}

	function estado() {
		const s = sankhyaCfg();
		const real = credenciaisCompletas(s);
		return { modo: real ? 'sankhya' : 'simulado', s };
	}

	function clienteSankhya() {
		const { modo, s } = estado();
		const chave = JSON.stringify([modo, s]);
		if (clienteCache?.chave === chave) return clienteCache.cliente;
		const cliente =
			modo === 'sankhya'
				? criarClienteSankhya(s, opcoes.fetchSankhya || fetch)
				: criarClienteSankhya(
						{
							...s,
							baseUrl: 'https://simulado.local',
							auth: 'oauth',
							token: 'x',
							clientId: 'x',
							clientSecret: 'x'
						},
						simulado.fetch
					);
		cliente.modo = modo;
		clienteCache = { chave, cliente };
		return cliente;
	}

	function anthropicKey() {
		return armazem.anthropicKey() || cfg.anthropicKeyEnv;
	}

	function ctxFerramentas(origem) {
		return { sankhya: clienteSankhya(), armazem, permitirSql: cfg.permitirSql, origem };
	}

	// ---------------- sessão (painel) ----------------
	function assinar(dados) {
		const corpo = Buffer.from(JSON.stringify(dados)).toString('base64url');
		const sig = crypto.createHmac('sha256', segredoSessao).update(corpo).digest('base64url');
		return corpo + '.' + sig;
	}

	function lerSessao(req) {
		const m = (req.headers.cookie || '').match(new RegExp(`(?:^|;\\s*)${COOKIE}=([^;]+)`));
		if (!m) return null;
		const [corpo, sig] = m[1].split('.');
		if (!corpo || !sig) return null;
		const esperado = crypto.createHmac('sha256', segredoSessao).update(corpo).digest('base64url');
		if (
			sig.length !== esperado.length ||
			!crypto.timingSafeEqual(Buffer.from(sig), Buffer.from(esperado))
		)
			return null;
		try {
			const d = JSON.parse(Buffer.from(corpo, 'base64url').toString());
			return d.exp > Date.now() ? d : null;
		} catch {
			return null;
		}
	}

	function conferirLogin(email, senha) {
		if (!cfg.adminEmail) return false;
		const emailOk =
			String(email || '')
				.trim()
				.toLowerCase() === cfg.adminEmail.trim().toLowerCase();
		if (armazem.senhaHash()) return emailOk && armazem.conferirSenhaGravada(senha);
		// Antes de trocar a senha na tela, vale a do ambiente (HUB_ADMIN_PASSWORD).
		const a = Buffer.from(String(senha || ''));
		const b = Buffer.from(cfg.adminSenha || '');
		return emailOk && !!cfg.adminSenha && a.length === b.length && crypto.timingSafeEqual(a, b);
	}

	function chaveDaRequisicao(req, chaveUrl) {
		const auth = req.headers.authorization || '';
		const m = auth.match(/^Bearer\s+(.+)$/i);
		const valor = (m && m[1].trim()) || req.headers['x-api-key'] || chaveUrl || '';
		if (!valor) return null;
		for (const k of cfg.apiKeysEnv) {
			const a = Buffer.from(String(valor));
			const b = Buffer.from(k);
			if (a.length === b.length && crypto.timingSafeEqual(a, b))
				return { id: 'env', nome: 'Chave do ambiente' };
		}
		return armazem.validarChave(valor);
	}

	// ---------------- utilitários HTTP ----------------
	function enviar(res, status, corpo, headers = {}) {
		const json = corpo === null || corpo === undefined ? '' : JSON.stringify(corpo);
		res.writeHead(status, {
			'Content-Type': 'application/json; charset=utf-8',
			'Cache-Control': 'no-store',
			...headers
		});
		res.end(json);
	}

	function lerCorpo(req) {
		return new Promise((resolve, reject) => {
			let tam = 0;
			const partes = [];
			req.on('data', (c) => {
				tam += c.length;
				if (tam > LIMITE_CORPO) {
					reject(Object.assign(new Error('Arquivo grande demais (máx. 25 MB).'), { status: 413 }));
					req.destroy();
				} else partes.push(c);
			});
			req.on('end', () => {
				const txt = Buffer.concat(partes).toString('utf8');
				if (!txt) return resolve({});
				try {
					resolve(JSON.parse(txt));
				} catch {
					reject(Object.assign(new Error('JSON inválido.'), { status: 400, rpc: -32700 }));
				}
			});
			req.on('error', reject);
		});
	}

	function servirEstatico(res, arquivo, tipo) {
		try {
			const conteudo = fs.readFileSync(path.join(PUBLIC, arquivo));
			res.writeHead(200, {
				'Content-Type': tipo,
				'Cache-Control': 'no-cache',
				'X-Content-Type-Options': 'nosniff',
				'Referrer-Policy': 'no-referrer',
				'X-Frame-Options': 'DENY',
				'Content-Security-Policy':
					"default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; script-src 'self'; connect-src 'self'"
			});
			res.end(conteudo);
		} catch {
			enviar(res, 404, { erro: 'Não encontrado.' });
		}
	}

	function urlPublica(req) {
		if (cfg.origem) return cfg.origem.replace(/\/+$/, '');
		const proto = req.headers['x-forwarded-proto'] || 'http';
		return `${proto}://${req.headers['x-forwarded-host'] || req.headers.host}`;
	}

	function resumoConfig(req) {
		const { modo, s } = estado();
		const publico = {};
		for (const [k, val] of Object.entries(s)) {
			if (k === 'solicitacao') continue;
			publico[k] = CAMPOS_SECRETOS.includes(k) ? (val ? '••••••' : '') : val;
		}
		return {
			versao: VERSAO,
			modo,
			sankhya: publico,
			solicitacao: s.solicitacao,
			ia: { configurada: !!anthropicKey(), modelo: cfg.ia.modelo },
			permitirSql: cfg.permitirSql,
			chaves: armazem.listarChaves(),
			urlMcp: urlPublica(req) + '/mcp',
			urlApi: urlPublica(req) + '/api'
		};
	}

	// ---------------- rotas ----------------
	async function rotear(req, res) {
		const url = new URL(req.url, 'http://x');
		const p = url.pathname;
		const metodo = req.method;

		if (p === '/health') return enviar(res, 200, { ok: true, versao: VERSAO });
		if (metodo === 'GET' && (p === '/' || p === '/index.html'))
			return servirEstatico(res, 'index.html', 'text/html; charset=utf-8');
		if (metodo === 'GET' && p === '/app.js')
			return servirEstatico(res, 'app.js', 'text/javascript; charset=utf-8');

		// ---- MCP: /mcp (Bearer/X-Api-Key) ou /mcp/k/<chave> (para clientes sem header) ----
		const mMcp = p.match(/^\/mcp(?:\/k\/([A-Za-z0-9_\-]+))?\/?$/);
		if (mMcp) {
			const chave = chaveDaRequisicao(req, mMcp[1]);
			if (!chave)
				return enviar(
					res,
					401,
					{ jsonrpc: '2.0', id: null, error: { code: -32001, message: 'Chave de API inválida.' } },
					{
						'WWW-Authenticate': 'Bearer realm="sankhya-ia"'
					}
				);
			if (metodo === 'GET' || metodo === 'DELETE') return enviar(res, 405, null, { Allow: 'POST' });
			if (metodo !== 'POST') return enviar(res, 405, null, { Allow: 'POST' });
			let corpo;
			try {
				corpo = await lerCorpo(req);
			} catch (e) {
				return enviar(res, e.status || 400, {
					jsonrpc: '2.0',
					id: null,
					error: { code: e.rpc || -32600, message: e.message }
				});
			}
			const r = await tratarCorpoMcp(corpo, {
				...ctxFerramentas(`mcp:${chave.nome}`),
				versao: VERSAO
			});
			return enviar(res, r.status, r.corpo);
		}

		if (!p.startsWith('/api/')) return enviar(res, 404, { erro: 'Não encontrado.' });

		// ---- login / sessão ----
		if (p === '/api/sessao' && metodo === 'POST') {
			const ip = req.socket.remoteAddress || '';
			const t = tentativasLogin.get(ip) || { n: 0, ate: 0 };
			if (t.ate > Date.now())
				return enviar(res, 429, { erro: 'Muitas tentativas. Aguarde alguns minutos.' });
			const { email, senha } = await lerCorpo(req);
			if (!conferirLogin(email, senha)) {
				t.n += 1;
				if (t.n >= 5) Object.assign(t, { n: 0, ate: Date.now() + 10 * 60_000 });
				tentativasLogin.set(ip, t);
				armazem.auditar({ acao: 'login', ok: false, ip });
				return enviar(res, 401, { erro: 'E-mail ou senha incorretos.' });
			}
			tentativasLogin.delete(ip);
			const seguro = urlPublica(req).startsWith('https') ? '; Secure' : '';
			const token = assinar({ email: cfg.adminEmail, exp: Date.now() + DURACAO_SESSAO });
			return enviar(
				res,
				200,
				{ ok: true },
				{
					'Set-Cookie': `${COOKIE}=${token}; HttpOnly; SameSite=Strict; Path=/; Max-Age=${DURACAO_SESSAO / 1000}${seguro}`
				}
			);
		}
		if (p === '/api/sessao' && metodo === 'DELETE')
			return enviar(
				res,
				200,
				{ ok: true },
				{ 'Set-Cookie': `${COOKIE}=; HttpOnly; SameSite=Strict; Path=/; Max-Age=0` }
			);

		// ---- autenticação: sessão do painel OU chave de API ----
		const sessao = lerSessao(req);
		const chave = sessao ? null : chaveDaRequisicao(req);
		if (!sessao && !chave)
			return enviar(res, 401, {
				erro: 'Não autenticado. Use o login do painel ou Authorization: Bearer <chave>.'
			});
		const origem = sessao ? 'painel' : `api:${chave.nome}`;
		// Proteção CSRF simples para chamadas do painel com cookie.
		if (sessao && metodo !== 'GET' && req.headers['x-requested-with'] !== 'sankhya-ia')
			return enviar(res, 403, { erro: 'Requisição recusada.' });
		const soPainel = () => {
			if (!sessao) {
				enviar(res, 403, { erro: 'Disponível só no painel.' });
				return false;
			}
			return true;
		};

		if (p === '/api/sessao' && metodo === 'GET')
			return enviar(res, 200, { ok: true, email: sessao?.email ?? null });

		if (p === '/api/config' && metodo === 'GET') {
			if (!soPainel()) return;
			return enviar(res, 200, resumoConfig(req));
		}
		if (p === '/api/config/sankhya' && metodo === 'PUT') {
			if (!soPainel()) return;
			const b = await lerCorpo(req);
			const permitidos = [
				'baseUrl',
				'auth',
				'authPath',
				'token',
				'clientId',
				'clientSecret',
				'appKey',
				'usuario',
				'senha'
			];
			const novo = {};
			for (const k of permitidos) if (k in (b.sankhya || {})) novo[k] = b.sankhya[k];
			if (novo.auth && !['oauth', 'legado'].includes(novo.auth))
				return enviar(res, 400, { erro: 'auth deve ser oauth ou legado.' });
			if (novo.baseUrl && !/^https?:\/\/[^\s]+$/i.test(novo.baseUrl))
				return enviar(res, 400, { erro: 'URL inválida.' });
			if (novo.authPath && !/^\/[\w\-./]{0,80}$/.test(novo.authPath))
				return enviar(res, 400, { erro: 'Caminho de autenticação inválido (ex.: /authenticate).' });
			armazem.salvarSankhya(novo, b.solicitacao);
			armazem.auditar({
				acao: 'config_sankhya',
				origem,
				campos: Object.keys(novo).concat(b.solicitacao ? ['solicitacao'] : [])
			});
			return enviar(res, 200, resumoConfig(req));
		}
		if (p === '/api/config/ia' && metodo === 'PUT') {
			if (!soPainel()) return;
			const { anthropicApiKey } = await lerCorpo(req);
			armazem.salvarAnthropicKey(typeof anthropicApiKey === 'string' ? anthropicApiKey.trim() : '');
			armazem.auditar({ acao: 'config_ia', origem, configurada: !!anthropicApiKey });
			return enviar(res, 200, resumoConfig(req));
		}
		if (p === '/api/config/senha' && metodo === 'PUT') {
			if (!soPainel()) return;
			const { atual, nova } = await lerCorpo(req);
			if (!conferirLogin(cfg.adminEmail, atual))
				return enviar(res, 400, { erro: 'Senha atual incorreta.' });
			if (typeof nova !== 'string' || nova.length < 10)
				return enviar(res, 400, { erro: 'A nova senha precisa de ao menos 10 caracteres.' });
			armazem.salvarSenha(nova);
			armazem.auditar({ acao: 'troca_senha', origem });
			return enviar(res, 200, { ok: true });
		}
		if (p === '/api/sankhya/testar' && metodo === 'POST') {
			if (!soPainel()) return;
			try {
				const r = await clienteSankhya().testarConexao();
				return enviar(res, 200, { ...r, modo: estado().modo });
			} catch (e) {
				return enviar(res, 502, { ok: false, erro: e.message, modo: estado().modo });
			}
		}
		if (p === '/api/chaves' && metodo === 'POST') {
			if (!soPainel()) return;
			const { nome } = await lerCorpo(req);
			const c = armazem.criarChave(nome);
			armazem.auditar({ acao: 'chave_criada', origem, id: c.id, nome: c.nome });
			return enviar(res, 201, c);
		}
		const mChave = p.match(/^\/api\/chaves\/([a-f0-9]+)$/);
		if (mChave && metodo === 'DELETE') {
			if (!soPainel()) return;
			const ok = armazem.revogarChave(mChave[1]);
			armazem.auditar({ acao: 'chave_revogada', origem, id: mChave[1] });
			return enviar(res, ok ? 200 : 404, { ok });
		}
		if (p === '/api/auditoria' && metodo === 'GET') {
			if (!soPainel()) return;
			return enviar(res, 200, {
				eventos: armazem.lerAuditoria(Number(url.searchParams.get('limite')) || 200)
			});
		}

		// ---- ferramentas (painel e chave de API) ----
		if (p === '/api/ferramentas' && metodo === 'GET') {
			return enviar(res, 200, {
				modo: estado().modo,
				ferramentas: ferramentasAtivas({ permitirSql: cfg.permitirSql }).map((f) => ({
					nome: f.nome,
					descricao: f.descricao,
					escrita: f.escrita,
					parametros: f.schema
				}))
			});
		}
		const mFerr = p.match(/^\/api\/ferramentas\/([a-z_]+)$/);
		if (mFerr && metodo === 'POST') {
			const args = await lerCorpo(req);
			try {
				const r = await executarFerramenta(ctxFerramentas(origem), mFerr[1], args);
				return enviar(res, 200, { ok: true, modo: estado().modo, resultado: r });
			} catch (e) {
				return enviar(res, e.status || 502, { ok: false, erro: e.message });
			}
		}

		// ---- modo IA ----
		if (p === '/api/ia/orcamento' && metodo === 'POST') {
			const key = anthropicKey();
			if (!key && !opcoes.anthropicFactory)
				return enviar(res, 409, {
					erro: 'Cadastre a chave da API da Anthropic em Configurações para usar o modo IA.'
				});
			const b = await lerCorpo(req);
			const modo = b.modo === 'criar' ? 'criar' : 'buscar';
			try {
				const r = await processarOrcamento({
					apiKey: key,
					cliente: opcoes.anthropicFactory?.(),
					ctx: ctxFerramentas(origem + ':ia'),
					modo,
					entrada: { texto: b.texto, arquivo: b.arquivo, instrucoes: b.instrucoes },
					iaCfg: cfg.ia
				});
				armazem.auditar({
					acao: 'ia_orcamento',
					origem,
					modo,
					itens: r.itens.length,
					nunotas: r.solicitacoes.map((s) => s.nunota),
					uso: r.uso
				});
				return enviar(res, 200, { ok: true, modoSankhya: estado().modo, ...r });
			} catch (e) {
				armazem.auditar({ acao: 'ia_orcamento', origem, modo, ok: false, erro: e.message });
				return enviar(res, e.status && e.status < 500 ? e.status : 502, {
					ok: false,
					erro: e.message
				});
			}
		}

		return enviar(res, 404, { erro: 'Rota não encontrada.' });
	}

	const servidor = http.createServer((req, res) => {
		rotear(req, res).catch((e) => {
			console.error('[sankhya-ia]', e);
			if (!res.headersSent)
				enviar(res, e.status || 500, { erro: e.status ? e.message : 'Erro interno.' });
			else res.end();
		});
	});
	servidor.requestTimeout = 15 * 60_000; // o modo IA pode levar minutos
	return { servidor, armazem, simulado };
}

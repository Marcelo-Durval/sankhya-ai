// Cliente da API Gateway do Sankhya (api.sankhya.com.br).
//
// Autenticação (escolha no cadastro):
//  - oauth : POST {base}/authenticate (x-www-form-urlencoded: client_id,
//            client_secret, grant_type=client_credentials) com o header
//            X-Token = token do gateway  ->  { access_token, expires_in }
//  - legado: POST {base}/login com headers token, appkey, username, password
//            ->  { bearerToken }
// Serviços: POST {base}/gateway/v1/{modulo}/service.sbr?serviceName=X&outputType=json
//
// SEGURANÇA: só os serviços da lista abaixo podem ser chamados. Em especial,
// CACSP.confirmarNota NÃO está na lista: a nota/solicitação é criada e fica
// pendente — a liberação/confirmação é sempre feita por uma pessoa no Sankhya.

export const SERVICOS_PERMITIDOS = {
	'CRUDServiceProvider.loadRecords': 'mge',
	'DbExplorerSP.executeQuery': 'mge',
	'CACSP.incluirNota': 'mgecom'
};

export class ErroSankhya extends Error {
	constructor(msg, extra = {}) {
		super(msg);
		this.name = 'ErroSankhya';
		Object.assign(this, extra);
	}
}

/** dd/mm/aaaa no fuso de São Paulo (formato que o Sankhya espera). */
export function dataSankhya(d = new Date()) {
	return new Intl.DateTimeFormat('pt-BR', {
		timeZone: 'America/Sao_Paulo',
		day: '2-digit',
		month: '2-digit',
		year: 'numeric'
	}).format(d);
}

const v = (x) => ({ $: String(x) });

/** Escapa um termo para uso em LIKE com parâmetro (o valor vai como parâmetro, não no SQL). */
function likeParam(t) {
	return '%' + String(t).toUpperCase().replace(/\s+/g, '%') + '%';
}

/**
 * Converte a resposta de CRUDServiceProvider.loadRecords em objetos simples.
 * O Sankhya devolve entity como objeto (1 registro) ou array, campos f0..fN
 * no formato { $: "valor" } (ou {} quando nulo) e os nomes em metadata.
 */
export function parseLoadRecords(responseBody) {
	const ents = responseBody?.entities;
	if (!ents) return { registros: [], total: 0, temMais: false };
	let campos = ents.metadata?.fields?.field || [];
	if (!Array.isArray(campos)) campos = [campos];
	const nomes = campos.map((c) => c.name);
	let lista = ents.entity || [];
	if (!Array.isArray(lista)) lista = [lista];
	const registros = lista.map((e) => {
		const o = {};
		nomes.forEach((n, i) => {
			const c = e['f' + i];
			o[n] = c && typeof c === 'object' && '$' in c ? c.$ : null;
		});
		return o;
	});
	return {
		registros,
		total: Number(ents.total ?? registros.length),
		temMais: String(ents.hasMoreResult) === 'true'
	};
}

/**
 * @param {object} cfg  { baseUrl, auth, token, clientId, clientSecret, appKey,
 *                        usuario, senha, timeoutMs, authPath, camposProduto,
 *                        camposReferencia, solicitacao }
 * @param {typeof fetch} [fetchImpl]
 */
export function criarClienteSankhya(cfg, fetchImpl = fetch) {
	const base = (cfg.baseUrl || 'https://api.sankhya.com.br').replace(/\/+$/, '');
	const modo = (cfg.auth || 'oauth').toLowerCase();
	const timeoutMs = cfg.timeoutMs || 30000;
	let sessao = null; // { bearer, expiraEm }

	async function http(url, init) {
		const ctl = AbortSignal.timeout(timeoutMs);
		let r;
		try {
			r = await fetchImpl(url, { ...init, signal: ctl });
		} catch (e) {
			throw new ErroSankhya(
				`Sem resposta do Sankhya (${e.name === 'TimeoutError' ? 'tempo esgotado' : e.message}).`
			);
		}
		const txt = await r.text();
		let json = null;
		try {
			json = txt ? JSON.parse(txt) : null;
		} catch {
			/* resposta não-JSON */
		}
		return { status: r.status, json, txt };
	}

	async function autenticar() {
		if (modo === 'legado') {
			if (!cfg.token || !cfg.appKey || !cfg.usuario || !cfg.senha)
				throw new ErroSankhya('Credenciais incompletas (token, appkey, usuário e senha).');
			const r = await http(base + (cfg.authPath || '/login'), {
				method: 'POST',
				headers: {
					token: cfg.token,
					appkey: cfg.appKey,
					username: cfg.usuario,
					password: cfg.senha
				}
			});
			const bearer = r.json?.bearerToken;
			if (r.status >= 400 || !bearer)
				throw new ErroSankhya(`Login no Sankhya recusado (HTTP ${r.status}).`, { http: r.status });
			// O gateway expira o bearer por inatividade; renovamos a cada 20 min.
			sessao = { bearer, expiraEm: Date.now() + 20 * 60_000 };
			return;
		}
		if (!cfg.token || !cfg.clientId || !cfg.clientSecret)
			throw new ErroSankhya('Credenciais incompletas (X-Token, client_id e client_secret).');
		const corpo = new URLSearchParams({
			grant_type: 'client_credentials',
			client_id: cfg.clientId,
			client_secret: cfg.clientSecret
		});
		const r = await http(base + (cfg.authPath || '/authenticate'), {
			method: 'POST',
			headers: {
				'Content-Type': 'application/x-www-form-urlencoded',
				'X-Token': cfg.token
			},
			body: corpo.toString()
		});
		const bearer = r.json?.access_token;
		if (r.status >= 400 || !bearer)
			throw new ErroSankhya(`Autenticação no Sankhya recusada (HTTP ${r.status}).`, {
				http: r.status
			});
		const ttl = Math.max(60, Number(r.json.expires_in || 300) - 30);
		sessao = { bearer, expiraEm: Date.now() + ttl * 1000 };
	}

	async function bearer() {
		if (!sessao || Date.now() >= sessao.expiraEm) await autenticar();
		return sessao.bearer;
	}

	/** Chama um serviço permitido. Renova o login uma vez se a sessão expirou. */
	async function servico(serviceName, requestBody, tentativa = 0) {
		const modulo = SERVICOS_PERMITIDOS[serviceName];
		if (!modulo) throw new ErroSankhya(`Serviço não permitido por esta ferramenta: ${serviceName}`);
		const url = `${base}/gateway/v1/${modulo}/service.sbr?serviceName=${encodeURIComponent(serviceName)}&outputType=json`;
		const r = await http(url, {
			method: 'POST',
			headers: {
				Authorization: 'Bearer ' + (await bearer()),
				'Content-Type': 'application/json'
			},
			body: JSON.stringify({ serviceName, requestBody })
		});
		const expirou = r.status === 401 || r.status === 403 || String(r.json?.status) === '3';
		if (expirou && tentativa === 0) {
			sessao = null;
			return servico(serviceName, requestBody, 1);
		}
		if (r.status >= 400 || !r.json)
			throw new ErroSankhya(`Erro HTTP ${r.status} do Sankhya em ${serviceName}.`, {
				http: r.status,
				detalhe: (r.txt || '').slice(0, 500)
			});
		if (String(r.json.status) !== '1') {
			const msg = r.json.statusMessage || 'Erro sem mensagem.';
			throw new ErroSankhya(`Sankhya: ${msg}`, { servico: serviceName });
		}
		return r.json.responseBody || {};
	}

	async function loadRecords(entidade, campos, expressao, parametros = [], offsetPage = 0) {
		const dataSet = {
			rootEntity: entidade,
			includePresentationFields: 'N',
			offsetPage: String(offsetPage),
			entity: { fieldset: { list: campos.join(',') } }
		};
		if (expressao) {
			dataSet.criteria = {
				expression: v(expressao),
				parameter: parametros.map((p) => ({ $: String(p.valor), type: p.tipo || 'S' }))
			};
		}
		return parseLoadRecords(await servico('CRUDServiceProvider.loadRecords', { dataSet }));
	}

	// Nomes de campo vão na expressão: só aceitamos identificadores simples.
	const ident = (lista, padrao) => {
		const l = (lista?.length ? lista : padrao).map((c) => String(c).trim().toUpperCase());
		const ruim = l.find((c) => !/^[A-Z_][A-Z0-9_]{0,40}$/.test(c));
		if (ruim) throw new ErroSankhya(`Nome de campo inválido: ${ruim}`);
		return l;
	};
	const camposProduto = ident(cfg.camposProduto, [
		'CODPROD',
		'DESCRPROD',
		'REFERENCIA',
		'REFFORN',
		'MARCA',
		'CODVOL',
		'ATIVO'
	]);
	const camposReferencia = ident(cfg.camposReferencia, ['REFERENCIA', 'REFFORN']);

	return {
		modo: 'sankhya',
		servico,
		loadRecords,

		async testarConexao() {
			sessao = null;
			await bearer();
			const r = await loadRecords('Produto', ['CODPROD', 'DESCRPROD'], 'this.CODPROD > 0', [], 0);
			return { ok: true, amostra: r.registros.slice(0, 3) };
		},

		/**
		 * Busca produtos por descrição (todas as palavras), por código interno
		 * exato ou por referência/código do fornecedor.
		 */
		async buscarProdutos({ termo, limite = 15, somenteAtivos = true }) {
			const t = String(termo || '').trim();
			if (!t) throw new ErroSankhya('Informe um termo de busca.');
			const palavras = t
				.split(/\s+/)
				.filter((p) => p.length > 0)
				.slice(0, 6);
			const conds = [];
			const params = [];
			conds.push('(' + palavras.map(() => 'UPPER(this.DESCRPROD) LIKE ?').join(' AND ') + ')');
			for (const p of palavras) params.push({ valor: likeParam(p) });
			for (const c of camposReferencia) {
				conds.push(`UPPER(this.${c}) = ?`);
				params.push({ valor: t.toUpperCase() });
			}
			if (/^\d+$/.test(t)) {
				conds.push('this.CODPROD = ?');
				params.push({ valor: t, tipo: 'I' });
			}
			let expr = '(' + conds.join(' OR ') + ')';
			if (somenteAtivos) expr += " AND this.ATIVO = 'S'";
			const r = await loadRecords('Produto', camposProduto, expr, params);
			return {
				produtos: r.registros.slice(0, Math.min(Math.max(1, limite), 50)),
				total: r.total,
				temMais: r.temMais || r.registros.length > limite
			};
		},

		async obterProduto({ codprod }) {
			const r = await loadRecords('Produto', camposProduto, 'this.CODPROD = ?', [
				{ valor: codprod, tipo: 'I' }
			]);
			return r.registros[0] || null;
		},

		async buscarParceiros({ termo, limite = 10 }) {
			const t = String(termo || '').trim();
			if (!t) throw new ErroSankhya('Informe um termo de busca.');
			const digitos = t.replace(/\D/g, '');
			const conds = ['UPPER(this.NOMEPARC) LIKE ?', 'UPPER(this.RAZAOSOCIAL) LIKE ?'];
			const params = [{ valor: likeParam(t) }, { valor: likeParam(t) }];
			if (digitos.length >= 11) {
				conds.push('this.CGC_CPF = ?');
				params.push({ valor: digitos });
			}
			if (/^\d+$/.test(t) && t.length < 11) {
				conds.push('this.CODPARC = ?');
				params.push({ valor: t, tipo: 'I' });
			}
			const r = await loadRecords(
				'Parceiro',
				['CODPARC', 'NOMEPARC', 'RAZAOSOCIAL', 'CGC_CPF', 'ATIVO'],
				'(' + conds.join(' OR ') + ')',
				params
			);
			return { parceiros: r.registros.slice(0, limite), total: r.total };
		},

		/**
		 * Cria a nota (ex.: solicitação de compra) via CACSP.incluirNota.
		 * NUNCA confirma: a nota fica pendente para liberação manual.
		 */
		async criarSolicitacao(dados) {
			const p = { ...(cfg.solicitacao || {}), ...dados };
			if (!p.codTipOper)
				throw new ErroSankhya(
					'Configure a TOP (tipo de operação) da solicitação de compra em Configurações.'
				);
			const itens = Array.isArray(p.itens) ? p.itens : [];
			if (!itens.length) throw new ErroSankhya('A solicitação precisa de ao menos um item.');
			if (itens.length > 200) throw new ErroSankhya('Máximo de 200 itens por solicitação.');

			const cab = {
				NUNOTA: {},
				CODTIPOPER: v(p.codTipOper),
				CODEMP: v(p.codEmp || '1'),
				DTNEG: v(p.dtNeg || dataSankhya()),
				CODVEND: v(p.codVend || '0')
			};
			if (p.codParc) cab.CODPARC = v(p.codParc);
			if (p.codTipVenda) cab.CODTIPVENDA = v(p.codTipVenda);
			if (p.codCenCus) cab.CODCENCUS = v(p.codCenCus);
			if (p.codNat) cab.CODNAT = v(p.codNat);
			if (p.observacao) cab.OBSERVACAO = v(String(p.observacao).slice(0, 4000));

			const informarPreco = itens.some((i) => i.valorUnitario != null);
			const item = itens.map((i) => {
				const qtd = Number(i.quantidade);
				if (!i.codprod || !(qtd > 0))
					throw new ErroSankhya('Cada item precisa de codprod e quantidade maior que zero.');
				const it = {
					NUNOTA: {},
					CODPROD: v(i.codprod),
					QTDNEG: v(qtd),
					CODLOCALORIG: v(i.codLocal || p.codLocalOrig || '0')
				};
				if (i.codvol) it.CODVOL = v(i.codvol);
				if (i.valorUnitario != null) it.VLRUNIT = v(Number(i.valorUnitario));
				if (i.observacao) it.OBSERVACAO = v(String(i.observacao).slice(0, 500));
				return it;
			});

			const corpo = {
				nota: {
					cabecalho: cab,
					itens: { INFORMARPRECO: informarPreco ? 'True' : 'False', item }
				}
			};
			const rb = await servico('CACSP.incluirNota', corpo);
			const nunota = rb?.pk?.NUNOTA?.$ ?? rb?.pk?.NUNOTA ?? null;
			if (!nunota) throw new ErroSankhya('O Sankhya não devolveu o número único (NUNOTA).');
			return { nunota: String(nunota), itens: itens.length, situacao: 'pendente de liberação' };
		},

		async consultarNota({ nunota }) {
			const r = await loadRecords(
				'CabecalhoNota',
				[
					'NUNOTA',
					'NUMNOTA',
					'CODTIPOPER',
					'CODPARC',
					'DTNEG',
					'STATUSNOTA',
					'PENDENTE',
					'VLRNOTA'
				],
				'this.NUNOTA = ?',
				[{ valor: nunota, tipo: 'I' }]
			);
			return r.registros[0] || null;
		},

		/** SELECT livre via DbExplorerSP (só quando liberado na configuração). */
		async consultarSql({ sql, limite = 100 }) {
			const s = String(sql || '')
				.trim()
				.replace(/;+\s*$/, '');
			if (!/^(select|with)\s/i.test(s) || s.includes(';'))
				throw new ErroSankhya('Somente uma consulta SELECT é permitida.');
			const rb = await servico('DbExplorerSP.executeQuery', { sql: s });
			const nomes = (rb.fieldsMetadata || []).map((f) => f.name);
			const linhas = (rb.rows || []).slice(0, Math.min(limite, 500)).map((row) => {
				const o = {};
				nomes.forEach((n, i) => (o[n] = row[i]));
				return o;
			});
			return { colunas: nomes, linhas, total: (rb.rows || []).length };
		}
	};
}

// Gateway Sankhya SIMULADO: um `fetch` falso que responde como a API real
// (mesmos formatos), com um catálogo pequeno de exemplo. Usado enquanto o
// cliente não cadastra as credenciais (a instância nasce em modo simulado)
// e nos testes automatizados — assim o mesmo cliente real é exercitado.

const PRODUTOS = [
	[1001, 'PARAFUSO SEXTAVADO ZINCADO M8 X 30', 'PSZ-M8X30', 'CIS-8830', 'CISER', 'UN'],
	[1002, 'PARAFUSO SEXTAVADO ZINCADO M10 X 40', 'PSZ-M10X40', 'CIS-1040', 'CISER', 'UN'],
	[1003, 'PORCA SEXTAVADA ZINCADA M8', 'PCZ-M8', 'CIS-P08', 'CISER', 'UN'],
	[1004, 'ARRUELA LISA ZINCADA 8MM', 'ARZ-8', 'CIS-A08', 'CISER', 'UN'],
	[2001, 'CABO FLEXIVEL 2,5MM AZUL 100M', 'CF25-AZ', 'SIL-25AZ', 'SIL', 'RL'],
	[2002, 'CABO FLEXIVEL 4MM PRETO 100M', 'CF40-PT', 'SIL-40PT', 'SIL', 'RL'],
	[2003, 'DISJUNTOR MONOPOLAR 20A CURVA C', 'DJ1P20C', '5SL1120-7', 'SIEMENS', 'UN'],
	[2004, 'DISJUNTOR BIPOLAR 32A CURVA C', 'DJ2P32C', '5SL1232-7', 'SIEMENS', 'UN'],
	[3001, 'LUVA NITRILICA DESCARTAVEL TAM M CX 100', 'LNM-100', 'SUP-LN-M', 'SUPERMAX', 'CX'],
	[3002, 'OCULOS DE PROTECAO INCOLOR', 'OCP-INC', 'KAL-OC01', 'KALIPSO', 'UN'],
	[3003, 'PAPEL A4 75G RESMA 500 FOLHAS', 'PA4-500', 'CHA-A4', 'CHAMEX', 'PCT'],
	[3004, 'CANETA ESFEROGRAFICA AZUL CX 50', 'CEA-50', 'BIC-CRAZ', 'BIC', 'CX']
].map(([CODPROD, DESCRPROD, REFERENCIA, REFFORN, MARCA, CODVOL]) => ({
	CODPROD: String(CODPROD),
	DESCRPROD,
	REFERENCIA,
	REFFORN,
	MARCA,
	CODVOL,
	ATIVO: 'S'
}));

const PARCEIROS = [
	{
		CODPARC: '10',
		NOMEPARC: 'DISTRIBUIDORA ALFA',
		RAZAOSOCIAL: 'ALFA DISTRIBUIDORA LTDA',
		CGC_CPF: '11222333000181',
		ATIVO: 'S'
	},
	{
		CODPARC: '20',
		NOMEPARC: 'ELETRICA BETA',
		RAZAOSOCIAL: 'BETA MATERIAIS ELETRICOS LTDA',
		CGC_CPF: '44555666000172',
		ATIVO: 'S'
	}
];

function entidades(registros, campos) {
	const lista = registros.map((r) => {
		const e = {};
		campos.forEach((c, i) => (e['f' + i] = r[c] == null ? {} : { $: String(r[c]) }));
		return e;
	});
	return {
		total: String(lista.length),
		hasMoreResult: 'false',
		offsetPage: '0',
		metadata: { fields: { field: campos.map((name) => ({ name })) } },
		// O Sankhya real devolve objeto quando há 1 registro: imitamos isso.
		entity: lista.length === 1 ? lista[0] : lista
	};
}

function filtrar(base, expressao, params, camposTexto, camposIguais) {
	const vals = (params || []).map((p) => String(p.$).toUpperCase());
	if (!vals.length) return base;
	const likes = vals
		.filter((x) => x.startsWith('%'))
		.map((x) => x.replace(/^%|%$/g, '').split('%'));
	const iguais = vals.filter((x) => !x.startsWith('%'));
	return base.filter((r) => {
		const texto = camposTexto.map((c) => String(r[c] || '').toUpperCase()).join(' ');
		const okLike =
			likes.length > 0 && likes.every((partes) => partes.every((p) => texto.includes(p)));
		const okIgual = iguais.some((x) =>
			camposIguais.some((c) => String(r[c] || '').toUpperCase() === x)
		);
		return okLike || okIgual;
	});
}

export function criarGatewaySimulado({ bearer = 'token-simulado' } = {}) {
	const notas = new Map();
	let proximo = 50001;
	const chamadas = [];

	const ok = (responseBody) => ({ status: '1', responseBody });
	const resp = (status, obj) =>
		new Response(JSON.stringify(obj), { status, headers: { 'content-type': 'application/json' } });

	async function fetchSimulado(url, init = {}) {
		const u = new URL(url);
		const h = Object.fromEntries(
			Object.entries(init.headers || {}).map(([k, v]) => [k.toLowerCase(), v])
		);
		if (u.pathname === '/authenticate') {
			chamadas.push({ tipo: 'auth', headers: h, body: String(init.body || '') });
			return resp(200, { access_token: bearer, expires_in: 300, token_type: 'Bearer' });
		}
		if (u.pathname === '/login') {
			chamadas.push({ tipo: 'login', headers: h });
			return resp(200, { bearerToken: bearer });
		}
		if (!u.pathname.endsWith('/service.sbr')) return resp(404, { erro: 'não encontrado' });
		if (h.authorization !== 'Bearer ' + bearer)
			return resp(401, { status: '3', statusMessage: 'Não autorizado.' });

		const corpo = JSON.parse(init.body || '{}');
		const nome = u.searchParams.get('serviceName');
		chamadas.push({ tipo: 'servico', nome, modulo: u.pathname.split('/')[3], corpo });
		const rb = corpo.requestBody || {};

		if (nome === 'CRUDServiceProvider.loadRecords') {
			const ds = rb.dataSet || {};
			const campos = String(ds.entity?.fieldset?.list || '')
				.split(',')
				.filter(Boolean);
			const expr = ds.criteria?.expression?.$ || '';
			const params = ds.criteria?.parameter || [];
			let base = [];
			if (ds.rootEntity === 'Produto')
				base = filtrar(PRODUTOS, expr, params, ['DESCRPROD'], ['CODPROD', 'REFERENCIA', 'REFFORN']);
			else if (ds.rootEntity === 'Parceiro')
				base = filtrar(
					PARCEIROS,
					expr,
					params,
					['NOMEPARC', 'RAZAOSOCIAL'],
					['CODPARC', 'CGC_CPF']
				);
			else if (ds.rootEntity === 'CabecalhoNota')
				base = [...notas.values()].filter((n) => params.some((p) => String(p.$) === n.NUNOTA));
			else
				return resp(200, {
					status: '0',
					statusMessage: `Entidade ${ds.rootEntity} não existe no simulador.`
				});
			return resp(200, ok({ entities: entidades(base, campos) }));
		}

		if (nome === 'CACSP.incluirNota') {
			const cab = rb.nota?.cabecalho || {};
			let itens = rb.nota?.itens?.item || [];
			if (!Array.isArray(itens)) itens = [itens];
			for (const it of itens) {
				if (!PRODUTOS.some((p) => p.CODPROD === it.CODPROD?.$))
					return resp(200, {
						status: '0',
						statusMessage: `Produto ${it.CODPROD?.$} não encontrado.`
					});
			}
			const NUNOTA = String(proximo++);
			notas.set(NUNOTA, {
				NUNOTA,
				NUMNOTA: '0',
				CODTIPOPER: cab.CODTIPOPER?.$,
				CODPARC: cab.CODPARC?.$ ?? null,
				DTNEG: cab.DTNEG?.$,
				STATUSNOTA: 'A', // A = em aberto (não confirmada)
				PENDENTE: 'S',
				VLRNOTA: '0'
			});
			return resp(200, ok({ pk: { NUNOTA: { $: NUNOTA } } }));
		}

		if (nome === 'DbExplorerSP.executeQuery') {
			return resp(
				200,
				ok({
					fieldsMetadata: [{ name: 'CODPROD' }, { name: 'DESCRPROD' }],
					rows: PRODUTOS.slice(0, 5).map((p) => [Number(p.CODPROD), p.DESCRPROD])
				})
			);
		}

		return resp(200, { status: '0', statusMessage: `Serviço ${nome} não existe no simulador.` });
	}

	return { fetch: fetchSimulado, chamadas, notas };
}

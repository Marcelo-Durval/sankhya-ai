// Painel do Sankhya IA (sem dependências).
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
let config = null;

function esc(v) {
	return String(v ?? '').replace(
		/[&<>"']/g,
		(c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]
	);
}

function msg(el, texto, tipo = 'ok') {
	const alvo = typeof el === 'string' ? $(el) : el;
	alvo.innerHTML = texto ? `<div class="msg ${tipo}">${esc(texto)}</div>` : '';
}

async function api(caminho, { metodo = 'GET', corpo } = {}) {
	const r = await fetch('/api' + caminho, {
		method: metodo,
		headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'sankhya-ia' },
		body: corpo === undefined ? undefined : JSON.stringify(corpo),
		credentials: 'same-origin'
	});
	let dados = {};
	try {
		dados = await r.json();
	} catch {}
	if (r.status === 401 && caminho !== '/sessao') mostrarLogin();
	if (!r.ok)
		throw Object.assign(new Error(dados.erro || `Erro ${r.status}`), { status: r.status, dados });
	return dados;
}

function mostrarLogin() {
	$('#app').classList.add('oculto');
	$('#login').classList.remove('oculto');
}

async function iniciar() {
	try {
		await api('/sessao');
	} catch {
		return mostrarLogin();
	}
	$('#login').classList.add('oculto');
	$('#app').classList.remove('oculto');
	await carregarConfig();
}

$('#f-login').addEventListener('submit', async (e) => {
	e.preventDefault();
	try {
		await api('/sessao', {
			metodo: 'POST',
			corpo: { email: $('#l-email').value, senha: $('#l-senha').value }
		});
		$('#l-senha').value = '';
		msg('#l-msg', '');
		iniciar();
	} catch (err) {
		msg('#l-msg', err.message, 'err');
	}
});

$('#b-sair').addEventListener('click', async () => {
	await api('/sessao', { metodo: 'DELETE' }).catch(() => {});
	mostrarLogin();
});

// ---------- abas ----------
$$('nav button').forEach((b) =>
	b.addEventListener('click', () => {
		$$('nav button').forEach((x) => x.classList.toggle('ativo', x === b));
		$$('[data-painel]').forEach((p) =>
			p.classList.toggle('oculto', p.dataset.painel !== b.dataset.aba)
		);
		if (b.dataset.aba === 'historico') carregarHistorico();
	})
);

// ---------- configuração ----------
async function carregarConfig() {
	config = await api('/config');
	const selo = $('#selo-modo');
	selo.className = 'selo ' + config.modo;
	selo.textContent = config.modo === 'sankhya' ? 'Conectado ao Sankhya' : 'Modo simulado';
	$('#aviso-simulado').classList.toggle('oculto', config.modo !== 'simulado');

	for (const k of ['baseUrl', 'authPath', 'clientId', 'usuario'])
		$('#s-' + k).value = config.sankhya[k] || '';
	$('#s-auth').value = config.sankhya.auth || 'oauth';
	for (const k of ['token', 'clientSecret', 'appKey', 'senha']) {
		$('#s-' + k).value = '';
		$('#s-' + k).placeholder = config.sankhya[k] ? '•••••• (salvo)' : '';
	}
	for (const [k, v] of Object.entries(config.solicitacao || {})) {
		const el = $('#q-' + k);
		if (el) el.value = v || '';
	}
	trocarAuth();
	$('#ia-estado').textContent = config.ia.configurada
		? `Configurada (modelo ${config.ia.modelo}).`
		: 'Não configurada.';
	renderChaves();
	renderConectar();
}

function trocarAuth() {
	const a = $('#s-auth').value;
	$$('[data-auth]').forEach((el) => el.classList.toggle('oculto', el.dataset.auth !== a));
}
$('#s-auth').addEventListener('change', trocarAuth);

$('#f-sankhya').addEventListener('submit', async (e) => {
	e.preventDefault();
	const sankhya = {
		baseUrl: $('#s-baseUrl').value.trim(),
		auth: $('#s-auth').value,
		clientId: $('#s-clientId').value,
		authPath: $('#s-authPath').value.trim(),
		usuario: $('#s-usuario').value
	};
	for (const k of ['token', 'clientSecret', 'appKey', 'senha'])
		if ($('#s-' + k).value) sankhya[k] = $('#s-' + k).value;
	const solicitacao = {};
	$$('[id^="q-"]').forEach((el) => (solicitacao[el.id.slice(2)] = el.value.trim()));
	try {
		await api('/config/sankhya', { metodo: 'PUT', corpo: { sankhya, solicitacao } });
		await carregarConfig();
		msg('#s-msg', 'Salvo.');
	} catch (err) {
		msg('#s-msg', err.message, 'err');
	}
});

$('#b-limpar').addEventListener('click', async () => {
	if (!confirm('Apagar as credenciais do Sankhya? A ferramenta volta ao modo simulado.')) return;
	await api('/config/sankhya', {
		metodo: 'PUT',
		corpo: { sankhya: { token: null, clientSecret: null, appKey: null, senha: null } }
	});
	await carregarConfig();
	msg('#s-msg', 'Credenciais apagadas.');
});

$('#b-testar').addEventListener('click', async (e) => {
	e.target.disabled = true;
	msg('#s-msg', 'Testando…', 'info');
	try {
		const r = await api('/sankhya/testar', { metodo: 'POST', corpo: {} });
		const amostra = (r.amostra || []).map((p) => `${p.CODPROD} - ${p.DESCRPROD}`).join('\n');
		msg(
			'#s-msg',
			`Conexão OK (${r.modo === 'simulado' ? 'modo simulado' : 'Sankhya'}).${amostra ? '\nAmostra:\n' + amostra : ''}`
		);
	} catch (err) {
		msg('#s-msg', 'Falhou: ' + err.message, 'err');
	} finally {
		e.target.disabled = false;
	}
});

$('#f-ia').addEventListener('submit', async (e) => {
	e.preventDefault();
	const k = $('#ia-key').value.trim();
	if (!k) return msg('#ia-msg', 'Cole a chave.', 'err');
	await api('/config/ia', { metodo: 'PUT', corpo: { anthropicApiKey: k } });
	$('#ia-key').value = '';
	await carregarConfig();
	msg('#ia-msg', 'Chave salva.');
});
$('#b-ia-rem').addEventListener('click', async () => {
	await api('/config/ia', { metodo: 'PUT', corpo: { anthropicApiKey: '' } });
	await carregarConfig();
	msg('#ia-msg', 'Chave removida.');
});

$('#f-senha').addEventListener('submit', async (e) => {
	e.preventDefault();
	try {
		await api('/config/senha', {
			metodo: 'PUT',
			corpo: { atual: $('#p-atual').value, nova: $('#p-nova').value }
		});
		$('#p-atual').value = $('#p-nova').value = '';
		msg('#p-msg', 'Senha trocada.');
	} catch (err) {
		msg('#p-msg', err.message, 'err');
	}
});

// ---------- chaves e conexão ----------
function renderChaves() {
	$('#c-tabela tbody').innerHTML =
		config.chaves
			.map(
				(c) =>
					`<tr><td>${esc(c.nome)}</td><td class="mono">${esc(c.prefixo)}…</td><td>${new Date(c.criadaEm).toLocaleString('pt-BR')}</td><td><button class="btn perigo" data-revogar="${esc(c.id)}">Revogar</button></td></tr>`
			)
			.join('') || '<tr><td colspan="4" class="small">Nenhuma chave criada.</td></tr>';
	$$('[data-revogar]').forEach((b) =>
		b.addEventListener('click', async () => {
			if (!confirm('Revogar esta chave? Quem a usa perde o acesso.')) return;
			await api('/chaves/' + b.dataset.revogar, { metodo: 'DELETE' });
			await carregarConfig();
		})
	);
}

function renderConectar(chave = 'SUA_CHAVE') {
	$('#mcp-cc').textContent =
		`claude mcp add --transport http sankhya ${config.urlMcp} \\\n  --header "Authorization: Bearer ${chave}"`;
	$('#mcp-url').textContent = `${config.urlMcp}/k/${chave}`;
	$('#api-ex').textContent =
		`# Buscar produtos\ncurl -s ${config.urlApi}/ferramentas/buscar_produtos \\\n  -H "Authorization: Bearer ${chave}" -H "Content-Type: application/json" \\\n  -d '{"termo":"parafuso m8"}'\n\n` +
		`# Criar solicitação de compra (fica pendente de liberação)\ncurl -s ${config.urlApi}/ferramentas/criar_solicitacao_compra \\\n  -H "Authorization: Bearer ${chave}" -H "Content-Type: application/json" \\\n  -d '{"itens":[{"codprod":1001,"quantidade":10}],"observacao":"Orçamento 123"}'\n\n` +
		`# Orçamento com IA (texto) — modo "buscar" ou "criar"\ncurl -s ${config.urlApi}/ia/orcamento \\\n  -H "Authorization: Bearer ${chave}" -H "Content-Type: application/json" \\\n  -d '{"modo":"buscar","texto":"10 parafusos M8x30\\n2 rolos cabo 2,5 azul"}'\n\n` +
		`# Lista de funções e parâmetros\ncurl -s ${config.urlApi}/ferramentas -H "Authorization: Bearer ${chave}"`;
}

$('#f-chave').addEventListener('submit', async (e) => {
	e.preventDefault();
	const c = await api('/chaves', {
		metodo: 'POST',
		corpo: { nome: $('#c-nome').value || 'Chave' }
	});
	$('#c-nome').value = '';
	await carregarConfig();
	$('#c-nova').innerHTML =
		`<div class="msg ok">Chave criada — copie agora, ela não será mostrada de novo:<br><code>${esc(c.valor)}</code></div>`;
	renderConectar(c.valor);
});

// ---------- busca ----------
$('#f-busca').addEventListener('submit', async (e) => {
	e.preventDefault();
	const termo = $('#b-termo').value.trim();
	if (!termo) return;
	msg('#b-msg', 'Buscando…', 'info');
	try {
		const r = await api('/ferramentas/buscar_produtos', {
			metodo: 'POST',
			corpo: { termo, limite: 50 }
		});
		const lista = r.resultado.produtos;
		msg(
			'#b-msg',
			lista.length ? `${lista.length} produto(s).` : 'Nada encontrado.',
			lista.length ? 'ok' : 'info'
		);
		const t = $('#b-tabela');
		t.classList.toggle('oculto', !lista.length);
		if (!lista.length) return;
		const cols = Object.keys(lista[0]);
		$('thead', t).innerHTML = '<tr>' + cols.map((c) => `<th>${esc(c)}</th>`).join('') + '</tr>';
		$('tbody', t).innerHTML = lista
			.map((p) => '<tr>' + cols.map((c) => `<td>${esc(p[c])}</td>`).join('') + '</tr>')
			.join('');
	} catch (err) {
		msg('#b-msg', err.message, 'err');
	}
});

// ---------- orçamento com IA ----------
function lerArquivo(f) {
	return new Promise((ok, falha) => {
		const r = new FileReader();
		r.onload = () => ok(String(r.result).split(',')[1]);
		r.onerror = falha;
		r.readAsDataURL(f);
	});
}

let ultimoResultado = null;

$('#b-orc').addEventListener('click', async (e) => {
	const modo = $('input[name="o-modo"]:checked').value;
	const f = $('#o-arquivo').files[0];
	const texto = $('#o-texto').value;
	if (!f && !texto.trim()) return msg('#o-msg', 'Cole o texto ou anexe um arquivo.', 'err');
	if (
		modo === 'criar' &&
		!confirm(
			'A IA vai criar a solicitação de compra no Sankhya (pendente de liberação). Continuar?'
		)
	)
		return;
	const corpo = { modo, texto, instrucoes: $('#o-instr').value };
	if (f)
		corpo.arquivo = {
			nome: f.name,
			tipo: f.type || (f.name.endsWith('.csv') ? 'text/csv' : ''),
			base64: await lerArquivo(f)
		};
	e.target.disabled = true;
	msg('#o-msg', '');
	const inicio = Date.now();
	const tick = setInterval(
		() =>
			($('#o-status').textContent =
				`Processando… ${Math.round((Date.now() - inicio) / 1000)}s (pode levar alguns minutos em orçamentos grandes)`),
		1000
	);
	try {
		const r = await api('/ia/orcamento', { metodo: 'POST', corpo });
		ultimoResultado = r;
		renderResultado(r);
	} catch (err) {
		msg('#o-msg', err.message, 'err');
	} finally {
		clearInterval(tick);
		$('#o-status').textContent = '';
		e.target.disabled = false;
	}
});

const ROTULO = { alta: 'alta', media: 'média', baixa: 'baixa', nao_encontrado: 'não encontrado' };

function renderResultado(r) {
	$('#o-resultado').classList.remove('oculto');
	$('#o-solic').innerHTML = r.solicitacoes.length
		? r.solicitacoes
				.map(
					(s) =>
						`<div class="msg ok">Solicitação criada no Sankhya: NUNOTA <b>${esc(s.nunota)}</b> (${esc(s.itens)} itens) — pendente de liberação.</div>`
				)
				.join('')
		: '';
	if (r.incompleto)
		$('#o-solic').innerHTML +=
			'<div class="msg err">A IA não concluiu todo o processamento (limite atingido). Confira o resultado.</div>';
	if (r.modoSankhya === 'simulado')
		$('#o-solic').innerHTML +=
			'<div class="msg info">Modo simulado: catálogo de exemplo, nada foi gravado no Sankhya real.</div>';
	$('#o-tabela tbody').innerHTML =
		r.itens
			.map((i) => {
				const alt = (i.alternativas || []).map((a) => `${a.codprod} - ${a.descricao}`).join('; ');
				return `<tr><td>${esc(i.item_orcamento)}</td><td>${esc(i.quantidade)} ${esc(i.unidade || '')}</td><td class="mono"><b>${esc(i.codprod ?? '—')}</b></td><td>${esc(i.descricao_sankhya ?? '')}</td><td>${esc(i.codvol ?? '')}</td><td><span class="conf ${esc(i.confianca)}">${esc(ROTULO[i.confianca] || i.confianca)}</span></td><td>${esc(i.observacao || '')}${alt ? '<br><span class="small">Alternativas: ' + esc(alt) + '</span>' : ''}</td></tr>`;
			})
			.join('') ||
		'<tr><td colspan="7" class="small">A IA não devolveu a tabela estruturada; veja o resumo abaixo.</td></tr>';
	$('#o-resposta').textContent = r.resposta;
}

$('#b-copiar').addEventListener('click', async () => {
	if (!ultimoResultado) return;
	const linhas = [
		[
			'Item do orçamento',
			'Qtd',
			'Unidade',
			'CODPROD',
			'Produto Sankhya',
			'CODVOL',
			'Confiança',
			'Obs.'
		]
	];
	for (const i of ultimoResultado.itens)
		linhas.push(
			[
				i.item_orcamento,
				i.quantidade,
				i.unidade,
				i.codprod,
				i.descricao_sankhya,
				i.codvol,
				ROTULO[i.confianca] || i.confianca,
				i.observacao
			].map((x) => String(x ?? ''))
		);
	await navigator.clipboard.writeText(linhas.map((l) => l.join('\t')).join('\n'));
	$('#b-copiar').textContent = 'Copiado!';
	setTimeout(() => ($('#b-copiar').textContent = 'Copiar tabela'), 1500);
});

// ---------- histórico ----------
const ACOES = {
	criar_solicitacao_compra: 'Solicitação criada',
	ia_orcamento: 'Orçamento com IA',
	config_sankhya: 'Config. Sankhya',
	config_ia: 'Config. IA',
	chave_criada: 'Chave criada',
	chave_revogada: 'Chave revogada',
	troca_senha: 'Troca de senha',
	login: 'Login'
};

function detalhe(e) {
	if (e.acao === 'criar_solicitacao_compra')
		return e.ok
			? `NUNOTA ${e.resultado?.nunota} · ${e.args?.itens?.length} itens`
			: 'Falhou: ' + e.erro;
	if (e.acao === 'ia_orcamento')
		return e.ok === false
			? 'Falhou: ' + e.erro
			: `${e.modo} · ${e.itens} itens${e.nunotas?.length ? ' · NUNOTA ' + e.nunotas.join(', ') : ''}`;
	if (e.acao === 'login') return e.ok ? 'ok' : `falhou (${e.ip || ''})`;
	if (e.nome) return e.nome;
	if (e.campos) return e.campos.join(', ');
	return '';
}

async function carregarHistorico() {
	const { eventos } = await api('/auditoria');
	$('#h-tabela tbody').innerHTML =
		eventos
			.map(
				(e) =>
					`<tr><td>${new Date(e.em).toLocaleString('pt-BR')}</td><td>${esc(ACOES[e.acao] || e.acao)}</td><td class="small">${esc(e.origem || '')}</td><td>${esc(detalhe(e))}</td></tr>`
			)
			.join('') || '<tr><td colspan="4" class="small">Sem eventos.</td></tr>';
}
$('#b-hist').addEventListener('click', carregarHistorico);

iniciar();

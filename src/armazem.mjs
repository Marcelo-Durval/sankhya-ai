// Armazenamento local (volume de dados): configurações, chaves de API,
// senha do painel e trilha de auditoria. Segredos são cifrados em repouso
// com AES-256-GCM (chave derivada de APP_MASTER_KEY).
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

// Campos que nunca ficam em texto puro no disco nem voltam para o navegador.
export const CAMPOS_SECRETOS = ['token', 'clientSecret', 'senha', 'appKey', 'anthropicApiKey'];

export const PADROES_SOLICITACAO = {
	codTipOper: '',
	codTipVenda: '',
	codEmp: '1',
	codParc: '',
	codCenCus: '',
	codNat: '',
	codVend: '0',
	codLocalOrig: '0'
};

export function criarArmazem({ dataDir, masterKey }) {
	fs.mkdirSync(dataDir, { recursive: true });
	const arq = path.join(dataDir, 'config.json');
	const arqAudit = path.join(dataDir, 'auditoria.jsonl');
	const chave = crypto
		.createHash('sha256')
		.update('sankhya-ia:' + (masterKey || 'sem-chave-mestra'))
		.digest();

	function cifrar(txt) {
		if (!txt) return '';
		const iv = crypto.randomBytes(12);
		const c = crypto.createCipheriv('aes-256-gcm', chave, iv);
		const enc = Buffer.concat([c.update(String(txt), 'utf8'), c.final()]);
		return 'enc:' + Buffer.concat([iv, c.getAuthTag(), enc]).toString('base64');
	}

	function decifrar(v) {
		if (!v || typeof v !== 'string') return '';
		if (!v.startsWith('enc:')) return v;
		try {
			const b = Buffer.from(v.slice(4), 'base64');
			const d = crypto.createDecipheriv('aes-256-gcm', chave, b.subarray(0, 12));
			d.setAuthTag(b.subarray(12, 28));
			return Buffer.concat([d.update(b.subarray(28)), d.final()]).toString('utf8');
		} catch {
			// Chave mestra trocada: trata como não configurado (o cliente recadastra).
			return '';
		}
	}

	function lerBruto() {
		try {
			return JSON.parse(fs.readFileSync(arq, 'utf8'));
		} catch {
			return {};
		}
	}

	function gravarBruto(obj) {
		const tmp = arq + '.tmp';
		fs.writeFileSync(tmp, JSON.stringify(obj, null, '\t'), { mode: 0o600 });
		fs.renameSync(tmp, arq);
	}

	function decifrarObj(o) {
		const r = { ...o };
		for (const k of CAMPOS_SECRETOS) if (k in r) r[k] = decifrar(r[k]);
		return r;
	}

	return {
		/** Configuração do Sankhya com segredos decifrados (uso interno). */
		sankhya() {
			const b = lerBruto();
			return {
				...decifrarObj(b.sankhya || {}),
				solicitacao: { ...PADROES_SOLICITACAO, ...(b.solicitacao || {}) }
			};
		},

		/**
		 * Atualiza a configuração. Campo secreto vazio/ausente mantém o valor
		 * atual (a tela nunca recebe o segredo de volta, só "configurado").
		 */
		salvarSankhya(novo, solicitacao) {
			const b = lerBruto();
			const atual = b.sankhya || {};
			const r = { ...atual };
			for (const [k, v] of Object.entries(novo || {})) {
				if (CAMPOS_SECRETOS.includes(k)) {
					if (v === null) r[k] = '';
					else if (typeof v === 'string' && v !== '') r[k] = cifrar(v);
				} else if (typeof v === 'string') r[k] = v.trim();
			}
			b.sankhya = r;
			if (solicitacao) {
				const s = { ...PADROES_SOLICITACAO, ...(b.solicitacao || {}) };
				for (const k of Object.keys(PADROES_SOLICITACAO))
					if (typeof solicitacao[k] === 'string') s[k] = solicitacao[k].trim();
				b.solicitacao = s;
			}
			gravarBruto(b);
		},

		anthropicKey() {
			return decifrar(lerBruto().anthropicApiKey);
		},

		salvarAnthropicKey(k) {
			const b = lerBruto();
			b.anthropicApiKey = k ? cifrar(k) : '';
			gravarBruto(b);
		},

		// ---------- senha do painel ----------
		senhaHash() {
			return lerBruto().senhaHash || '';
		},

		salvarSenha(senha) {
			const sal = crypto.randomBytes(16);
			const h = crypto.scryptSync(senha, sal, 32);
			const b = lerBruto();
			b.senhaHash = 'scrypt:' + sal.toString('hex') + ':' + h.toString('hex');
			gravarBruto(b);
		},

		conferirSenhaGravada(senha) {
			const [alg, sal, h] = (lerBruto().senhaHash || '').split(':');
			if (alg !== 'scrypt' || !sal || !h) return false;
			const calc = crypto.scryptSync(String(senha), Buffer.from(sal, 'hex'), 32);
			return crypto.timingSafeEqual(calc, Buffer.from(h, 'hex'));
		},

		/** Segredo para assinar cookies de sessão (gerado uma vez). */
		segredoSessao() {
			const b = lerBruto();
			if (!b.segredoSessao) {
				b.segredoSessao = crypto.randomBytes(32).toString('hex');
				gravarBruto(b);
			}
			return b.segredoSessao;
		},

		// ---------- chaves de API (guardadas só como hash) ----------
		listarChaves() {
			return (lerBruto().chaves || []).map(({ hash, ...c }) => c);
		},

		criarChave(nome) {
			const valor = 'sk_sankhya_' + crypto.randomBytes(24).toString('base64url');
			const item = {
				id: crypto.randomBytes(6).toString('hex'),
				nome: String(nome || 'Chave').slice(0, 60),
				prefixo: valor.slice(0, 16),
				criadaEm: new Date().toISOString(),
				hash: crypto.createHash('sha256').update(valor).digest('hex')
			};
			const b = lerBruto();
			b.chaves = [...(b.chaves || []), item];
			gravarBruto(b);
			const { hash, ...pub } = item;
			return { ...pub, valor };
		},

		revogarChave(id) {
			const b = lerBruto();
			const antes = (b.chaves || []).length;
			b.chaves = (b.chaves || []).filter((c) => c.id !== id);
			gravarBruto(b);
			return b.chaves.length < antes;
		},

		/** Devolve a chave (sem hash) se o valor for válido. */
		validarChave(valor) {
			if (!valor) return null;
			const h = crypto.createHash('sha256').update(String(valor)).digest();
			for (const c of lerBruto().chaves || []) {
				const ch = Buffer.from(c.hash, 'hex');
				if (ch.length === h.length && crypto.timingSafeEqual(ch, h)) {
					const { hash, ...pub } = c;
					return pub;
				}
			}
			return null;
		},

		// ---------- auditoria ----------
		auditar(evento) {
			const linha = JSON.stringify({ em: new Date().toISOString(), ...evento }) + '\n';
			fs.appendFileSync(arqAudit, linha, { mode: 0o600 });
		},

		lerAuditoria(limite = 200) {
			try {
				const linhas = fs.readFileSync(arqAudit, 'utf8').trim().split('\n');
				return linhas
					.slice(-limite)
					.reverse()
					.map((l) => {
						try {
							return JSON.parse(l);
						} catch {
							return null;
						}
					})
					.filter(Boolean);
			} catch {
				return [];
			}
		}
	};
}

// Configuração vinda do ambiente (.env gerado pelo SaaS Hub). As credenciais
// do Sankhya e a chave da IA normalmente são cadastradas pelo cliente na tela
// de Configurações (gravadas cifradas no volume); as variáveis SANKHYA_* e
// ANTHROPIC_API_KEY aqui servem só de valor inicial/alternativo.
function lista(v) {
	return (v || '')
		.split(',')
		.map((s) => s.trim())
		.filter(Boolean);
}

function sim(v, padrao = false) {
	if (v === undefined || v === '') return padrao;
	return ['1', 'true', 'sim', 's', 'yes'].includes(String(v).toLowerCase());
}

export function lerConfig(e = process.env) {
	return {
		porta: Number(e.PORT || 8080),
		dataDir: e.DATA_DIR || './data',
		origem: e.APP_ORIGIN || '',
		// Cifra as credenciais gravadas (Hub: {{segredo}}, gerado por instância).
		masterKey: e.APP_MASTER_KEY || '',
		// Primeiro acesso (Hub: HUB_ADMIN_EMAIL / HUB_ADMIN_PASSWORD).
		adminEmail: e.ADMIN_EMAIL || e.HUB_ADMIN_EMAIL || '',
		adminSenha: e.ADMIN_PASSWORD || e.HUB_ADMIN_PASSWORD || '',
		// Chaves de API extras (além das criadas na tela). Opcional.
		apiKeysEnv: lista(e.BRIDGE_API_KEYS),
		// Consulta SQL livre (só SELECT) via DbExplorerSP. Desligada por padrão.
		permitirSql: sim(e.BRIDGE_PERMITIR_SQL, false),
		sankhyaEnv: {
			baseUrl: e.SANKHYA_BASE_URL || '',
			auth: e.SANKHYA_AUTH || '',
			token: e.SANKHYA_TOKEN || '',
			clientId: e.SANKHYA_CLIENT_ID || '',
			clientSecret: e.SANKHYA_CLIENT_SECRET || '',
			appKey: e.SANKHYA_APPKEY || '',
			usuario: e.SANKHYA_USUARIO || '',
			senha: e.SANKHYA_SENHA || ''
		},
		// Campos da entidade Produto devolvidos e usados para casar códigos impressos.
		camposProduto: lista(e.SANKHYA_CAMPOS_PRODUTO),
		camposReferencia: lista(e.SANKHYA_CAMPOS_REFERENCIA),
		anthropicKeyEnv: e.ANTHROPIC_API_KEY || '',
		ia: {
			modelo: e.IA_MODELO || 'claude-opus-5-5',
			esforco: e.IA_ESFORCO || 'medium',
			maxIteracoes: Number(e.IA_MAX_ITERACOES || 30)
		}
	};
}

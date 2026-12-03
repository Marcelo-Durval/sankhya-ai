import { lerConfig } from './config.mjs';
import { criarApp } from './app.mjs';

process.on('unhandledRejection', (e) => console.error('[sankhya-ia] rejeição não tratada:', e));

const cfg = lerConfig();
if (!cfg.masterKey || cfg.masterKey.length < 16) {
	console.error('APP_MASTER_KEY ausente ou curta (mín. 16 caracteres). Abortando.');
	process.exit(1);
}
if (!cfg.adminEmail || !cfg.adminSenha) {
	console.warn(
		'[sankhya-ia] ADMIN_EMAIL/ADMIN_PASSWORD (ou HUB_ADMIN_*) não definidos: o painel fica sem login.'
	);
}
const { servidor } = criarApp(cfg);
servidor.listen(cfg.porta, '0.0.0.0', () =>
	console.log(`[sankhya-ia] ouvindo na porta ${cfg.porta}`)
);
for (const s of ['SIGTERM', 'SIGINT']) process.on(s, () => servidor.close(() => process.exit(0)));

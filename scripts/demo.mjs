// Sobe local em modo simulado: http://localhost:8080 (login demo@local / demo-senha-123)
process.env.APP_MASTER_KEY ||= 'chave-mestra-de-demonstracao';
process.env.ADMIN_EMAIL ||= 'demo@local';
process.env.ADMIN_PASSWORD ||= 'demo-senha-123';
process.env.DATA_DIR ||= './data-demo';
await import('../src/server.mjs');

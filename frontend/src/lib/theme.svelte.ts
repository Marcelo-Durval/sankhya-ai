import { browser } from '$app/environment';
import {
	PALETTES,
	DEFAULT_LIGHT_ID,
	DEFAULT_DARK_ID,
	CUSTOM_ID,
	CUSTOM_BASES,
	getPalette,
	type ThemeMode
} from './themes';
import { buildAccentFamily } from './color';

/**
 * Tema do app (paletas do StyleSync + tema personalizado com cor de destaque
 * escolhida). Estado reativo (runes) e persistência em localStorage.
 * `initTheme()` roda uma vez no layout raiz, antes de qualquer tela pintar.
 */
// v2: o padrão virou o tema Corporativo (claro); a chave nova faz todo mundo começar nele.
const KEY_THEME = 'sankhyaia_theme_v2';
const KEY_CUSTOM = 'sankhyaia_theme_custom_v2';
const KEY_LAST_LIGHT = 'sankhyaia_last_light_v2';
const KEY_LAST_DARK = 'sankhyaia_last_dark_v2';
const KEY_BG = 'sankhyaia_theme_bg'; // lido pelo script inline do app.html (evita flash)

export const theme = $state<{ id: string; mode: ThemeMode; customAccent: string }>({
	id: DEFAULT_LIGHT_ID,
	mode: 'light',
	customAccent: '#1f6feb'
});

function guardar(chave: string, valor: string) {
	try {
		localStorage.setItem(chave, valor);
	} catch {
		// modo privado / storage bloqueado — segue sem persistir
	}
}
function ler(chave: string): string | null {
	try {
		return localStorage.getItem(chave);
	} catch {
		return null;
	}
}

function aplicar(vars: Record<string, string>) {
	if (!browser) return;
	const estilo = document.documentElement.style;
	for (const [k, v] of Object.entries(vars)) estilo.setProperty(`--${k}`, v);
	document.documentElement.style.colorScheme = theme.mode;
	document.documentElement.dataset.modo = theme.mode; // usado pelas cores dos gráficos (app.css)
	if (vars.bg) guardar(KEY_BG, vars.bg);
	const meta = document.querySelector('meta[name="theme-color"]');
	if (meta && vars.bg) meta.setAttribute('content', vars.bg);
}

export function setTheme(id: string) {
	const p = getPalette(id);
	if (!p) return;
	theme.id = p.id;
	theme.mode = p.mode;
	aplicar(p.vars);
	guardar(KEY_THEME, p.id);
	guardar(p.mode === 'light' ? KEY_LAST_LIGHT : KEY_LAST_DARK, p.id);
}

export function buildCustomVars(mode: ThemeMode, accentHex: string): Record<string, string> {
	const base = CUSTOM_BASES[mode === 'light' ? 'light' : 'dark'].vars;
	const f = buildAccentFamily(accentHex);
	return {
		...base,
		accent: f.accent,
		'accent-hover': f.accentHover,
		'accent-soft': f.accentSoft,
		'accent-ink': f.accentInk,
		'accent-dim': f.accentDim,
		'accent-rgb': f.accentRgb
	};
}

export function setCustomTheme(mode: ThemeMode, accentHex: string) {
	const m: ThemeMode = mode === 'light' ? 'light' : 'dark';
	theme.id = CUSTOM_ID;
	theme.mode = m;
	theme.customAccent = accentHex;
	aplicar(buildCustomVars(m, accentHex));
	guardar(KEY_THEME, CUSTOM_ID);
	guardar(KEY_CUSTOM, JSON.stringify({ mode: m, accent: accentHex }));
}

/** Alterna claro/escuro mantendo a "família" (última paleta usada em cada modo). */
export function toggleMode() {
	const alvo: ThemeMode = theme.mode === 'dark' ? 'light' : 'dark';
	if (theme.id === CUSTOM_ID) return setCustomTheme(alvo, theme.customAccent);
	const ultimo = ler(alvo === 'light' ? KEY_LAST_LIGHT : KEY_LAST_DARK);
	const padrao = alvo === 'light' ? DEFAULT_LIGHT_ID : DEFAULT_DARK_ID;
	setTheme(PALETTES.some((p) => p.id === ultimo && p.mode === alvo) ? (ultimo as string) : padrao);
}

export function initTheme() {
	if (!browser) return;
	const salvo = ler(KEY_THEME);
	if (salvo === CUSTOM_ID) {
		try {
			const c = JSON.parse(ler(KEY_CUSTOM) || 'null');
			if (c?.accent) return setCustomTheme(c.mode, c.accent);
		} catch {
			// cai na paleta padrão
		}
	}
	setTheme(PALETTES.some((p) => p.id === salvo) ? (salvo as string) : DEFAULT_LIGHT_ID);
}

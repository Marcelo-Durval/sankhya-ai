// Pequenos utilitários de cor usados para gerar temas personalizados a
// partir de uma única cor de destaque escolhida pelo usuário.

export function hexToRgb(hex: string): [number, number, number] {
	const h = String(hex).replace('#', '').trim();
	const full =
		h.length === 3
			? h
					.split('')
					.map((c) => c + c)
					.join('')
			: h.padEnd(6, '0');
	const num = parseInt(full, 16) || 0;
	return [(num >> 16) & 255, (num >> 8) & 255, num & 255];
}

export function rgbToHex([r, g, b]: number[]): string {
	return (
		'#' +
		[r, g, b]
			.map((v) =>
				Math.max(0, Math.min(255, Math.round(v)))
					.toString(16)
					.padStart(2, '0')
			)
			.join('')
	);
}

// Mistura hexA com hexB; t=0 retorna hexA, t=1 retorna hexB.
export function mix(hexA: string, hexB: string, t: number): string {
	const a = hexToRgb(hexA);
	const b = hexToRgb(hexB);
	return rgbToHex(a.map((v, i) => v + (b[i] - v) * t));
}

export function luminance(hex: string): number {
	const [r, g, b] = hexToRgb(hex).map((v) => {
		const s = v / 255;
		return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
	});
	return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

// Deriva a família completa de variáveis "accent-*" a partir de uma única
// cor hex, garantindo contraste de texto ("ink") legível em cima dela.
export function buildAccentFamily(hex: string) {
	const safe = /^#[0-9a-fA-F]{3,6}$/.test(hex) ? hex : '#e0a458';
	const rgb = hexToRgb(safe);
	const isLight = luminance(safe) > 0.42;
	return {
		accent: safe,
		accentHover: mix(safe, '#ffffff', 0.15),
		accentSoft: `rgba(${rgb.join(', ')}, 0.15)`,
		accentInk: isLight ? mix(safe, '#000000', 0.82) : mix(safe, '#ffffff', 0.92),
		accentDim: mix(safe, '#8a8272', 0.35),
		accentRgb: rgb.join(', ')
	};
}

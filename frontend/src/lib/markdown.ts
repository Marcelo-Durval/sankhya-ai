/**
 * Markdown mínimo e SEGURO para as respostas da IA: escapa todo o HTML primeiro e só depois aplica
 * negrito, itálico, código, títulos, listas, tabelas e parágrafos. Nada de HTML vindo do texto.
 */
function esc(s: string): string {
	return s
		.replace(/&/g, '&amp;')
		.replace(/</g, '&lt;')
		.replace(/>/g, '&gt;')
		.replace(/"/g, '&quot;');
}

function inline(s: string): string {
	return esc(s)
		.replace(/`([^`]+)`/g, '<code>$1</code>')
		.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
		.replace(/(^|[^*])\*([^*\s][^*]*)\*/g, '$1<em>$2</em>');
}

const celulas = (l: string) =>
	l
		.trim()
		.replace(/^\||\|$/g, '')
		.split('|')
		.map((c) => c.trim());

export function markdown(texto: string): string {
	const linhas = texto.replace(/\r/g, '').split('\n');
	const out: string[] = [];
	let i = 0;
	while (i < linhas.length) {
		const l = linhas[i];
		if (/^```/.test(l)) {
			const bloco: string[] = [];
			i++;
			while (i < linhas.length && !/^```/.test(linhas[i])) bloco.push(linhas[i++]);
			i++;
			out.push(`<pre><code>${esc(bloco.join('\n'))}</code></pre>`);
			continue;
		}
		if (
			/^\s*\|.*\|\s*$/.test(l) &&
			i + 1 < linhas.length &&
			/^\s*\|?\s*:?-{2,}/.test(linhas[i + 1])
		) {
			const cab = celulas(l);
			i += 2;
			const corpo: string[][] = [];
			while (i < linhas.length && /^\s*\|.*\|\s*$/.test(linhas[i]))
				corpo.push(celulas(linhas[i++]));
			out.push(
				'<div class="md-tabela"><table><thead><tr>' +
					cab.map((c) => `<th>${inline(c)}</th>`).join('') +
					'</tr></thead><tbody>' +
					corpo
						.map((r) => '<tr>' + r.map((c) => `<td>${inline(c)}</td>`).join('') + '</tr>')
						.join('') +
					'</tbody></table></div>'
			);
			continue;
		}
		const h = l.match(/^(#{1,4})\s+(.*)$/);
		if (h) {
			out.push(`<p class="md-titulo">${inline(h[2])}</p>`);
			i++;
			continue;
		}
		if (/^\s*([-*•]|\d+[.)])\s+/.test(l)) {
			const ordenada = /^\s*\d+[.)]/.test(l);
			const itens: string[] = [];
			while (i < linhas.length && /^\s*([-*•]|\d+[.)])\s+/.test(linhas[i])) {
				itens.push(`<li>${inline(linhas[i].replace(/^\s*([-*•]|\d+[.)])\s+/, ''))}</li>`);
				i++;
			}
			out.push(ordenada ? `<ol>${itens.join('')}</ol>` : `<ul>${itens.join('')}</ul>`);
			continue;
		}
		if (!l.trim()) {
			i++;
			continue;
		}
		const par: string[] = [];
		while (
			i < linhas.length &&
			linhas[i].trim() &&
			!/^```|^#{1,4}\s|^\s*([-*•]|\d+[.)])\s+|^\s*\|.*\|\s*$/.test(linhas[i])
		)
			par.push(inline(linhas[i++]));
		out.push(`<p>${par.join('<br />')}</p>`);
	}
	return out.join('');
}

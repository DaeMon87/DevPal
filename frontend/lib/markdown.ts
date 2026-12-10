// A small Markdown parser for project notes. It returns a tree that the Markdown component renders
// as React elements, so note text is never inserted as HTML.
//
// Supported: headings, paragraphs, bold, italic, strikethrough, inline code, fenced code blocks,
// links, block quotes, horizontal rules, bullet / numbered / nested lists and `- [ ]` task items.
// Not supported yet: tables, images, raw HTML (shown as plain text).

export type Inline =
    | {t: "text"; text: string}
    | {t: "code"; text: string}
    | {t: "strong" | "em" | "del"; children: Inline[]}
    | {t: "link"; href: string; children: Inline[]};

export interface ListItem {inlines: Inline[]; checked?: boolean; children: List[]}
export interface List {ordered: boolean; items: ListItem[]}

export type Block =
    | {t: "heading"; level: number; inlines: Inline[]}
    | {t: "paragraph"; inlines: Inline[]}
    | {t: "code"; lang: string; text: string}
    | {t: "quote"; blocks: Block[]}
    | {t: "list"; list: List}
    | {t: "hr"};

// Only these link targets are rendered as links; anything else (javascript:, data:, ...) stays plain text.
export function safeHref(url: string): string | null {
    const u = url.trim();
    if (/^(https?:\/\/|mailto:)/i.test(u) || /^[/#]/.test(u)) return u;
    return null;
}

export function parseInline(src: string): Inline[] {
    const out: Inline[] = [];
    let text = "";
    const flush = () => { if (text) { out.push({t: "text", text}); text = ""; } };
    let i = 0;
    while (i < src.length) {
        const rest = src.slice(i);
        let m: RegExpMatchArray | null;
        if (rest[0] === "\\" && /^\\[\\`*_~[\]()#>!-]/.test(rest)) {
            text += rest[1];
            i += 2;
        } else if ((m = rest.match(/^(`+)([\s\S]*?[^`])\1(?!`)/))) {
            flush();
            out.push({t: "code", text: m[2].trim()});
            i += m[0].length;
        } else if ((m = rest.match(/^\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)/)) && safeHref(m[2])) {
            flush();
            out.push({t: "link", href: safeHref(m[2])!, children: parseInline(m[1])});
            i += m[0].length;
        } else if ((m = rest.match(/^(\*\*|__)(?=\S)([\s\S]*?\S)\1/))) {
            flush();
            out.push({t: "strong", children: parseInline(m[2])});
            i += m[0].length;
        } else if ((m = rest.match(/^~~(?=\S)([\s\S]*?\S)~~/))) {
            flush();
            out.push({t: "del", children: parseInline(m[1])});
            i += m[0].length;
        } else if ((m = rest.match(/^\*(?=[^\s*])([\s\S]*?[^\s*])\*/)) || (/^[^\w]?$/.test(src[i - 1] ?? "") && (m = rest.match(/^_(?=[^\s_])([\s\S]*?[^\s_])_(?!\w)/)))) {
            flush();
            out.push({t: "em", children: parseInline(m[1])});
            i += m[0].length;
        } else {
            text += rest[0];
            i++;
        }
    }
    flush();
    return out;
}

const FENCE = /^ {0,3}(`{3,}|~{3,})\s*([^\s`]*)/;
const HEADING = /^ {0,3}(#{1,6})\s+(.*?)(?:\s+#+)?\s*$/;
const HR = /^ {0,3}([-*_])(?:\s*\1){2,}\s*$/;
const ITEM = /^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$/;
const QUOTE = /^ {0,3}>\s?(.*)$/;

const startsBlock = (line: string) => FENCE.test(line) || HEADING.test(line) || HR.test(line) || QUOTE.test(line) || ITEM.test(line);

interface FlatItem {indent: number; ordered: boolean; text: string}

function buildList(items: FlatItem[], pos: {i: number}, indent: number): List {
    const list: List = {ordered: items[pos.i].ordered, items: []};
    while (pos.i < items.length && items[pos.i].indent >= indent) {
        const it = items[pos.i];
        if (it.indent > indent && list.items.length) {
            list.items[list.items.length - 1].children.push(buildList(items, pos, it.indent));
            continue;
        }
        pos.i++;
        const task = it.text.match(/^\[([ xX])\]\s+(.*)$/);
        list.items.push({
            inlines: parseInline(task ? task[2] : it.text),
            checked: task ? task[1] !== " " : undefined,
            children: [],
        });
    }
    return list;
}

export function parseMarkdown(src: string): Block[] {
    const lines = src.replace(/\r\n?/g, "\n").split("\n");
    const blocks: Block[] = [];
    let i = 0;
    while (i < lines.length) {
        const line = lines[i];
        let m: RegExpMatchArray | null;
        if (!line.trim()) { i++; continue; }

        if ((m = line.match(FENCE))) {
            const marker = m[1];
            const body: string[] = [];
            i++;
            while (i < lines.length && !new RegExp(`^ {0,3}${marker[0]}{${marker.length},}\\s*$`).test(lines[i])) body.push(lines[i++]);
            i++; // closing fence (an unclosed fence runs to the end of the text)
            blocks.push({t: "code", lang: m[2], text: body.join("\n")});
        } else if ((m = line.match(HEADING))) {
            blocks.push({t: "heading", level: m[1].length, inlines: parseInline(m[2])});
            i++;
        } else if (HR.test(line)) {
            blocks.push({t: "hr"});
            i++;
        } else if (QUOTE.test(line)) {
            const inner: string[] = [];
            while (i < lines.length && (m = lines[i].match(QUOTE))) { inner.push(m[1]); i++; }
            blocks.push({t: "quote", blocks: parseMarkdown(inner.join("\n"))});
        } else if (ITEM.test(line)) {
            const flat: FlatItem[] = [];
            while (i < lines.length) {
                const l = lines[i];
                const im = l.match(ITEM);
                if (im && !HR.test(l)) {
                    // A bullet and a numbered item at the top level are separate lists.
                    if (flat.length && im[1].length <= flat[0].indent && /\d/.test(im[2]) !== flat[0].ordered) break;
                    flat.push({indent: im[1].replace(/\t/g, "    ").length, ordered: /\d/.test(im[2]), text: im[3]});
                } else if (l.trim() && /^\s/.test(l) && flat.length) {
                    flat[flat.length - 1].text += " " + l.trim(); // wrapped continuation of the previous item
                } else if (!l.trim() && i + 1 < lines.length && ITEM.test(lines[i + 1])) {
                    // a blank line between items keeps the same list
                } else break;
                i++;
            }
            blocks.push({t: "list", list: buildList(flat, {i: 0}, Math.min(...flat.map(f => f.indent)))});
        } else {
            const para = [line.trim()];
            i++;
            while (i < lines.length && lines[i].trim() && !startsBlock(lines[i])) para.push(lines[i++].trim());
            blocks.push({t: "paragraph", inlines: parseInline(para.join(" "))});
        }
    }
    return blocks;
}

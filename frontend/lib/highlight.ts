import hljs from "highlight.js/lib/core";
import type {LanguageFn} from "highlight.js";

// Each language is its own chunk, fetched the first time a file of that type is opened.
type Loader = () => Promise<{default: LanguageFn}>;
const LOADERS: {[language: string]: Loader} = {
    accesslog: () => import("highlight.js/lib/languages/accesslog"),
    bash: () => import("highlight.js/lib/languages/bash"),
    c: () => import("highlight.js/lib/languages/c"),
    cpp: () => import("highlight.js/lib/languages/cpp"),
    csharp: () => import("highlight.js/lib/languages/csharp"),
    css: () => import("highlight.js/lib/languages/css"),
    dockerfile: () => import("highlight.js/lib/languages/dockerfile"),
    dos: () => import("highlight.js/lib/languages/dos"),
    go: () => import("highlight.js/lib/languages/go"),
    java: () => import("highlight.js/lib/languages/java"),
    javascript: () => import("highlight.js/lib/languages/javascript"),
    json: () => import("highlight.js/lib/languages/json"),
    makefile: () => import("highlight.js/lib/languages/makefile"),
    markdown: () => import("highlight.js/lib/languages/markdown"),
    php: () => import("highlight.js/lib/languages/php"),
    powershell: () => import("highlight.js/lib/languages/powershell"),
    properties: () => import("highlight.js/lib/languages/properties"),
    python: () => import("highlight.js/lib/languages/python"),
    scss: () => import("highlight.js/lib/languages/scss"),
    sql: () => import("highlight.js/lib/languages/sql"),
    typescript: () => import("highlight.js/lib/languages/typescript"),
    xml: () => import("highlight.js/lib/languages/xml"),
    yaml: () => import("highlight.js/lib/languages/yaml"),
};

export const LANGUAGE_LABELS: {[language: string]: string} = {
    accesslog: "Access log", bash: "Shell", c: "C", cpp: "C++", csharp: "C#", css: "CSS", dockerfile: "Dockerfile",
    dos: "Batch", go: "Go", java: "Java", javascript: "JavaScript", json: "JSON", makefile: "Makefile",
    markdown: "Markdown", php: "PHP", powershell: "PowerShell", properties: "Properties", python: "Python",
    scss: "SCSS", sql: "SQL", typescript: "TypeScript", xml: "XML/HTML", yaml: "YAML",
};

const BY_EXTENSION: {[ext: string]: string} = {
    go: "go",
    ts: "typescript", tsx: "typescript", mts: "typescript", cts: "typescript",
    js: "javascript", jsx: "javascript", mjs: "javascript", cjs: "javascript",
    json: "json", jsonc: "json",
    yml: "yaml", yaml: "yaml",
    md: "markdown", markdown: "markdown",
    scss: "scss", css: "css",
    sh: "bash", bash: "bash", zsh: "bash",
    sql: "sql",
    py: "python", pyw: "python",
    php: "php",
    java: "java",
    xml: "xml", xsd: "xml", xsl: "xml", xslt: "xml", csproj: "xml", vbproj: "xml", fsproj: "xml",
    props: "xml", targets: "xml", config: "xml", svg: "xml", plist: "xml", html: "xml", htm: "xml", xhtml: "xml",
    c: "c",
    cpp: "cpp", cc: "cpp", cxx: "cpp", hpp: "cpp", hh: "cpp", hxx: "cpp", h: "cpp", ino: "cpp",
    cs: "csharp", csx: "csharp",
    properties: "properties",
    bat: "dos", cmd: "dos",
    ps1: "powershell", psm1: "powershell", psd1: "powershell",
};

// Whole-file names, lower-case.
const BY_FILENAME: {[name: string]: string} = {
    makefile: "makefile", gnumakefile: "makefile",
    dockerfile: "dockerfile",
    ".bashrc": "bash", ".bash_profile": "bash", ".bash_login": "bash", ".bash_aliases": "bash", ".profile": "bash",
};

const BY_INTERPRETER: {[name: string]: string} = {
    bash: "bash", sh: "bash", zsh: "bash", dash: "bash", ksh: "bash",
    python: "python", python2: "python", python3: "python",
    node: "javascript", nodejs: "javascript",
    php: "php",
    pwsh: "powershell", powershell: "powershell",
};

function interpreter(firstLine: string): string | null {
    if (!firstLine.startsWith("#!")) return null;
    const words = firstLine.slice(2).trim().split(/\s+/).filter(w => !w.startsWith("-"));
    if (words.length === 0) return null;
    const first = words[0].split("/").pop() ?? "";
    const name = first === "env" ? (words[1] ?? "").split("/").pop() ?? "" : first;
    return BY_INTERPRETER[name.replace(/[0-9.]+$/, "")] ?? BY_INTERPRETER[name] ?? null;
}

// Picks a language from the file name, then its extension, then a #! line.
// There is deliberately no content-based guessing: it is slow and often wrong.
// highlight.js has no generic "log" grammar, so .log files stay plain unless the
// name says it is a web-server access log.
export function languageFor(path: string, firstLine = ""): string | null {
    const name = (path.split("/").pop() ?? "").toLowerCase();
    if (BY_FILENAME[name]) return BY_FILENAME[name];
    if (name.endsWith(".dockerfile")) return "dockerfile";
    if (/^access([._-].*)?\.log$|^access_log$/.test(name)) return "accesslog";
    const dot = name.lastIndexOf(".");
    if (dot > 0 && BY_EXTENSION[name.slice(dot + 1)]) return BY_EXTENSION[name.slice(dot + 1)];
    if (dot < 0 || dot === 0) return interpreter(firstLine);
    return null;
}

// Above these sizes highlighting is skipped so the page stays responsive.
export const HIGHLIGHT_LIMITS = {maxChars: 200 * 1024, maxLines: 5000};
export const withinLimits = (chars: number, lines: number) => chars <= HIGHLIGHT_LIMITS.maxChars && lines <= HIGHLIGHT_LIMITS.maxLines;

const registered = new Set<string>();

// Returns HTML for the code with token <span>s, or null if the language is unknown or fails to load.
// highlight.js escapes the source text, so the result is safe to insert as HTML.
export async function highlight(code: string, language: string): Promise<string | null> {
    const load = LOADERS[language];
    if (!load) return null;
    try {
        if (!registered.has(language)) {
            hljs.registerLanguage(language, (await load()).default);
            registered.add(language);
        }
        return hljs.highlight(code, {language, ignoreIllegals: true}).value;
    } catch {
        return null;
    }
}

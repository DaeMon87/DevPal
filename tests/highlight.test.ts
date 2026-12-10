// Run with `npm test`. Bundled by esbuild and run with node's built-in test runner.
import test from "node:test";
import assert from "node:assert/strict";
import {highlight, HIGHLIGHT_LIMITS, languageFor, withinLimits} from "../frontend/lib/highlight";

const text = (html: string) =>
    html.replace(/<[^>]+>/g, "").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&#x27;/g, "'").replace(/&amp;/g, "&");

test("maps the requested file types to languages", () => {
    const cases: {[file: string]: string} = {
        "main.go": "go", "a/b/app.ts": "typescript", "App.tsx": "typescript", "package.json": "json",
        "ci.yml": "yaml", "ci.yaml": "yaml", "README.md": "markdown", "style.scss": "scss", "site.css": "css",
        "run.sh": "bash", "run.bash": "bash", "q.sql": "sql", "x.py": "python", "index.php": "php", "A.java": "java",
        "pom.xml": "xml", "page.html": "xml", "lib.c": "c", "lib.cpp": "cpp", "lib.hpp": "cpp", "defs.h": "cpp",
        "Program.cs": "csharp", "app.properties": "properties", "build.bat": "dos", "build.cmd": "dos",
        "tool.ps1": "powershell", "mod.psm1": "powershell", "Makefile": "makefile", "Dockerfile": "dockerfile",
        "service.dockerfile": "dockerfile", ".bashrc": "bash", "app.js": "javascript",
    };
    for (const [file, lang] of Object.entries(cases)) assert.equal(languageFor(file), lang, file);
});

test("names are matched case-insensitively and only by their last segment", () => {
    assert.equal(languageFor("src/MAIN.GO"), "go");
    assert.equal(languageFor("go.d/readme"), null);
    assert.equal(languageFor("archive.tar.gz"), null);
});

test(".log files are plain unless they are web-server access logs", () => {
    assert.equal(languageFor("app.log"), null);
    assert.equal(languageFor("debug.log"), null);
    assert.equal(languageFor("access.log"), "accesslog");
    assert.equal(languageFor("logs/access_log"), "accesslog");
    assert.equal(languageFor("access.2024-01-01.log"), "accesslog");
});

test("a #! line identifies extensionless scripts, but never overrides an extension", () => {
    assert.equal(languageFor("deploy", "#!/bin/bash"), "bash");
    assert.equal(languageFor("deploy", "#!/usr/bin/env python3"), "python");
    assert.equal(languageFor("deploy", "#!/usr/bin/env -S node --flag"), "javascript");
    assert.equal(languageFor("deploy", "#!/usr/bin/pwsh"), "powershell");
    assert.equal(languageFor("deploy", "just some text"), null);
    assert.equal(languageFor("notes.txt", "#!/bin/bash"), null);
    assert.equal(languageFor("tool.py", "#!/bin/bash"), "python");
});

test("every language loads and colours something", async () => {
    const samples: {[lang: string]: string} = {
        go: 'package main\nfunc main() { println("hi") }\n',
        typescript: "const x: number = 1;\n", javascript: "const x = () => 1;\n", json: '{"a": [1, true]}\n',
        yaml: "key: value\nlist:\n  - 1\n", markdown: "# Title\n\n*text*\n", scss: "$a: 1;\n.b { color: $a; }\n",
        css: ".a { color: red; }\n", bash: 'echo "hi" | grep h\n', sql: "SELECT a FROM t WHERE b = 1;\n",
        python: "def f(x):\n    return x + 1\n", php: "<?php echo 'hi'; ?>\n", java: "class A { int b = 1; }\n",
        xml: '<a b="c"><d/></a>\n', c: "int main(void) { return 0; }\n", cpp: "class A { public: int b; };\n",
        csharp: "class A { static void Main() {} }\n", properties: "a.b=c\n# note\n", dos: "@echo off\nset A=1\n",
        powershell: 'Get-ChildItem | Where-Object { $_.Length -gt 1 }\n', makefile: "all: build\n\t$(CC) -o a a.c\n",
        dockerfile: "FROM alpine\nRUN echo hi\n", accesslog: '127.0.0.1 - - [10/Oct/2000:13:55:36 -0700] "GET / HTTP/1.0" 200 2326\n',
    };
    for (const [lang, code] of Object.entries(samples)) {
        const html = await highlight(code, lang);
        assert.ok(html && html.includes("hljs-"), `${lang} produced no tokens`);
        assert.equal(text(html), code, `${lang} changed the text`);
    }
});

test("source text is escaped, never treated as markup", async () => {
    const code = 'const s = "<script>alert(1)</script><img src=x onerror=alert(2)>";\n';
    const html = await highlight(code, "typescript");
    assert.ok(html);
    assert.ok(!/<script|<img/i.test(html), "raw tag leaked into the output");
    assert.equal(text(html), code);
    const xml = await highlight('<a href="x"><script>alert(1)</script></a>\n', "xml");
    assert.ok(xml && !xml.includes("<script>"), "xml tag text must be inside spans, escaped");
});

test("an unknown language gives null, not an error", async () => {
    assert.equal(await highlight("x", "klingon"), null);
});

test("size limits", () => {
    assert.ok(withinLimits(1000, 50));
    assert.ok(!withinLimits(HIGHLIGHT_LIMITS.maxChars + 1, 10));
    assert.ok(!withinLimits(1000, HIGHLIGHT_LIMITS.maxLines + 1));
});

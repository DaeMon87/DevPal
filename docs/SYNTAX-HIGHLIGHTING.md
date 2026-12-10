# Syntax highlighting for the file viewer: plan

Status: implemented with highlight.js (core build, languages loaded on demand).

- Code: `frontend/lib/highlight.ts` (language mapping, lazy loading, limits), used by `FilePane` in `frontend/pages/ProjectBrowse.tsx`. Theme: the `.hljs-*` rules at the end of `frontend/devpal.scss`.
- Build: `esbuild.js` uses code splitting; `views/index.tmpl` loads the app as `<script type="module">`.
- Tests: `npm test` (`tests/highlight.test.ts`).
- Differences from the plan below: no Web Worker (files over 200 KB or 5,000 lines are shown plain, below that highlighting runs on the main thread); JavaScript was added because TypeScript projects contain it; `.log` files are plain because highlight.js has no generic log grammar (only `access.log`-style names get the web access-log grammar).

The sections below are the original plan.

## What the viewer looks like today

- The server returns the file as text (`GET /api/projects/:id/blob`), at most 1 MiB, with `lines`, `size`, `binary` and `truncated`.
- `FilePane` renders two `<pre>` elements side by side: a line-number gutter and the code. Two elements keep a 30,000-line file cheap, and the gutter is excluded from text selection.
- The frontend is one esbuild bundle (`public/assets/Application.js`, about 320 KB), loaded with a plain `<script>` tag.

Highlighting has to fit this layout: keep one block of text for selection and copy, keep line numbers aligned, and keep the bundle small.

## Options

| Library | Size (approx.) | Accuracy | Notes |
| --- | --- | --- | --- |
| highlight.js | core 25 KB + 1 to 5 KB per language | Good. Regex based, can guess the language | Simplest. Core plus only the languages we register. |
| Prism | core 10 KB + 1 to 3 KB per language | Good, slightly less than highlight.js on edge cases | No language guessing. Plugin ecosystem is stale. |
| Shiki | 100 KB+ engine, 10 to 200 KB per grammar | Best. Uses the same grammars as VS Code | Async, heavier, needs a lazy-loading setup. Output is HTML with inline colours. |
| CodeMirror 6 (read-only) | 150 KB+ | Very good, incremental parser | Brings search, folding and a real editor model. Replaces our `<pre>` layout. Worth it only if the viewer becomes an editor. |
| Monaco | several MB | Excellent | Far too heavy for a read-only viewer. |

## Recommendation

Use **highlight.js** (core build), registering languages on demand.

- It is the smallest option that gives good output, has built-in themes we can restyle with our colour variables, and works on a string, which is all the API returns.
- If we later want VS Code level accuracy, Shiki can replace it behind the same `highlight(text, language)` function without touching the rest of the page.

## Design

1. **One function.** `frontend/lib/highlight.ts` exports `highlight(text: string, language: string | null): Promise<string>` returning HTML for the `<code>` element. The viewer calls it and falls back to plain text on any failure or while it loads.
2. **Choose the language** in this order, first match wins:
   1. exact file name (`Makefile`, `Dockerfile`, `go.mod`, `.gitignore`, `.dockerignore`)
   2. extension (`.go`, `.ts`, `.tsx`, `.json`, `.yaml`, `.md`, `.scss`, `.sh`, `.sql`, `.py`, `.php`, `.java`, `.xml`, `.html`, `.css`)
   3. shebang line (`#!/usr/bin/env python`)
   4. otherwise plain text. Do not use auto-detection on large files; it is slow and often wrong.
3. **Load languages lazily.** Switch esbuild to `splitting: true, format: "esm"` and change the template to `<script type="module">`, so each language is a separate chunk fetched with `import()` the first time a file of that type is opened. The main bundle grows by the core only.
4. **Keep the two-column layout.** highlight.js wraps tokens in `<span class="hljs-…">` and does not change line breaks, so the existing gutter stays aligned. Render with `dangerouslySetInnerHTML` only on highlight.js output. It escapes the source text itself, but add a test that `<script>` in a file is shown literally.
5. **Limits.** Skip highlighting above 200 KB or 5,000 lines (show a note "Highlighting turned off for large files"). For files in between, highlight in a Web Worker so the page does not freeze.
6. **Theme.** One small stylesheet, `frontend/highlight.scss`, mapping `.hljs-keyword`, `.hljs-string`, `.hljs-comment`, `.hljs-number`, `.hljs-title` and so on to the existing hologram variables (`--cyan`, `--amber`, `--green`, `--text-muted`). No external theme CSS.
7. **Accessibility and selection.** The text content must stay identical to the file, so copy and select behave the same. Colours must keep a 4.5:1 contrast ratio against `--bg-panel`.

## Work breakdown

1. Switch the build to code splitting and verify the app still loads (half a day, riskiest step, do first).
2. Add `highlight.ts` with highlight.js core, three languages (go, typescript, json) and the file-to-language mapping; wire it into `FilePane`.
3. Add the theme and the large-file fallback.
4. Add the remaining languages and the Web Worker path.
5. Tests: language mapping (unit), HTML escaping (unit), and a browser check that line numbers stay aligned.

## Open questions

- Which languages matter most? The list above is a guess from the repositories in `/ThisRMyStuffs`.
- Markdown files: show highlighted source (default) or rendered preview? A rendered preview needs a sanitising Markdown renderer and is a separate task.
- Do we want a "wrap long lines" toggle? Easy to add, independent of highlighting.

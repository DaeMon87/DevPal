// Run with `npm test`.
import test from "node:test";
import assert from "node:assert/strict";
import {parseInline, parseMarkdown, safeHref} from "../frontend/lib/markdown";

test("parses headings, paragraphs and rules", () => {
    const b = parseMarkdown("# Title\n\nline one\nline two\n\n---\n\n### Sub ###");
    assert.deepEqual(b.map(x => x.t), ["heading", "paragraph", "hr", "heading"]);
    assert.equal((b[0] as any).level, 1);
    assert.equal((b[3] as any).level, 3);
    assert.deepEqual((b[1] as any).inlines, [{t: "text", text: "line one line two"}]);
});

test("fenced code keeps its content verbatim, even unclosed", () => {
    const b = parseMarkdown("```go\nfunc main() {}\n\n# not a heading\n```\nafter");
    assert.deepEqual(b[0], {t: "code", lang: "go", text: "func main() {}\n\n# not a heading"});
    assert.equal(b[1].t, "paragraph");
    assert.equal((parseMarkdown("```\nopen") [0] as any).text, "open");
});

test("parses inline styles", () => {
    const i = parseInline("a **bold** and *it* and `co*de*` and ~~gone~~");
    assert.deepEqual(i.map(x => x.t), ["text", "strong", "text", "em", "text", "code", "text", "del"]);
    assert.equal((i[5] as any).text, "co*de*");
    assert.deepEqual(parseInline("snake_case_name"), [{t: "text", text: "snake_case_name"}]);
    assert.deepEqual(parseInline("\\*not em\\*"), [{t: "text", text: "*not em*"}]);
});

test("only safe link targets become links", () => {
    assert.equal(safeHref("https://example.com/a"), "https://example.com/a");
    assert.equal(safeHref("/projects/1"), "/projects/1");
    assert.equal(safeHref("javascript:alert(1)"), null);
    assert.equal(safeHref("  JaVaScRiPt:alert(1)"), null);
    assert.equal(safeHref("data:text/html,x"), null);
    assert.deepEqual(parseInline("[x](javascript:alert(1))").map(n => n.t), ["text"]);
    assert.equal(parseInline("[ok](https://e.com)")[0].t, "link");
});

test("raw HTML stays text", () => {
    assert.deepEqual(parseInline("<script>x</script>"), [{t: "text", text: "<script>x</script>"}]);
});

test("parses nested, numbered and task lists", () => {
    const [b] = parseMarkdown("- a\n  - a1\n  - a2\n- [x] done\n- [ ] todo\n\n1. one\n2. two");
    assert.equal(b.t, "list");
    const l = (b as any).list;
    assert.equal(l.ordered, false);
    assert.equal(l.items.length, 3);
    assert.equal(l.items[0].children[0].items.length, 2);
    assert.equal(l.items[1].checked, true);
    assert.equal(l.items[2].checked, false);
    const all = parseMarkdown("- a\n\n1. one\n2. two");
    assert.equal((all[1] as any).list.ordered, true);
});

test("a list that starts indented keeps every item", () => {
    const [b] = parseMarkdown("  - a\n- b");
    assert.equal((b as any).list.items.length, 2);
});

test("parses block quotes", () => {
    const [b] = parseMarkdown("> quoted\n> - item");
    assert.equal(b.t, "quote");
    assert.deepEqual((b as any).blocks.map((x: any) => x.t), ["paragraph", "list"]);
});

test("empty input gives no blocks", () => {
    assert.deepEqual(parseMarkdown(""), []);
    assert.deepEqual(parseMarkdown("\n\n  \n"), []);
});

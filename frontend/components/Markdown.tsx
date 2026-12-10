import * as React from "react";
import {parseMarkdown} from "../lib/markdown";
import type {Block, Inline, List} from "../lib/markdown";

function Inlines({items}: {items: Inline[]}) {
    return <>{items.map((n, i) => {
        switch (n.t) {
            case "text": return <React.Fragment key={i}>{n.text}</React.Fragment>;
            case "code": return <code key={i}>{n.text}</code>;
            case "strong": return <strong key={i}><Inlines items={n.children}/></strong>;
            case "em": return <em key={i}><Inlines items={n.children}/></em>;
            case "del": return <del key={i}><Inlines items={n.children}/></del>;
            case "link": return <a key={i} href={n.href} target="_blank" rel="noopener noreferrer"><Inlines items={n.children}/></a>;
        }
    })}</>;
}

function ListView({list}: {list: List}) {
    const Tag = list.ordered ? "ol" : "ul";
    return (
        <Tag>
            {list.items.map((it, i) => (
                <li key={i} className={it.checked === undefined ? undefined : "md-task"}>
                    {it.checked !== undefined && <input type="checkbox" checked={it.checked} readOnly disabled aria-label={it.checked ? "done" : "not done"}/>}
                    <Inlines items={it.inlines}/>
                    {it.children.map((c, j) => <ListView key={j} list={c}/>)}
                </li>
            ))}
        </Tag>
    );
}

function Blocks({blocks}: {blocks: Block[]}) {
    return <>{blocks.map((b, i) => {
        switch (b.t) {
            case "heading": {
                const H = `h${b.level}` as "h1";
                return <H key={i}><Inlines items={b.inlines}/></H>;
            }
            case "paragraph": return <p key={i}><Inlines items={b.inlines}/></p>;
            case "code": return <pre key={i} data-lang={b.lang || undefined}><code>{b.text}</code></pre>;
            case "quote": return <blockquote key={i}><Blocks blocks={b.blocks}/></blockquote>;
            case "list": return <ListView key={i} list={b.list}/>;
            case "hr": return <hr key={i}/>;
        }
    })}</>;
}

// Renders Markdown text as React elements. Nothing is inserted as raw HTML.
export default function Markdown({source}: {source: string}) {
    const blocks = React.useMemo(() => parseMarkdown(source), [source]);
    return <div className="markdown"><Blocks blocks={blocks}/></div>;
}

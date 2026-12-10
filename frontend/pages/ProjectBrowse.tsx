import * as React from "react";
import {useCallback, useEffect, useRef, useState} from "react";
import {Link, useParams, useSearchParams} from "react-router-dom";
import {api} from "../lib/api";
import RefSelect from "../components/RefSelect";
import {entryIcon, formatSize} from "../components/FileIcons";
import type {Project} from "../components/ProjectInfo";
import {highlight, languageFor, LANGUAGE_LABELS, withinLimits} from "../lib/highlight";

interface Entry { name: string; path: string; type: string; size?: number; }
interface Blob { path: string; size: number; binary: boolean; truncated: boolean; content: string; lines: number; }

const ancestors = (file: string) => {
    const parts = file.split("/").slice(0, -1);
    return parts.map((_, i) => parts.slice(0, i + 1).join("/"));
};

// Left pane: expandable directory tree. Directories are fetched when first opened.
function TreePane(props: {projectId: string; gitRef: string; selected: string; rootName: string; onSelect: (path: string) => void}) {
    const {projectId, gitRef, selected} = props;
    const [children, setChildren] = useState<{[dir: string]: Entry[] | "error"}>({});
    const [open, setOpen] = useState<string[]>([""]);
    const requested = useRef<Set<string>>(new Set());

    const load = useCallback((dir: string) => {
        if (requested.current.has(dir)) return;
        requested.current.add(dir);
        const q = new URLSearchParams({ref: gitRef, path: dir});
        api(`/api/projects/${projectId}/tree?${q}`, "GET")
            .then(d => setChildren(prev => ({...prev, [dir]: d.entries ?? []})))
            .catch(() => setChildren(prev => ({...prev, [dir]: "error"})));
    }, [projectId, gitRef]);

    // A different ref is a different tree.
    useEffect(() => {
        requested.current = new Set();
        setChildren({});
        setOpen([""]);
        load("");
    }, [projectId, gitRef, load]);

    // Make sure the selected file is visible.
    useEffect(() => {
        const dirs = ancestors(selected);
        dirs.forEach(load);
        setOpen(prev => Array.from(new Set([...prev, ...dirs])));
    }, [selected, gitRef, load]);

    const toggle = (dir: string) => {
        if (open.includes(dir)) { setOpen(prev => prev.filter(d => d !== dir)); return; }
        setOpen(prev => [...prev, dir]);
        load(dir);
    };

    const level = (dir: string, depth: number): React.ReactNode => {
        const list = children[dir];
        if (list === undefined) return <div className="tree-note" style={{paddingLeft: depth * 14 + 8}}>Loading…</div>;
        if (list === "error") return <div className="tree-note error" style={{paddingLeft: depth * 14 + 8}}>Could not load</div>;
        if (list.length === 0) return <div className="tree-note" style={{paddingLeft: depth * 14 + 8}}>Empty</div>;
        return list.map(e => {
            const isDir = e.type === "dir";
            const expanded = isDir && open.includes(e.path);
            return (
                <React.Fragment key={e.path}>
                    <div role="treeitem" tabIndex={0} aria-expanded={isDir ? expanded : undefined}
                         aria-selected={e.path === selected}
                         className={"tree-item" + (e.path === selected ? " selected" : "")}
                         style={{paddingLeft: depth * 14 + 8}}
                         onClick={() => isDir ? toggle(e.path) : e.type !== "submodule" && props.onSelect(e.path)}
                         onKeyDown={ev => {
                             if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); isDir ? toggle(e.path) : e.type !== "submodule" && props.onSelect(e.path); }
                             if (ev.key === "ArrowRight" && isDir && !expanded) toggle(e.path);
                             if (ev.key === "ArrowLeft" && isDir && expanded) toggle(e.path);
                         }}>
                        <span className="tree-chevron" aria-hidden="true">{isDir ? (expanded ? "▾" : "▸") : ""}</span>
                        {entryIcon(e.type)}
                        <span className="tree-name">{e.name}</span>
                    </div>
                    {expanded && <div role="group">{level(e.path, depth + 1)}</div>}
                </React.Fragment>
            );
        });
    };

    return (
        <div className="tree-pane" role="tree" aria-label="Project files">
            <div className="tree-root">{props.rootName}</div>
            {level("", 0)}
        </div>
    );
}

// Right pane: the selected file as plain text with line numbers.
function FilePane(props: {projectId: string; gitRef: string; path: string}) {
    const {projectId, gitRef, path} = props;
    const [blob, setBlob] = useState<Blob | null>(null);
    const [error, setError] = useState("");
    const [copied, setCopied] = useState(false);
    const [html, setHtml] = useState<string | null>(null);

    useEffect(() => {
        setBlob(null);
        setHtml(null);
        setError("");
        if (!path) return;
        const q = new URLSearchParams({ref: gitRef, path});
        api(`/api/projects/${projectId}/blob?${q}`, "GET").then(d => setBlob(d.blob)).catch(e => setError(e.message));
    }, [projectId, gitRef, path]);

    // Colour the code once it has loaded. The plain text shows meanwhile and if anything goes wrong.
    const language = blob && !blob.binary ? languageFor(path, blob.content.slice(0, 200).split("\n")[0]) : null;
    const tooLarge = !!blob && !!language && !withinLimits(blob.content.length, blob.lines);
    useEffect(() => {
        if (!blob || blob.binary || !language || tooLarge) return;
        let cancelled = false;
        highlight(blob.content, language).then(h => { if (!cancelled) setHtml(h); });
        return () => { cancelled = true; };
    }, [blob, language, tooLarge]);

    if (!path) return <div className="file-pane empty">Select a file from the tree to view it.</div>;

    const segs = path.split("/");
    const copy = async () => {
        if (!blob) return;
        await navigator.clipboard.writeText(blob.content);
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
    };

    return (
        <div className="file-pane">
            <div className="file-header">
                <div className="file-crumbs">
                    {segs.map((s, i) => <React.Fragment key={i}>{i > 0 && <span className="crumb-sep">/</span>}<span className={i === segs.length - 1 ? "crumb-last" : ""}>{s}</span></React.Fragment>)}
                </div>
                {blob && (
                    <div className="file-meta">
                        {language && !tooLarge && <span>{LANGUAGE_LABELS[language]}</span>}
                        <span>{formatSize(blob.size)}</span>
                        {!blob.binary && <span>{blob.lines} line{blob.lines === 1 ? "" : "s"}</span>}
                        {!blob.binary && <button type="button" className="btn btn-secondary btn-sm" onClick={copy}>{copied ? "Copied" : "Copy"}</button>}
                    </div>
                )}
            </div>
            {error && <p className="settings-message error" role="alert">{error}</p>}
            {!blob && !error && <p className="settings-note file-note">Loading…</p>}
            {blob?.binary && <p className="settings-note file-note">This is a binary file ({formatSize(blob.size)}). It cannot be shown as text.</p>}
            {blob?.truncated && <p className="settings-message file-note">This file is {formatSize(blob.size)}. Only the first {formatSize(blob.content.length)} is shown.</p>}
            {tooLarge && <p className="settings-note file-note">Highlighting is turned off for large files.</p>}
            {blob && !blob.binary && (
                <div className="code-view">
                    <pre className="code-gutter" aria-hidden="true">{Array.from({length: Math.max(blob.lines, 1)}, (_, i) => i + 1).join("\n")}</pre>
                    <pre className="code-body" tabIndex={0}>
                        {html !== null
                            ? <code className="hljs" dangerouslySetInnerHTML={{__html: html}}/>
                            : <code>{blob.content}</code>}
                    </pre>
                </div>
            )}
        </div>
    );
}

export default function ProjectBrowse() {
    const {id = ""} = useParams();
    const [params, setParams] = useSearchParams();
    const gitRef = params.get("ref") || "HEAD";
    const file = params.get("path") || "";
    const [project, setProject] = useState<Project | null>(null);

    useEffect(() => {
        api(`/api/projects/${id}`, "GET").then(setProject).catch(() => setProject(null));
    }, [id]);

    const select = (path: string) => setParams({ref: gitRef, path});
    const setRef = (r: string) => setParams(file ? {ref: r, path: file} : {ref: r});

    return (
        <section className="section browse-page">
            <div className="browse-header">
                <Link to={`/projects/${id}`} className="back-link">← {project?.name ?? "Project"}</Link>
                <RefSelect projectId={id} value={gitRef} onChange={setRef}/>
            </div>
            <div className="browse-layout">
                <TreePane projectId={id} gitRef={gitRef} selected={file} rootName={project?.name ?? "Files"} onSelect={select}/>
                <FilePane projectId={id} gitRef={gitRef} path={file}/>
            </div>
        </section>
    );
}

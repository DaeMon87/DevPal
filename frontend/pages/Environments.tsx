import * as React from "react";

type EnvType = "local" | "container" | "remote" | "webserver" | "vm";

type Environment = {
    id: string;
    name: string;
    type: EnvType;
    description: string;
};

const TYPES: {value: EnvType; label: string}[] = [
    {value: "local", label: "Local"},
    {value: "container", label: "Container"},
    {value: "remote", label: "Remote"},
    {value: "webserver", label: "Web servers"},
    {value: "vm", label: "Virtual machines"},
];

const STORAGE_KEY = "devpal.environments";
const TOOLTIP_DELAY_MS = 1000;

function load(): Environment[] {
    try {
        const v = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "[]");
        return Array.isArray(v) ? v : [];
    } catch {
        return [];
    }
}

const newId = () => (crypto.randomUUID ? crypto.randomUUID() : String(Date.now() + Math.random()));

// Icon-only button whose tooltip appears after the pointer rests on it for 2 seconds.
function IconButton(props: {label: string; disabled?: boolean; onClick: () => void; children: React.ReactNode}) {
    const [show, setShow] = React.useState(false);
    const timer = React.useRef<number>(undefined);
    const start = () => {
        window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => setShow(true), TOOLTIP_DELAY_MS);
    };
    const stop = () => {
        window.clearTimeout(timer.current);
        setShow(false);
    };
    React.useEffect(() => () => window.clearTimeout(timer.current), []);
    return (
        <span className="icon-btn-wrap" onMouseEnter={start} onMouseLeave={stop}>
            <button type="button" className="btn btn-sm btn-secondary icon-btn" aria-label={props.label}
                    disabled={props.disabled} onClick={() => { stop(); props.onClick(); }}>
                <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">{props.children}</svg>
            </button>
            {show && <span className="icon-tooltip" role="tooltip">{props.label}</span>}
        </span>
    );
}

export default function Environments() {
    const [envs, setEnvs] = React.useState<Environment[]>(load);
    const [selected, setSelected] = React.useState<string[]>([]);

    React.useEffect(() => {
        localStorage.setItem(STORAGE_KEY, JSON.stringify(envs));
    }, [envs]);

    const [menuOpen, setMenuOpen] = React.useState(false);
    const addRef = React.useRef<HTMLSpanElement>(null);

    React.useEffect(() => {
        if (!menuOpen) return;
        const onDown = (e: MouseEvent) => {
            if (!addRef.current?.contains(e.target as Node)) setMenuOpen(false);
        };
        const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setMenuOpen(false); };
        document.addEventListener("mousedown", onDown);
        document.addEventListener("keydown", onKey);
        return () => {
            document.removeEventListener("mousedown", onDown);
            document.removeEventListener("keydown", onKey);
        };
    }, [menuOpen]);

    const add = (type: EnvType) => {
        setMenuOpen(false);
        const env: Environment = {id: newId(), name: "New environment", type, description: ""};
        setEnvs(list => [...list, env]);
        setSelected([env.id]);
    };

    const copy = () => {
        const copies = envs.filter(e => selected.includes(e.id)).map(e => ({...e, id: newId(), name: `${e.name} (copy)`}));
        setEnvs(list => [...list, ...copies]);
        setSelected(copies.map(c => c.id));
    };

    const remove = () => {
        const n = selected.length;
        if (!window.confirm(`Delete ${n === 1 ? "this environment" : `${n} environments`}?`)) return;
        setEnvs(list => list.filter(e => !selected.includes(e.id)));
        setSelected([]);
    };

    const toggle = (id: string) =>
        setSelected(s => (s.includes(id) ? s.filter(x => x !== id) : [...s, id]));

    const update = (id: string, patch: Partial<Environment>) =>
        setEnvs(list => list.map(e => (e.id === id ? {...e, ...patch} : e)));

    const current = selected.length === 1 ? envs.find(e => e.id === selected[0]) : undefined;
    const none = selected.length === 0;

    return (
        <section className="section">
            <h1 className="section-title">Environments</h1>
            <div className="env-layout">
                <aside className="env-list" aria-label="Environments">
                    <div className="env-toolbar">
                        <span ref={addRef} className="env-add">
                            <IconButton label="Add environment" onClick={() => setMenuOpen(o => !o)}>
                                <path fill="currentColor" d="M11 5h2v6h6v2h-6v6h-2v-6H5v-2h6V5Z"/>
                            </IconButton>
                            {menuOpen && (
                                <div className="context-menu" role="menu" aria-label="Environment type">
                                    {TYPES.map(t => (
                                        <button key={t.value} type="button" role="menuitem" className="context-menu-item"
                                                onClick={() => add(t.value)}>
                                            {t.label}
                                        </button>
                                    ))}
                                </div>
                            )}
                        </span>
                        <IconButton label="Copy selected" disabled={none} onClick={copy}>
                            <path fill="currentColor" d="M8 3h11a2 2 0 0 1 2 2v12h-2V5H8V3Zm-3 4h10a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2Zm0 2v10h10V9H5Z"/>
                        </IconButton>
                        <IconButton label="Delete selected" disabled={none} onClick={remove}>
                            <path fill="currentColor" d="M9 3h6l1 2h4v2H4V5h4l1-2Zm-3 6h12l-1 12H7L6 9Zm4 2v8h2v-8h-2Zm4 0v8h2v-8h-2Z"/>
                        </IconButton>
                    </div>
                    {envs.length === 0 && <p className="env-empty">No environments yet.</p>}
                    {TYPES.map(t => {
                        const items = envs.filter(e => e.type === t.value);
                        if (items.length === 0) return null;
                        return (
                            <div key={t.value} role="group" aria-label={t.label}>
                                <div className="env-group-title">{t.label}</div>
                                {items.map(e => (
                                    <div key={e.id} className={`env-item${selected.includes(e.id) ? " is-selected" : ""}`}>
                                        <input type="checkbox" aria-label={`Select ${e.name}`}
                                               checked={selected.includes(e.id)} onChange={() => toggle(e.id)}/>
                                        <button type="button" className="env-item-name" onClick={() => setSelected([e.id])}>
                                            {e.name || "Unnamed"}
                                        </button>
                                    </div>
                                ))}
                            </div>
                        );
                    })}
                </aside>

                <div className="env-detail">
                    {current && (
                        <div className="card">
                            <div className="card-header">
                                <div>
                                    <div className="card-title">{current.name || "Unnamed"}</div>
                                    <div className="card-subtitle">Configuration</div>
                                </div>
                            </div>
                            <div className="card-body">
                                <div className="form-group">
                                    <label className="form-label" htmlFor="env-name">Name</label>
                                    <input id="env-name" className="form-input" type="text" value={current.name}
                                           onChange={e => update(current.id, {name: e.target.value})}/>
                                </div>
                                <div className="form-group">
                                    <label className="form-label" htmlFor="env-type">Type</label>
                                    <select id="env-type" className="form-input" value={current.type}
                                            onChange={e => update(current.id, {type: e.target.value as EnvType})}>
                                        {TYPES.map(t => <option key={t.value} value={t.value}>{t.label}</option>)}
                                    </select>
                                </div>
                                <div className="form-group">
                                    <label className="form-label" htmlFor="env-desc">Description</label>
                                    <textarea id="env-desc" className="form-input" rows={4} value={current.description}
                                              onChange={e => update(current.id, {description: e.target.value})}/>
                                </div>
                            </div>
                        </div>
                    )}
                </div>
            </div>
        </section>
    );
}

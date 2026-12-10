import * as React from "react";
import {useEffect, useMemo, useState} from "react";
import {api} from "../lib/api";

type Obj = {[key: string]: any};
type Path = string[];

interface Outcome {
    values: Obj;
    overridden: string[];
    secrets?: {[path: string]: boolean};
    warning?: string;
    applied?: string[];
    restartRequired?: string[];
    scan?: {added: any[]; skipped: string[]; errors: string[]};
}

const GENERAL = "General";
const SELECT_OPTIONS: {[path: string]: string[]} = {LogLevel: ["DEBUG", "INFO", "WARN", "ERROR"]};

const isObject = (v: any): v is Obj => v !== null && typeof v === "object" && !Array.isArray(v);
const LABELS: {[key: string]: string} = {
    WorkDirs: "Source Directories",
    groupProjects: "Group Projects by Path",
    token: "Access Token",
};
const label = (key: string) => {
    if (LABELS[key]) return LABELS[key];
    const words = key.replace(/([a-z0-9])([A-Z])/g, "$1 $2").replace(/[_-]+/g, " ");
    return words.charAt(0).toUpperCase() + words.slice(1);
};

// Settings stored encrypted, keyed by dotted path (e.g. "Git.token"). The value is whether
// one is stored; the secret itself is never sent to the browser.
const SecretsContext = React.createContext<{[path: string]: boolean}>({});

// Empty text means "keep what is stored", text replaces it, null removes it.
function SecretField(props: {id: string; isSet: boolean; value: string | null; disabled: boolean; onChange: (v: string | null) => void}) {
    const {id, isSet, value, disabled, onChange} = props;
    if (value === null) {
        return (
            <div className="secret-row">
                <span className="settings-note">The token will be removed when you save.</span>
                <button type="button" className="btn btn-secondary btn-sm" onClick={() => onChange("")}>Undo</button>
            </div>
        );
    }
    return (
        <div className="secret-row">
            <input id={id} type="password" className="form-input" autoComplete="new-password" value={value} disabled={disabled}
                   placeholder={isSet ? "Saved. Enter a new token to replace it" : "Paste an access token"}
                   onChange={e => onChange(e.target.value)}/>
            {isSet && value === "" && (
                <button type="button" className="btn btn-danger btn-sm" disabled={disabled} onClick={() => onChange(null)}>Clear</button>
            )}
        </div>
    );
}

const ErrorContext = React.createContext<(message: string) => void>(() => {});

// Lets a directory list queue project registry entries for removal when Settings is saved.
// Only registry entries are removed. Files on disk are never touched.
const RemovalContext = React.createContext<(dir: string, projectIds: string[]) => void>(() => {});

interface ProjectEntry {id: string; name: string; path: string}

const normPath = (p: string) => p.replace(/\\/g, "/").replace(/\/+$/, "");
const isUnder = (path: string, dir: string) => {
    const a = normPath(path), d = normPath(dir);
    return a === d || a.startsWith(d + "/");
};

async function post(url: string, body: Obj): Promise<any> {
    const r = await fetch(url, {
        method: "POST",
        headers: {"Content-Type": "application/json"},
        body: JSON.stringify(body),
    });
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error((data.error ?? "Request failed").replace(/^invalid settings: /, ""));
    return data;
}

interface Profile { id: string; name: string; host: string; username: string; authorName: string; authorEmail: string; token: string | null; }

// Git profiles: one entry per account/host. Tokens are write-only; an empty token box keeps the stored one.
function ProfilesEditor(props: {items: Profile[]; disabled: boolean; onChange: (v: Profile[]) => void}) {
    const {items, disabled, onChange} = props;
    const secrets = React.useContext(SecretsContext);
    const update = (i: number, patch: Partial<Profile>) => onChange(items.map((p, j) => j === i ? {...p, ...patch} : p));
    return (
        <div className="profile-list">
            {items.length === 0 && <p className="settings-note">No git profiles yet. Add one to pull or clone over HTTPS.</p>}
            {items.map((p, i) => (
                <fieldset key={p.id || `new-${i}`} className="settings-group profile-card">
                    <legend>{p.name || "New profile"}</legend>
                    <div className="form-group">
                        <label className="form-label" htmlFor={`profile-${i}-name`}>Name</label>
                        <input id={`profile-${i}-name`} className="form-input" type="text" value={p.name} disabled={disabled}
                               placeholder="e.g. Personal GitHub" onChange={e => update(i, {name: e.target.value})}/>
                    </div>
                    <div className="form-group">
                        <label className="form-label" htmlFor={`profile-${i}-host`}>Host</label>
                        <input id={`profile-${i}-host`} className="form-input" type="text" value={p.host} disabled={disabled}
                               placeholder="github.com" spellCheck={false} onChange={e => update(i, {host: e.target.value})}/>
                    </div>
                    <div className="form-group">
                        <label className="form-label" htmlFor={`profile-${i}-user`}>Username</label>
                        <input id={`profile-${i}-user`} className="form-input" type="text" value={p.username} disabled={disabled}
                               spellCheck={false} onChange={e => update(i, {username: e.target.value})}/>
                    </div>
                    <div className="form-group">
                        <label className="form-label" htmlFor={`profile-${i}-aname`}>Author Name</label>
                        <input id={`profile-${i}-aname`} className="form-input" type="text" value={p.authorName ?? ""} disabled={disabled}
                               placeholder="Used for commits and merges" onChange={e => update(i, {authorName: e.target.value})}/>
                    </div>
                    <div className="form-group">
                        <label className="form-label" htmlFor={`profile-${i}-aemail`}>Author Email</label>
                        <input id={`profile-${i}-aemail`} className="form-input" type="text" value={p.authorEmail ?? ""} disabled={disabled}
                               placeholder="you@example.com" spellCheck={false} onChange={e => update(i, {authorEmail: e.target.value})}/>
                    </div>
                    <div className="form-group">
                        <label className="form-label" htmlFor={`profile-${i}-token`}>Access Token</label>
                        <SecretField id={`profile-${i}-token`} isSet={!!p.id && !!secrets[`Git.profiles.${p.id}.token`]}
                                     value={p.token} disabled={disabled} onChange={v => update(i, {token: v})}/>
                    </div>
                    <div className="profile-actions">
                        <button type="button" className="btn btn-danger btn-sm" disabled={disabled}
                                onClick={() => onChange(items.filter((_, j) => j !== i))}>
                            Remove profile
                        </button>
                    </div>
                </fieldset>
            ))}
            <button type="button" className="btn btn-secondary btn-sm" disabled={disabled}
                    onClick={() => onChange([...items, {id: "", name: "", host: "github.com", username: "git", authorName: "", authorEmail: "", token: ""}])}>
                Add profile
            </button>
        </div>
    );
}

// Editable list of directories. Add and delete are staged until Save; Rescan runs immediately.
function DirectoryList(props: {id: string; items: string[]; disabled: boolean; onChange: (v: string[]) => void}) {
    const {id, items, disabled, onChange} = props;
    const showError = React.useContext(ErrorContext);
    const stageRemoval = React.useContext(RemovalContext);
    const [confirm, setConfirm] = useState<{dir: string; projects: ProjectEntry[]} | null>(null);
    const [entry, setEntry] = useState("");
    const [checking, setChecking] = useState(false);
    const [scanning, setScanning] = useState<string | null>(null);
    const [scanningAll, setScanningAll] = useState(false);
    const [allStatus, setAllStatus] = useState("");
    const [status, setStatus] = useState<{[dir: string]: string}>({});

    const add = async () => {
        setChecking(true);
        try {
            const {path} = await post("/api/settings/directories/validate", {path: entry});
            if (items.includes(path)) {
                showError(`"${path}" is already in the list.`);
                return;
            }
            onChange([...items, path]);
            setEntry("");
        } catch (e: any) {
            showError(e.message);
        } finally {
            setChecking(false);
        }
    };

    // Deleting a directory only stages the change. If registered projects live under it
    // (and under no other remaining directory), ask whether to forget them too.
    const remove = async (dir: string) => {
        const without = items.filter(d => d !== dir);
        try {
            const all: ProjectEntry[] = await api("/api/projects", "GET");
            const affected = all.filter(p => isUnder(p.path, dir) && !without.some(d => isUnder(p.path, d)));
            if (affected.length === 0) {
                onChange(without);
                return;
            }
            setConfirm({dir, projects: affected});
        } catch (e: any) {
            showError(e.message);
        }
    };

    const finishRemove = (removeProjects: boolean) => {
        if (!confirm) return;
        const {dir, projects} = confirm;
        if (removeProjects) stageRemoval(dir, projects.map(p => p.id));
        onChange(items.filter(d => d !== dir));
        setConfirm(null);
    };

    const rescan = async (dir: string) => {
        setScanning(dir);
        try {
            const r = await post("/api/settings/directories/rescan", {paths: [dir]});
            const problems = r.errors?.length ? `, ${r.errors.length} problem(s)` : "";
            setStatus(prev => ({...prev, [dir]: `${r.added.length} added, ${r.skipped.length} already known${problems}`}));
            if (r.errors?.length) showError(r.errors.join("\n"));
        } catch (e: any) {
            showError(e.message);
        } finally {
            setScanning(null);
        }
    };

    const rescanAll = async () => {
        setScanningAll(true);
        setAllStatus("");
        try {
            const r = await post("/api/settings/directories/rescan", {paths: items});
            const problems = r.errors?.length ? `, ${r.errors.length} problem(s)` : "";
            setAllStatus(`Scanned ${items.length} director${items.length === 1 ? "y" : "ies"}: ${r.added.length} added, ${r.skipped.length} already known${problems}`);
            if (r.errors?.length) showError(r.errors.join("\n"));
        } catch (e: any) {
            showError(e.message);
        } finally {
            setScanningAll(false);
        }
    };

    return (
        <div className="dir-list">
            {confirm && (
                <div className="modal-backdrop" onClick={() => setConfirm(null)}>
                    <div className="modal modal-wide" role="alertdialog" aria-modal="true" aria-labelledby="dir-remove-title"
                         onClick={e => e.stopPropagation()}>
                        <h2 id="dir-remove-title">Remove projects too?</h2>
                        <p>
                            {confirm.projects.length} project{confirm.projects.length === 1 ? " is" : "s are"} in <code>{confirm.dir}</code>.
                            Remove {confirm.projects.length === 1 ? "it" : "them"} from DevPal as well?
                        </p>
                        <ul className="dir-remove-list">
                            {confirm.projects.map(p => <li key={p.id}><strong>{p.name}</strong> <small>{p.path}</small></li>)}
                        </ul>
                        <p className="settings-note">
                            This only removes the entries from DevPal. No files or folders are deleted from disk.
                            Nothing changes until you press Save.
                        </p>
                        <div className="modal-actions">
                            <button type="button" className="btn btn-secondary" autoFocus onClick={() => setConfirm(null)}>Cancel</button>
                            <button type="button" className="btn btn-secondary" onClick={() => finishRemove(false)}>Keep projects</button>
                            <button type="button" className="btn btn-danger" onClick={() => finishRemove(true)}>
                                Remove {confirm.projects.length === 1 ? "project" : "projects"}
                            </button>
                        </div>
                    </div>
                </div>
            )}
            {items.length === 0 && <p className="settings-note">No directories configured.</p>}
            <ul>
                {items.map(dir => (
                    <li key={dir} className="dir-item">
                        <div className="dir-path">
                            <span>{dir}</span>
                            {status[dir] && <small className="settings-note">{status[dir]}</small>}
                        </div>
                        <button type="button" className="btn btn-secondary btn-sm" disabled={disabled || scanning !== null || scanningAll}
                                onClick={() => rescan(dir)}>
                            {scanning === dir ? "Scanning…" : "Rescan"}
                        </button>
                        <button type="button" className="btn btn-danger btn-sm" disabled={disabled}
                                onClick={() => remove(dir)}>
                            Delete
                        </button>
                    </li>
                ))}
            </ul>
            <div className="dir-scan-all">
                <button type="button" className="btn btn-secondary" disabled={disabled || items.length === 0 || scanningAll || scanning !== null}
                        onClick={rescanAll}>
                    {scanningAll ? "Scanning…" : "Scan all"}
                </button>
                {allStatus && <small className="settings-note">{allStatus}</small>}
            </div>
            <div className="dir-add">
                <input id={id} type="text" className="form-input" value={entry} disabled={disabled}
                       placeholder="/absolute/path/to/directory"
                       onChange={e => setEntry(e.target.value)}
                       onKeyDown={e => { if (e.key === "Enter" && entry.trim() && !checking) add(); }}/>
                <button type="button" className="btn btn-primary" disabled={disabled || checking || !entry.trim()}
                        onClick={add}>
                    {checking ? "Checking…" : "Add"}
                </button>
            </div>
        </div>
    );
}

function setIn(obj: Obj, path: Path, value: any): Obj {
    const [head, ...rest] = path;
    return {...obj, [head]: rest.length ? setIn(obj[head] ?? {}, rest, value) : value};
}

// Root-level scalars and lists go under "General"; each root-level object is its own section.
function splitSections(values: Obj): {name: string; keys: string[]}[] {
    const general = Object.keys(values).filter(k => !isObject(values[k]));
    const groups = Object.keys(values).filter(k => isObject(values[k]));
    return [
        ...(general.length ? [{name: GENERAL, keys: general}] : []),
        ...groups.map(k => ({name: k, keys: [k]})),
    ];
}

function Field(props: {path: Path; value: any; disabled: boolean; onChange: (p: Path, v: any) => void}) {
    const {path, value, disabled, onChange} = props;
    const id = "setting-" + path.join("-");
    const name = path[path.length - 1];
    const secrets = React.useContext(SecretsContext);
    const secretPath = path.join(".");
    let input: React.ReactNode;
    if (secretPath === "Git.profiles" && Array.isArray(value)) {
        input = <ProfilesEditor items={value} disabled={disabled} onChange={v => onChange(path, v)}/>;
    } else if (secretPath in secrets) {
        input = <SecretField id={id} isSet={secrets[secretPath]} value={value} disabled={disabled}
                             onChange={v => onChange(path, v)}/>;
    } else if (SELECT_OPTIONS[path.join(".")]) {
        input = (
            <select id={id} className="form-input" value={value} disabled={disabled}
                    onChange={e => onChange(path, e.target.value)}>
                {SELECT_OPTIONS[path.join(".")].map(o => <option key={o} value={o}>{o}</option>)}
            </select>
        );
    } else if (Array.isArray(value)) {
        input = <DirectoryList id={id} items={value} disabled={disabled} onChange={v => onChange(path, v)}/>;
    } else if (typeof value === "boolean") {
        input = <input id={id} type="checkbox" checked={value} disabled={disabled}
                       onChange={e => onChange(path, e.target.checked)}/>;
    } else if (typeof value === "number") {
        input = <input id={id} type="number" className="form-input" value={value} disabled={disabled}
                       onChange={e => onChange(path, Number(e.target.value))}/>;
    } else {
        input = <input id={id} type="text" className="form-input" value={value ?? ""} disabled={disabled}
                       onChange={e => onChange(path, e.target.value)}/>;
    }
    return (
        <div className="form-group">
            <label className="form-label" htmlFor={id}>{label(name)}</label>
            {input}
            {disabled && <small className="settings-note">Overridden by an environment variable.</small>}
        </div>
    );
}

// Renders an object's scalar fields first, then each nested object as a titled group.
function Group(props: {title?: string; path: Path; value: Obj; overridden: string[]; onChange: (p: Path, v: any) => void}) {
    const {title, path, value, overridden, onChange} = props;
    const secrets = React.useContext(SecretsContext);
    const isSecret = (k: string) => [...path, k].join(".") in secrets;
    // Encrypted settings go last in their group.
    const keys = Object.keys(value).sort((a, b) => Number(isSecret(a)) - Number(isSecret(b)));
    return (
        <fieldset className="settings-group">
            {title && <legend>{label(title)}</legend>}
            {keys.filter(k => !isObject(value[k])).map(k => (
                <Field key={k} path={[...path, k]} value={value[k]} onChange={onChange}
                       disabled={path.length === 0 && overridden.includes(k)}/>
            ))}
            {keys.filter(k => isObject(value[k])).map(k => (
                <Group key={k} title={k} path={[...path, k]} value={value[k]} overridden={overridden} onChange={onChange}/>
            ))}
        </fieldset>
    );
}

export default function Settings() {
    const [saved, setSaved] = useState<Obj | null>(null);
    const [values, setValues] = useState<Obj>({});
    const [overridden, setOverridden] = useState<string[]>([]);
    const [secrets, setSecrets] = useState<{[path: string]: boolean}>({});
    const [warning, setWarning] = useState("");
    const [section, setSection] = useState(GENERAL);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const [result, setResult] = useState<Outcome | null>(null);
    const [popup, setPopup] = useState("");
    // Project registry entries to forget on Save, keyed by the directory whose deletion queued them.
    const [pendingRemoval, setPendingRemoval] = useState<{[dir: string]: string[]}>({});
    const [removedCount, setRemovedCount] = useState(0);

    const load = (o: Outcome) => {
        setSaved(o.values);
        setValues(o.values);
        setOverridden(o.overridden ?? []);
        setSecrets(o.secrets ?? {});
        setWarning(o.warning ?? "");
    };

    useEffect(() => {
        fetch("/api/settings")
            .then(r => r.ok ? r.json() : Promise.reject(new Error("Could not load settings")))
            .then(load)
            .catch(e => setError(e.message));
    }, []);

    const sections = useMemo(() => splitSections(values), [values]);
    const current = sections.find(s => s.name === section) ?? sections[0];
    const dirty = saved !== null && JSON.stringify(saved) !== JSON.stringify(values);

    const onChange = (path: Path, v: any) => {
        setResult(null);
        setValues(prev => setIn(prev, path, v));
    };

    // Runs after a successful save. Entries for a directory that was re-added before saving are skipped.
    const removeQueuedProjects = async () => {
        const dirs: string[] = Array.isArray(values.WorkDirs) ? values.WorkDirs : [];
        const ids = Object.entries(pendingRemoval).filter(([dir]) => !dirs.includes(dir)).flatMap(([, v]) => v);
        setPendingRemoval({});
        setRemovedCount(0);
        if (ids.length === 0) return;
        const failures: string[] = [];
        let removed = 0;
        for (const id of ids) {
            try {
                await api(`/api/projects/${encodeURIComponent(id)}`, "DELETE");
                removed++;
            } catch (e: any) {
                // Already gone counts as done.
                if (!/not found/i.test(e.message)) failures.push(e.message);
            }
        }
        setRemovedCount(removed);
        if (failures.length) setPopup(`Some projects could not be removed:\n${failures.join("\n")}`);
    };

    const save = async () => {
        setBusy(true);
        setError("");
        setResult(null);
        try {
            const clean = values;
            const r = await fetch("/api/settings", {
                method: "PUT",
                headers: {"Content-Type": "application/json"},
                body: JSON.stringify({values: clean}),
            });
            const body = await r.json();
            if (!r.ok) throw new Error(body.error ?? "Save failed");
            load(body);
            setResult(body);
            await removeQueuedProjects();
        } catch (e: any) {
            setError(e.message);
        } finally {
            setBusy(false);
        }
    };

    return (
        <ErrorContext.Provider value={setPopup}>
        <RemovalContext.Provider value={(dir, ids) => setPendingRemoval(prev => ({...prev, [dir]: ids}))}>
        <SecretsContext.Provider value={secrets}>
        <section className="section">
            <h1 className="section-title">Settings</h1>
            {popup && (
                <div className="modal-backdrop" onClick={() => setPopup("")}>
                    <div className="modal" role="alertdialog" aria-modal="true" aria-labelledby="modal-title"
                         onClick={e => e.stopPropagation()}>
                        <h2 id="modal-title">Error</h2>
                        <p>{popup}</p>
                        <button type="button" className="btn btn-primary" autoFocus onClick={() => setPopup("")}>OK</button>
                    </div>
                </div>
            )}
            {warning && <p className="settings-message error" role="alert">{warning}</p>}
            {saved === null && !error && <p>Loading…</p>}
            {saved !== null && (
                <div className="settings-layout">
                    <nav className="settings-sections" aria-label="Settings sections">
                        {sections.map(s => (
                            <button key={s.name} type="button"
                                    className={"settings-section-link" + (s.name === current?.name ? " active" : "")}
                                    onClick={() => setSection(s.name)}>
                                {label(s.name)}
                            </button>
                        ))}
                    </nav>
                    <div className="settings-panel">
                        {current && (current.name === GENERAL
                            ? <Group path={[]} value={Object.fromEntries(current.keys.map(k => [k, values[k]]))}
                                     overridden={overridden} onChange={onChange}/>
                            : <Group path={[current.name]} value={values[current.name]}
                                     overridden={overridden} onChange={onChange}/>)}

                        <div className="settings-actions">
                            <button type="button" className="btn btn-primary" onClick={save} disabled={!dirty || busy}>
                                {busy ? "Saving…" : "Save"}
                            </button>
                            {dirty && <span className="settings-note">Unsaved changes</span>}
                            {Object.values(pendingRemoval).flat().length > 0 &&
                                <span className="settings-note">{Object.values(pendingRemoval).flat().length} project(s) will be removed from DevPal on save</span>}
                        </div>
                        {error && <p className="settings-message error" role="alert">{error}</p>}
                        {result && (
                            <div className="settings-message success" role="status">
                                <p>Saved to the config file.</p>
                                {!!result.applied?.length && <p>Applied now: {result.applied.join(", ")}.</p>}
                                {result.scan && <p>Work folder scan: {result.scan.added.length} added,
                                    {" "}{result.scan.skipped.length} already known
                                    {result.scan.errors.length > 0 && <>, {result.scan.errors.length} problem(s): {result.scan.errors.join("; ")}</>}.</p>}
                                {removedCount > 0 && <p>Removed {removedCount} project{removedCount === 1 ? "" : "s"} from DevPal. No files were deleted.</p>}
                                {!!result.restartRequired?.length &&
                                    <p>Restart DevPal for these to take effect: {result.restartRequired.join(", ")}.</p>}
                            </div>
                        )}
                    </div>
                </div>
            )}
            {saved === null && error && <p className="settings-message error" role="alert">{error}</p>}
        </section>
        </SecretsContext.Provider>
        </RemovalContext.Provider>
        </ErrorContext.Provider>
    );
}

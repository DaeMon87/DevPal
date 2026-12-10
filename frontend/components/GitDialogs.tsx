import * as React from "react";
import {useEffect, useMemo, useState} from "react";
import {api} from "../lib/api";
import type {Project, ProfileInfo} from "./ProjectInfo";

// Asks which git profile to use, and saves the choice on the given projects.
export function ProfilePickerModal(props: {
    targets: Project[]; profiles: ProfileInfo[]; onCancel: () => void; onOpenSettings: () => void; onPicked: (profileId: string) => void;
}) {
    const {targets, profiles} = props;
    const [choice, setChoice] = useState(
        profiles.find(p => p.id === targets[0]?.gitProfile)?.id ?? profiles[0]?.id ?? "");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
            await api("/api/git/assign-profile", "POST", {profileId: choice, projectIds: targets.map(t => t.id)});
            props.onPicked(choice);
        } catch (err: any) {
            setError(err.message);
            setBusy(false);
        }
    };

    const names = targets.map(t => t.name);
    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onCancel()}>
            <form className="modal modal-form" role="dialog" aria-modal="true" aria-labelledby="profile-title"
                  onClick={e => e.stopPropagation()} onSubmit={submit}>
                <h2 id="profile-title">Select a git profile</h2>
                <p className="settings-note">
                    {targets.length === 1
                        ? `Choose the git profile to use for ${names[0]}.`
                        : `${targets.length} projects have no git profile. Choose the profile to use for them: ${names.slice(0, 6).join(", ")}${names.length > 6 ? `, and ${names.length - 6} more` : ""}.`}
                    {" "}The choice is saved on the project and can be changed later.
                </p>
                {profiles.length === 0 ? (
                    <p className="settings-message error">No git profiles exist yet. Add one in Settings, under Git.</p>
                ) : (
                    <div className="form-group">
                        <label className="form-label" htmlFor="profile-choice">Git profile</label>
                        <select id="profile-choice" className="form-input" value={choice} disabled={busy} autoFocus
                                onChange={e => setChoice(e.target.value)}>
                            {profiles.map(p => <option key={p.id} value={p.id}>{p.name} ({p.host})</option>)}
                        </select>
                    </div>
                )}
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onCancel}>Cancel</button>
                    {profiles.length === 0
                        ? <button type="button" className="btn btn-primary" onClick={props.onOpenSettings}>Open Settings</button>
                        : <button type="submit" className="btn btn-primary" disabled={busy || !choice}>{busy ? "Saving…" : "Use profile"}</button>}
                </div>
            </form>
        </div>
    );
}

export function Notice(props: {title: string; message: string; error?: boolean; onClose: () => void}) {
    return (
        <div className="modal-backdrop" onClick={props.onClose}>
            <div className={"modal" + (props.error ? "" : " modal-form")} role="alertdialog" aria-modal="true"
                 onClick={e => e.stopPropagation()}>
                <h2>{props.title}</h2>
                <p>{props.message}</p>
                <button type="button" className="btn btn-primary" autoFocus onClick={props.onClose}>OK</button>
            </div>
        </div>
    );
}

export function SwitchModal(props: {project: Project; onClose: () => void; onSwitched: () => void}) {
    const {project} = props;
    const [branches, setBranches] = useState<string[] | null>(null);
    const [current, setCurrent] = useState("");
    const [branch, setBranch] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        api(`/api/projects/${project.id}/branches`, "GET")
            .then(d => { setBranches(d.branches ?? []); setCurrent(d.current); setBranch(d.current); })
            .catch(e => { setBranches([]); setError(e.message); });
    }, [project.id]);

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
            await api(`/api/projects/${project.id}/switch`, "POST", {branch});
            props.onSwitched();
        } catch (err: any) {
            setError(err.message);
            setBusy(false);
        }
    };

    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onClose()}>
            <form className="modal modal-form" role="dialog" aria-modal="true" onClick={e => e.stopPropagation()} onSubmit={submit}>
                <h2>Switch branch</h2>
                <p className="settings-note">{project.name}</p>
                <div className="form-group">
                    <label className="form-label" htmlFor="switch-branch">Branch</label>
                    <select id="switch-branch" className="form-input" value={branch} disabled={busy || !branches?.length}
                            onChange={e => setBranch(e.target.value)}>
                        {(branches ?? []).map(b => <option key={b} value={b}>{b === current ? `${b} (current)` : b}</option>)}
                    </select>
                </div>
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onClose}>Cancel</button>
                    <button type="submit" className="btn btn-primary" disabled={busy || !branch || branch === current}>
                        {busy ? "Switching…" : "Switch"}
                    </button>
                </div>
            </form>
        </div>
    );
}


export function NewBranchModal(props: {project: Project; onClose: () => void; onDone: (branch: string) => void}) {
    const [name, setName] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
            await api(`/api/projects/${props.project.id}/switch`, "POST", {branch: name.trim(), create: true});
            props.onDone(name.trim());
        } catch (err: any) {
            setError(err.message);
            setBusy(false);
        }
    };

    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onClose()}>
            <form className="modal modal-form" role="dialog" aria-modal="true" aria-labelledby="newbranch-title"
                  onClick={e => e.stopPropagation()} onSubmit={submit}>
                <h2 id="newbranch-title">New branch</h2>
                <p className="settings-note">Creates the branch from the current commit in {props.project.name} and switches to it.</p>
                <div className="form-group">
                    <label className="form-label" htmlFor="newbranch-name">Branch name</label>
                    <input id="newbranch-name" className="form-input" type="text" autoFocus value={name} disabled={busy}
                           spellCheck={false} placeholder="feature/my-change" onChange={e => setName(e.target.value)}/>
                </div>
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onClose}>Cancel</button>
                    <button type="submit" className="btn btn-primary" disabled={busy || !name.trim()}>{busy ? "Creating…" : "Create branch"}</button>
                </div>
            </form>
        </div>
    );
}

interface Change { path: string; origPath?: string; status: string; staged: boolean; }

// A directory or file in the commit tree. Directories hold the files below them.
interface TreeNode { name: string; path: string; change?: Change; children: TreeNode[]; }

function buildTree(changes: Change[]): TreeNode[] {
    const root: TreeNode = {name: "", path: "", children: []};
    for (const c of changes) {
        let node = root;
        const parts = c.path.split("/");
        parts.forEach((part, i) => {
            const path = parts.slice(0, i + 1).join("/");
            let child = node.children.find(n => n.path === path);
            if (!child) { child = {name: part, path, children: []}; node.children.push(child); }
            if (i === parts.length - 1) child.change = c;
            node = child;
        });
    }
    const sort = (nodes: TreeNode[]) => {
        nodes.sort((a, b) => Number(!!a.change) - Number(!!b.change) || a.name.toLowerCase().localeCompare(b.name.toLowerCase()));
        nodes.forEach(n => sort(n.children));
    };
    sort(root.children);
    return root.children;
}

const filesUnder = (node: TreeNode): string[] => node.change ? [node.change.path] : node.children.flatMap(filesUnder);

// A checkbox that can show "some selected".
function TriCheckbox(props: {checked: boolean; partial: boolean; disabled: boolean; label: string; onChange: () => void}) {
    return <input type="checkbox" aria-label={props.label} checked={props.checked} disabled={props.disabled}
                  ref={el => { if (el) el.indeterminate = props.partial && !props.checked; }} onChange={props.onChange}/>;
}

// Expandable file tree with a checkbox on every row. Ticking a directory ticks everything under it.
function ChangeTree(props: {
    nodes: TreeNode[]; selected: Set<string>; collapsed: Set<string>; disabled: boolean; scope: string;
    onToggleFiles: (paths: string[], on: boolean) => void; onToggleOpen: (key: string) => void;
}) {
    const {selected, collapsed, disabled, scope} = props;
    const render = (nodes: TreeNode[], depth: number): React.ReactNode => nodes.map(n => {
        if (n.change) {
            return (
                <label key={n.path} className="change-row" style={{paddingLeft: depth * 18 + 30}}>
                    <input type="checkbox" checked={selected.has(n.path)} disabled={disabled}
                           onChange={e => props.onToggleFiles([n.path], e.target.checked)}/>
                    <span className="change-path">{n.name}</span>
                    {n.change.origPath && <span className="change-orig" title={`Renamed from ${n.change.origPath}`}>from {n.change.origPath}</span>}
                    <span className="badge badge-muted">{n.change.status}</span>
                </label>
            );
        }
        const files = filesUnder(n);
        const on = files.filter(f => selected.has(f)).length;
        const key = `${scope}:${n.path}`;
        const open = !collapsed.has(key);
        return (
            <React.Fragment key={n.path}>
                <div className="change-row change-dir" style={{paddingLeft: depth * 18 + 6}}>
                    <span className="tree-chevron" role="button" tabIndex={0} aria-expanded={open} aria-label={`${open ? "Collapse" : "Expand"} ${n.name}`}
                          onClick={() => props.onToggleOpen(key)}
                          onKeyDown={e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); props.onToggleOpen(key); } }}>
                        {open ? "▾" : "▸"}
                    </span>
                    <TriCheckbox checked={on === files.length} partial={on > 0} disabled={disabled} label={`Select everything in ${n.name}`}
                                 onChange={() => props.onToggleFiles(files, on !== files.length)}/>
                    <span className="change-path">{n.name}/</span>
                    <span className="change-count">{on}/{files.length}</span>
                </div>
                {open && render(n.children, depth + 1)}
            </React.Fragment>
        );
    });
    return <>{render(props.nodes, 0)}</>;
}

export function CommitModal(props: {project: Project; onClose: () => void; onDone: (sha: string) => void}) {
    const [changes, setChanges] = useState<Change[] | null>(null);
    const [selected, setSelected] = useState<Set<string>>(new Set());
    const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
    const [showUntracked, setShowUntracked] = useState(false); // hidden until the user expands it
    const [message, setMessage] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        api(`/api/projects/${props.project.id}/changes`, "GET")
            .then(d => {
                const list: Change[] = d.changes ?? [];
                setChanges(list);
                // Changes git already tracks start ticked. Untracked files start unticked, so new files are never committed by accident.
                setSelected(new Set(list.filter(c => c.status !== "untracked").map(c => c.path)));
            })
            .catch(e => { setChanges([]); setError(e.message); });
    }, [props.project.id]);

    const tracked = (changes ?? []).filter(c => c.status !== "untracked");
    const untracked = (changes ?? []).filter(c => c.status === "untracked");
    const trackedTree = useMemo(() => buildTree(tracked), [changes]);   // eslint-disable-line react-hooks/exhaustive-deps
    const untrackedTree = useMemo(() => buildTree(untracked), [changes]); // eslint-disable-line react-hooks/exhaustive-deps

    const toggleFiles = (paths: string[], on: boolean) => setSelected(prev => {
        const next = new Set(prev);
        paths.forEach(p => on ? next.add(p) : next.delete(p));
        return next;
    });
    const toggleOpen = (key: string) => setCollapsed(prev => {
        const next = new Set(prev);
        next.has(key) ? next.delete(key) : next.add(key);
        return next;
    });

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
            // A renamed file is committed under both its old and new names.
            const paths = (changes ?? []).filter(c => selected.has(c.path)).flatMap(c => c.origPath ? [c.path, c.origPath] : [c.path]);
            const r = await api(`/api/projects/${props.project.id}/commit`, "POST", {message, paths});
            props.onDone(r.sha);
        } catch (err: any) {
            setError(err.message);
            setBusy(false);
        }
    };

    // Each section is a fixed header with its own scrolling list underneath, so nothing scrolls behind the header.
    const section = (title: string, files: Change[], tree: TreeNode[], scope: string,
                     fold?: {open: boolean; toggle: () => void; note: string}) => {
        const on = files.filter(f => selected.has(f.path)).length;
        const open = fold ? fold.open : true;
        const bodyId = `change-body-${scope}`;
        return (
            <section className={`change-section change-section-${scope}`}>
                <div className="change-section-head">
                    {fold && (
                        <button type="button" className="section-toggle" aria-expanded={open} aria-controls={bodyId}
                                aria-label={`${open ? "Hide" : "Show"} ${title.toLowerCase()}`} onClick={fold.toggle}>
                            {open ? "▾" : "▸"}
                        </button>
                    )}
                    <TriCheckbox checked={files.length > 0 && on === files.length} partial={on > 0} disabled={busy || files.length === 0}
                                 label={`Select all ${title.toLowerCase()}`}
                                 onChange={() => toggleFiles(files.map(f => f.path), on !== files.length)}/>
                    {fold
                        ? <span className="change-section-name clickable" onClick={fold.toggle}>{title}</span>
                        : <span className="change-section-name">{title}</span>}
                    <span className="change-count">{on}/{files.length}</span>
                </div>
                {open && (
                    <div id={bodyId}>
                        {fold && <p className="change-note">{fold.note}</p>}
                        <div className="change-section-body">
                            {files.length === 0
                                ? <p className="settings-note change-empty">None.</p>
                                : <ChangeTree nodes={tree} selected={selected} collapsed={collapsed} disabled={busy} scope={scope}
                                              onToggleFiles={toggleFiles} onToggleOpen={toggleOpen}/>}
                        </div>
                    </div>
                )}
            </section>
        );
    };

    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onClose()}>
            <form className="modal modal-form modal-commit" role="dialog" aria-modal="true" aria-labelledby="commit-title"
                  onClick={e => e.stopPropagation()} onSubmit={submit}>
                <h2 id="commit-title">Commit changes</h2>
                <p className="settings-note">{props.project.name}</p>
                <div className={"change-groups" + (showUntracked && untracked.length > 0 ? " both-open" : "")} role="group" aria-label="Changed files">
                    {changes === null && <p className="settings-note change-empty">Loading changes…</p>}
                    {changes && changes.length === 0 && <p className="settings-note change-empty">There are no changes to commit.</p>}
                    {changes && changes.length > 0 && section("Tracked changes", tracked, trackedTree, "t")}
                    {untracked.length > 0 && section("Untracked files", untracked, untrackedTree, "u", {
                        open: showUntracked,
                        toggle: () => setShowUntracked(v => !v),
                        note: "Untracked files are new to git. They are left out unless you tick them.",
                    })}
                </div>
                <div className="form-group">
                    <label className="form-label" htmlFor="commit-message">Commit message</label>
                    <textarea id="commit-message" className="form-input" rows={3} value={message} disabled={busy}
                              onChange={e => setMessage(e.target.value)}/>
                </div>
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onClose}>Cancel</button>
                    <button type="submit" className="btn btn-primary" disabled={busy || !message.trim() || selected.size === 0}>
                        {busy ? "Committing…" : `Commit ${selected.size} file${selected.size === 1 ? "" : "s"}`}
                    </button>
                </div>
            </form>
        </div>
    );
}

export function MergeModal(props: {project: Project; onClose: () => void; onDone: (from: string, into: string) => void}) {
    const [branches, setBranches] = useState<string[] | null>(null);
    const [current, setCurrent] = useState("");
    const [from, setFrom] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        api(`/api/projects/${props.project.id}/branches`, "GET").then(d => {
            const others = (d.branches ?? []).filter((b: string) => b !== d.current);
            setBranches(others); setCurrent(d.current); setFrom(others[0] ?? "");
        }).catch(e => { setBranches([]); setError(e.message); });
    }, [props.project.id]);

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
            await api(`/api/projects/${props.project.id}/merge`, "POST", {from});
            props.onDone(from, current);
        } catch (err: any) {
            setError(err.message);
            setBusy(false);
        }
    };

    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onClose()}>
            <form className="modal modal-form" role="dialog" aria-modal="true" aria-labelledby="merge-title"
                  onClick={e => e.stopPropagation()} onSubmit={submit}>
                <h2 id="merge-title">Merge a branch</h2>
                <p className="settings-note">
                    {current ? `Merges the chosen branch into ${current}. ` : ""}If the merge conflicts, it is aborted and the
                    branch is put back exactly as it was.
                </p>
                <div className="form-group">
                    <label className="form-label" htmlFor="merge-from">Branch to merge</label>
                    <select id="merge-from" className="form-input" value={from} disabled={busy || !branches?.length}
                            onChange={e => setFrom(e.target.value)}>
                        {(branches ?? []).map(b => <option key={b} value={b}>{b}</option>)}
                    </select>
                    {branches && branches.length === 0 && <small className="settings-note">There is no other local branch to merge.</small>}
                </div>
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onClose}>Cancel</button>
                    <button type="submit" className="btn btn-primary" disabled={busy || !from}>{busy ? "Merging…" : "Merge"}</button>
                </div>
            </form>
        </div>
    );
}

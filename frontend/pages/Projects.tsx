import * as React from "react";
import {useCallback, useEffect, useState} from "react";
import {useNavigate} from "react-router-dom";
import {api, PROFILE_REQUIRED} from "../lib/api";
import {badgeFor, GitInfo} from "../components/ProjectInfo";
import type {GitStatus, PipelineRun, ProfileInfo, Project} from "../components/ProjectInfo";
import {Notice, ProfilePickerModal, SwitchModal} from "../components/GitDialogs";

function CloneModal(props: {profiles: ProfileInfo[]; onClose: () => void; onCloned: () => void}) {
    const [profile, setProfile] = useState(props.profiles[0]?.id ?? "");
    const [url, setUrl] = useState("");
    const [dirs, setDirs] = useState<string[] | null>(null);
    const [dir, setDir] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        fetch("/api/settings/directories").then(r => r.json()).then(d => {
            setDirs(d.directories ?? []);
            setDir(d.directories?.[0] ?? "");
        }).catch(() => { setDirs([]); setError("Could not load source directories."); });
    }, []);

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
            const r = await fetch("/api/projects/clone", {
                method: "POST",
                headers: {"Content-Type": "application/json"},
                body: JSON.stringify({url, dir, profile}),
            });
            const body = await r.json().catch(() => ({}));
            if (!r.ok) throw new Error((body.error ?? "Clone failed").replace(/^invalid project: /, "").replace(/^invalid argument: /, ""));
            props.onCloned();
        } catch (err: any) {
            setError(err.message);
            setBusy(false);
        }
    };

    const noDirs = dirs !== null && dirs.length === 0;
    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onClose()}>
            <form className="modal modal-form" role="dialog" aria-modal="true" aria-labelledby="clone-title"
                  onClick={e => e.stopPropagation()} onSubmit={submit}>
                <h2 id="clone-title">Clone project</h2>
                <div className="form-group">
                    <label className="form-label" htmlFor="clone-url">Repository link</label>
                    <input id="clone-url" className="form-input" type="text" autoFocus value={url} disabled={busy}
                           placeholder="https://github.com/owner/repo.git or git@host:owner/repo.git"
                           onChange={e => setUrl(e.target.value)}/>
                </div>
                <div className="form-group">
                    <label className="form-label" htmlFor="clone-dir">Directory</label>
                    <select id="clone-dir" className="form-input" value={dir} disabled={busy || noDirs}
                            onChange={e => setDir(e.target.value)}>
                        {(dirs ?? []).map(d => <option key={d} value={d}>{d}</option>)}
                    </select>
                    {noDirs && <small className="settings-note">Add a source directory in Settings first.</small>}
                </div>
                <div className="form-group">
                    <label className="form-label" htmlFor="clone-profile">Git profile</label>
                    <select id="clone-profile" className="form-input" value={profile} disabled={busy || props.profiles.length === 0}
                            onChange={e => setProfile(e.target.value)}>
                        {props.profiles.map(p => <option key={p.id} value={p.id}>{p.name} ({p.host})</option>)}
                    </select>
                    {props.profiles.length === 0 && <small className="settings-note">Add a git profile in Settings first.</small>}
                </div>
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onClose}>Cancel</button>
                    <button type="submit" className="btn btn-primary" disabled={busy || noDirs || !url.trim() || !dir || !profile}>
                        {busy ? "Cloning…" : "Clone"}
                    </button>
                </div>
            </form>
        </div>
    );
}

interface BulkResult { projectId: string; name: string; status: string; message?: string; }
interface BranchEntry { name: string; projects: number; current: number; }

const STATUS_BADGES: {[status: string]: {cls: string; text: string}} = {
    switched: {cls: "badge-online", text: "Switched"},
    already: {cls: "badge-info", text: "Already there"},
    missing: {cls: "badge-warning", text: "No such branch"},
    updated: {cls: "badge-online", text: "Updated"},
    "up-to-date": {cls: "badge-info", text: "Up to date"},
    failed: {cls: "badge-danger", text: "Failed"},
    "no-profile": {cls: "badge-warning", text: "No profile"},
};

// One line per project, so projects that were skipped or failed are easy to find.
function ResultsModal(props: {title: string; results: BulkResult[]; onClose: () => void}) {
    const counts: {[status: string]: number} = {};
    props.results.forEach(r => { counts[r.status] = (counts[r.status] ?? 0) + 1; });
    const summary = Object.entries(counts).map(([k, n]) => `${n} ${STATUS_BADGES[k]?.text.toLowerCase() ?? k}`).join(", ");
    // Problems first, then the rest in project order.
    const rank = (r: BulkResult) => ({failed: 0, missing: 1, "no-profile": 1}[r.status] ?? 2);
    const sorted = [...props.results].sort((a, b) => rank(a) - rank(b));
    return (
        <div className="modal-backdrop" onClick={props.onClose}>
            <div className="modal modal-form modal-wide" role="dialog" aria-modal="true" onClick={e => e.stopPropagation()}>
                <h2>{props.title}</h2>
                <p className="settings-note">{props.results.length === 0 ? "No projects." : summary}</p>
                <ul className="result-list">
                    {sorted.map(r => {
                        const b = STATUS_BADGES[r.status] ?? {cls: "badge-muted", text: r.status};
                        return (
                            <li key={r.projectId}>
                                <span className={`badge ${b.cls}`}>{b.text}</span>
                                <div>
                                    <div className="result-name">{r.name}</div>
                                    {r.message && <div className="result-message">{r.message}</div>}
                                </div>
                            </li>
                        );
                    })}
                </ul>
                <div className="modal-actions">
                    <button type="button" className="btn btn-primary" autoFocus onClick={props.onClose}>Close</button>
                </div>
            </div>
        </div>
    );
}

function BranchAllModal(props: {onClose: () => void; onDone: (results: BulkResult[]) => void}) {
    const [data, setData] = useState<{total: number; branches: BranchEntry[]} | null>(null);
    const [filter, setFilter] = useState("");
    const [selected, setSelected] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        api("/api/git/branches", "GET").then(setData).catch(e => { setData({total: 0, branches: []}); setError(e.message); });
    }, []);

    const needle = filter.trim().toLowerCase();
    const shown = (data?.branches ?? []).filter(b => b.name.toLowerCase().includes(needle));

    const apply = async () => {
        setBusy(true);
        setError("");
        try {
            const r = await api("/api/git/switch-all", "POST", {branch: selected});
            props.onDone(r.results ?? []);
        } catch (e: any) {
            setError(e.message);
            setBusy(false);
        }
    };

    return (
        <div className="modal-backdrop" onClick={() => !busy && props.onClose()}>
            <div className="modal modal-form modal-wide" role="dialog" aria-modal="true" aria-labelledby="branch-all-title"
                 onClick={e => e.stopPropagation()}>
                <h2 id="branch-all-title">Switch all projects to a branch</h2>
                <p className="settings-note">
                    Branches from every project, local and remote. Projects without the chosen branch are skipped
                    and listed afterwards.
                </p>
                <div className="branch-filter">
                    <input type="search" className="form-input" autoFocus value={filter} disabled={busy}
                           placeholder="Search branches…" spellCheck={false} autoComplete="off"
                           aria-label="Search branches" onChange={e => setFilter(e.target.value)}/>
                    <span className="settings-note">{data ? `${shown.length} / ${data.branches.length}` : ""}</span>
                </div>
                <div className="branch-list" role="listbox" aria-label="Branches">
                    {data === null && <p className="settings-note">Loading branches…</p>}
                    {data && shown.length === 0 && <p className="settings-note">No branch matches that.</p>}
                    {shown.map(b => (
                        <div key={b.name} role="option" aria-selected={b.name === selected} tabIndex={0}
                             className={"branch-item" + (b.name === selected ? " selected" : "")}
                             onClick={() => !busy && setSelected(b.name)}
                             onKeyDown={e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); if (!busy) setSelected(b.name); } }}>
                            <span className="branch-name">{b.name}</span>
                            <span className="branch-chips">
                                {b.current > 0 && <span className="badge badge-info">current in {b.current}</span>}
                                <span className="badge badge-muted">{b.projects} of {data!.total} project{data!.total === 1 ? "" : "s"}</span>
                            </span>
                        </div>
                    ))}
                </div>
                {error && <p className="settings-message error" role="alert">{error}</p>}
                <div className="modal-actions">
                    <span className="settings-note branch-selected">{selected ? `Selected: ${selected}` : "Select a branch"}</span>
                    <button type="button" className="btn btn-secondary" disabled={busy} onClick={props.onClose}>Cancel</button>
                    <button type="button" className="btn btn-primary" disabled={busy || !selected} onClick={apply}>
                        {busy ? "Switching…" : "Switch all"}
                    </button>
                </div>
            </div>
        </div>
    );
}

const EXPANDED_KEY = "devpal.expandedGroups";

interface Group { key: string; label: string; projects: Project[]; }

// Groups projects under the configured directory that contains them (the longest
// match wins). Anything outside every directory goes under "Other". Empty
// directories are omitted.
function groupProjects(projects: Project[], dirs: string[]): Group[] {
    const norm = (d: string) => d.replace(/\/+$/, "");
    const clean = dirs.map(norm).filter(Boolean);
    const groups: Group[] = clean.map(d => ({key: d, label: d, projects: []}));
    const other: Group = {key: "\u0000other", label: "Other", projects: []};
    for (const p of projects) {
        let best = -1;
        clean.forEach((d, i) => {
            if ((p.path === d || p.path.startsWith(d + "/")) && (best < 0 || d.length > clean[best].length)) best = i;
        });
        (best >= 0 ? groups[best] : other).projects.push(p);
    }
    return [...groups, other].filter(g => g.projects.length > 0);
}

export default function Projects() {
    const navigate = useNavigate();
    const [showClone, setShowClone] = useState(false);
    const [switching, setSwitching] = useState<Project | null>(null);
    const [pulling, setPulling] = useState<string | null>(null);
    const [showBranchAll, setShowBranchAll] = useState(false);
    const [profiles, setProfiles] = useState<ProfileInfo[]>([]);
    const [picker, setPicker] = useState<{targets: Project[]; then?: () => void} | null>(null);
    const [pullingAll, setPullingAll] = useState(false);
    const [results, setResults] = useState<{title: string; results: BulkResult[]} | null>(null);
    const [notice, setNotice] = useState<{title: string; message: string; error?: boolean} | null>(null);
    const [projects, setProjects] = useState<Project[]>([]);
    const [git, setGit] = useState<{[id: string]: GitStatus}>({});
    const [runs, setRuns] = useState<{[id: string]: PipelineRun}>({});
    const [loading, setLoading] = useState(false);
    const [groupBy, setGroupBy] = useState(false);
    const [workDirs, setWorkDirs] = useState<string[]>([]);
    const [expanded, setExpanded] = useState<string[]>(() => {
        try { return JSON.parse(localStorage.getItem(EXPANDED_KEY) ?? "[]"); } catch { return []; }
    });

    const toggleGroup = (key: string) => setExpanded(prev => {
        const next = prev.includes(key) ? prev.filter(k => k !== key) : [...prev, key];
        localStorage.setItem(EXPANDED_KEY, JSON.stringify(next));
        return next;
    });

    const loadGit = useCallback(() => {
        setLoading(true);
        const runsReq = fetch("/api/pipelines/last-runs").then(r => r.json()).then(setRuns).catch(() => setRuns({}));
        const gitReq = fetch("/api/git/status").then(r => r.json()).then(setGit).catch(() => setGit({}));
        Promise.all([runsReq, gitReq]).finally(() => setLoading(false));
    }, []);

    const loadProjects = useCallback(() =>
        fetch("/api/projects").then(r => r.json()).then(setProjects).catch(() => setProjects([])), []);

    const loadAll = useCallback(() => {
        fetch("/api/settings").then(r => r.json()).then(d => {
            setGroupBy(d.values?.Interface?.groupProjects === true);
            setWorkDirs(Array.isArray(d.values?.WorkDirs) ? d.values.WorkDirs : []);
        }).catch(() => setGroupBy(false));
        fetch("/api/git/profiles").then(r => r.json()).then(d => setProfiles(d.profiles ?? [])).catch(() => setProfiles([]));
        loadProjects();
        loadGit();
    }, [loadGit, loadProjects]);

    useEffect(loadAll, [loadAll]);

    // Network actions need a git profile. If projects lack one, ask first, save the choice, then continue.
    const withProfile = (targets: Project[], action: () => void) => {
        const missing = targets.filter(t => !t.gitProfile);
        if (missing.length === 0) action(); else setPicker({targets: missing, then: action});
    };

    const runPull = async (p: Project) => {
        setPulling(p.id);
        try {
            const r = await api(`/api/projects/${p.id}/pull`, "POST");
            setNotice({title: `Pulled ${p.name}`, message: r.output || "Done."});
            loadGit();
        } catch (e: any) {
            if (e.code === PROFILE_REQUIRED) setPicker({targets: [p], then: () => runPull(p)});
            else setNotice({title: `Pull failed: ${p.name}`, message: e.message, error: true});
        } finally {
            setPulling(null);
        }
    };

    const runPullAll = async () => {
        setPullingAll(true);
        try {
            const r = await api("/api/git/pull-all", "POST");
            setResults({title: "Pull all (fast-forward only)", results: r.results ?? []});
        } catch (e: any) {
            setNotice({title: "Pull all failed", message: e.message, error: true});
        } finally {
            setPullingAll(false);
            loadGit();
        }
    };

    const pull = (p: Project) => withProfile([p], () => runPull(p));
    const pullAll = () => withProfile(projects, runPullAll);

    const renderCard = (p: Project) => {
                    const badge = badgeFor(git[p.id]);
                    return (
                        <div key={p.id} className="card">
                            <div className="card-header">
                                <div>
                                    <div className="card-title project-title" role="link" tabIndex={0}
                                         onClick={() => navigate(`/projects/${p.id}`)}
                                         onKeyDown={e => { if (e.key === "Enter") navigate(`/projects/${p.id}`); }}>
                                        {p.name}
                                    </div>
                                    <div className="card-subtitle">{p.path}</div>
                                </div>
                                <span className={`badge ${badge.cls}`} title={badge.title}>{badge.text}</span>
                            </div>
                            <div className="card-body">
                                <GitInfo git={git[p.id]} run={runs[p.id]} profile={profiles.find(x => x.id === p.gitProfile)}/>
                            </div>
                            <div className="card-footer">
                                <button type="button" className="btn btn-sm btn-ghost" onClick={() => setPicker({targets: [p]})}>
                                    Git profile
                                </button>
                                <button type="button" className="btn btn-sm btn-ghost" onClick={() => setSwitching(p)}
                                        disabled={!!git[p.id]?.error}>
                                    Switch branch
                                </button>
                                <button type="button" className="btn btn-sm btn-primary" onClick={() => pull(p)}
                                        disabled={pulling !== null || pullingAll || !!git[p.id]?.error}
                                        title="git pull --ff-only (also fetches tags)">
                                    {pulling === p.id ? "Pulling…" : "Pull"}
                                </button>
                            </div>
                        </div>
                    );
                };

    const groups = groupBy ? groupProjects(projects, workDirs) : [];

    return (
        <section className="section">
            <h1 className="section-title">Projects</h1>
            {switching && <SwitchModal project={switching} onClose={() => setSwitching(null)}
                                       onSwitched={() => { setSwitching(null); loadGit(); }}/>}
            {showBranchAll && <BranchAllModal onClose={() => setShowBranchAll(false)}
                                              onDone={r => { setShowBranchAll(false); setResults({title: "Switch all projects", results: r}); loadGit(); }}/>}
            {results && <ResultsModal {...results} onClose={() => setResults(null)}/>}
            {notice && <Notice {...notice} onClose={() => setNotice(null)}/>}
            {picker && <ProfilePickerModal targets={picker.targets} profiles={profiles}
                                           onCancel={() => setPicker(null)}
                                           onOpenSettings={() => navigate("/settings")}
                                           onPicked={() => { const then = picker.then; setPicker(null); loadProjects().then(() => then?.()); }}/>}
            {showClone && <CloneModal profiles={profiles} onClose={() => setShowClone(false)}
                                      onCloned={() => { setShowClone(false); loadAll(); }}/>}
            <div className="projects-toolbar">
                <button type="button" className="btn btn-secondary btn-sm" onClick={loadGit} disabled={loading}>
                    {loading ? "Refreshing…" : "Refresh"}
                </button>
                <button type="button" className="btn btn-secondary btn-sm" onClick={() => setShowBranchAll(true)}
                        disabled={projects.length === 0 || pullingAll}>
                    Branch all…
                </button>
                <button type="button" className="btn btn-secondary btn-sm" onClick={pullAll}
                        disabled={projects.length === 0 || pullingAll || pulling !== null}
                        title="git pull --ff-only in every project (also fetches tags)">
                    {pullingAll ? "Pulling all…" : "Pull all"}
                </button>
                <button type="button" className="btn btn-primary btn-sm" onClick={() => setShowClone(true)}>
                    Clone project
                </button>
            </div>
            {projects.length === 0 && <p>No projects registered yet.</p>}
            {groupBy ? groups.map(g => (
                <div key={g.key} className="project-group">
                    <div className="group-heading" role="button" tabIndex={0} aria-expanded={expanded.includes(g.key)}
                         onClick={() => toggleGroup(g.key)}
                         onKeyDown={e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); toggleGroup(g.key); } }}>
                        <span className="group-chevron" aria-hidden="true">▸</span>
                        <span className="group-name">{g.label}</span>
                        <span className="group-count">{g.projects.length}</span>
                    </div>
                    <div className={"group-panel" + (expanded.includes(g.key) ? " open" : "")}>
                        <div className="group-panel-inner" inert={!expanded.includes(g.key)}>
                            <div className="grid projects-grid">{g.projects.map(renderCard)}</div>
                        </div>
                    </div>
                </div>
            )) : (
                <div className="grid projects-grid">{projects.map(renderCard)}</div>
            )}
        </section>
    );
}

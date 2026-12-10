import * as React from "react";
import {useCallback, useEffect, useState} from "react";
import {Link, useParams} from "react-router-dom";
import {api} from "../lib/api";
import type {Project} from "../components/ProjectInfo";
import Markdown from "../components/Markdown";
import {StatusBadge, StatusSelect} from "../components/TaskStatus";
import type {Task, TaskStatus} from "../components/TaskStatus";

interface NotesFile {path: string; exists: boolean; content: string; version: string; updatedAt: string}

// The notes are a Markdown file in the project (docs/PROJECTPLAN.md, or PROJECTPLAN.md in the root).
function Notes({projectId}: {projectId: string}) {
    const [file, setFile] = useState<NotesFile | null>(null);
    const [draft, setDraft] = useState<string | null>(null); // non-null while editing
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const [changed, setChanged] = useState(false); // the file changed on disk while editing
    const url = `/api/projects/${projectId}/notes`;

    const load = useCallback(() =>
        api(url, "GET").then(f => { setFile(f); setError(""); return f as NotesFile; }).catch(e => { setError(e.message); return null; }), [url]);

    useEffect(() => {
        setFile(null);
        setDraft(null);
        setChanged(false);
        load();
    }, [load]);

    const save = async () => {
        if (!file) return;
        setBusy(true);
        setError("");
        try {
            const f = await api(url, "PUT", {content: draft ?? "", version: file.version});
            setFile(f);
            setDraft(null);
            setChanged(false);
        } catch (e: any) {
            setError(e.message);
            setChanged(e.code === "notes_changed");
        } finally {
            setBusy(false);
        }
    };

    // Replace the draft with what is on disk now.
    const reload = async () => {
        const f = await load();
        if (f) { setDraft(f.content); setChanged(false); }
    };

    const editing = draft !== null;
    return (
        <div className="card detail-card">
            <div className="card-header">
                <div>
                    <div className="card-title">Notes</div>
                    <div className="card-subtitle">
                        {file ? <><code>{file.path}</code> · Markdown{file.exists ? "" : " · not created yet"}</> : "Markdown"}
                    </div>
                </div>
                {!editing && file && <button type="button" className="btn btn-sm btn-secondary" onClick={() => setDraft(file.content)}>Edit</button>}
            </div>
            <div className="card-body">
                {error && <p className="warn-text" role="alert">{error}</p>}
                {editing ? (
                    <>
                        <textarea className="form-input notes-editor" value={draft} autoFocus spellCheck
                                  aria-label="Project notes (Markdown)" onChange={e => setDraft(e.target.value)}/>
                        <div className="inline-actions">
                            {changed
                                ? <button type="button" className="btn btn-sm btn-secondary" disabled={busy} onClick={reload}>Discard my edits and reload</button>
                                : <button type="button" className="btn btn-sm btn-primary" disabled={busy} onClick={save}>{busy ? "Saving…" : "Save"}</button>}
                            <button type="button" className="btn btn-sm btn-ghost" disabled={busy} onClick={() => { setDraft(null); setError(""); setChanged(false); }}>Cancel</button>
                        </div>
                    </>
                ) : file === null ? (error ? null : <p className="muted">Loading…</p>)
                    : file.content.trim() === "" ? <p className="muted">No notes yet. Choose Edit to write some. Saving {file.exists ? "updates" : "creates"} <code>{file.path}</code> in the project.</p>
                    : <Markdown source={file.content}/>}
            </div>
        </div>
    );
}

function Tasks({projectId}: {projectId: string}) {
    const [tasks, setTasks] = useState<Task[] | null>(null);
    const [title, setTitle] = useState("");
    const [description, setDescription] = useState("");
    const [busy, setBusy] = useState<number | "add" | null>(null);
    const [error, setError] = useState("");
    const base = `/api/projects/${projectId}/tasks`;

    const load = useCallback(() =>
        api(base, "GET").then(d => setTasks(d.tasks)).catch(e => setError(e.message)), [base]);
    useEffect(() => { setTasks(null); load(); }, [load]);

    const run = async (key: number | "add", action: () => Promise<void>) => {
        setBusy(key);
        setError("");
        try { await action(); } catch (e: any) { setError(e.message); } finally { setBusy(null); }
    };

    const add = (e: React.FormEvent) => {
        e.preventDefault();
        return run("add", async () => {
            const t = await api(base, "POST", {title, description});
            setTasks(prev => [t, ...(prev ?? [])]);
            setTitle("");
            setDescription("");
        });
    };
    const setStatus = (t: Task, status: TaskStatus) => run(t.id, async () => {
        const u = await api(`${base}/${t.id}`, "PATCH", {status});
        setTasks(prev => prev?.map(x => x.id === u.id ? u : x) ?? null);
    });
    const remove = (t: Task) => {
        if (!window.confirm(`Delete the task "${t.title}"?`)) return;
        return run(t.id, async () => {
            await api(`${base}/${t.id}`, "DELETE");
            setTasks(prev => prev?.filter(x => x.id !== t.id) ?? null);
        });
    };

    return (
        <div className="card detail-card">
            <div className="card-header">
                <div>
                    <div className="card-title">Tasks</div>
                    <div className="card-subtitle">Newest first</div>
                </div>
            </div>
            <div className="card-body">
                <form className="task-form" onSubmit={add}>
                    <input className="form-input" value={title} maxLength={200} placeholder="Task title" aria-label="Task title"
                           onChange={e => setTitle(e.target.value)}/>
                    <input className="form-input" value={description} maxLength={5000} placeholder="Description (optional)" aria-label="Task description"
                           onChange={e => setDescription(e.target.value)}/>
                    <button type="submit" className="btn btn-sm btn-primary" disabled={busy === "add" || !title.trim()}>Add task</button>
                </form>
                {error && <p className="warn-text" role="alert">{error}</p>}
                {tasks === null ? <p className="muted">Loading…</p>
                    : tasks.length === 0 ? <p className="muted">No tasks yet.</p>
                    : (
                        <table className="task-table">
                            <thead><tr><th>Task</th><th>Description</th><th>Status</th><th/></tr></thead>
                            <tbody>
                                {tasks.map(t => (
                                    <tr key={t.id}>
                                        <td className="task-title">{t.title}</td>
                                        <td className="task-desc">{t.description || <span className="muted">-</span>}</td>
                                        <td className="task-status">
                                            <StatusBadge status={t.status}/>
                                            <StatusSelect status={t.status} disabled={busy === t.id} label={`Status of ${t.title}`}
                                                          onChange={s => setStatus(t, s)}/>
                                        </td>
                                        <td><button type="button" className="btn btn-sm btn-ghost" disabled={busy === t.id} onClick={() => remove(t)}
                                                    aria-label={`Delete ${t.title}`}>Delete</button></td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    )}
            </div>
        </div>
    );
}

export default function ProjectPlan() {
    const {id = ""} = useParams();
    const [project, setProject] = useState<Project | null>(null);
    const [missing, setMissing] = useState(false);

    useEffect(() => {
        setProject(null);
        setMissing(false);
        api(`/api/projects/${id}`, "GET").then(setProject).catch(() => setMissing(true));
    }, [id]);

    if (missing) {
        return (
            <section className="section">
                <Link to="/projects" className="back-link">← Projects</Link>
                <h1 className="section-title">Project not found</h1>
            </section>
        );
    }
    if (!project) return <section className="section"><p>Loading…</p></section>;

    return (
        <section className="section project-detail project-plan">
            <Link to={`/projects/${id}`} className="back-link">← {project.name}</Link>
            <h1 className="section-title">{project.name} plan</h1>
            <Notes projectId={id}/>
            <Tasks projectId={id}/>
        </section>
    );
}

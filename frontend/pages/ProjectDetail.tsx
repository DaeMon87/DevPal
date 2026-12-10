import * as React from "react";
import {useCallback, useEffect, useState} from "react";
import {Link, useNavigate, useParams} from "react-router-dom";
import {api, PROFILE_REQUIRED} from "../lib/api";
import {badgeFor, GitInfo} from "../components/ProjectInfo";
import type {GitStatus, PipelineRun, ProfileInfo, Project} from "../components/ProjectInfo";
import {CommitModal, MergeModal, NewBranchModal, Notice, ProfilePickerModal, SwitchModal} from "../components/GitDialogs";
import ProjectFiles from "../components/ProjectFiles";
import ProjectPlanSummary from "../components/ProjectPlanSummary";

type Dialog = "switch" | "newBranch" | "commit" | "merge" | "profile" | null;

export default function ProjectDetail() {
    const {id = ""} = useParams();
    const navigate = useNavigate();
    const [project, setProject] = useState<Project | null>(null);
    const [missing, setMissing] = useState(false);
    const [git, setGit] = useState<GitStatus | undefined>();
    const [run, setRun] = useState<PipelineRun | undefined>();
    const [profiles, setProfiles] = useState<ProfileInfo[]>([]);
    const [dialog, setDialog] = useState<Dialog>(null);
    // An action waiting for the user to choose a git profile first.
    const [pendingAction, setPendingAction] = useState<(() => void) | null>(null);
    const [pulling, setPulling] = useState(false);
    const [pushing, setPushing] = useState(false);
    const [notice, setNotice] = useState<{title: string; message: string; error?: boolean} | null>(null);

    const loadGit = useCallback(() => {
        api(`/api/projects/${id}/git`, "GET").then(setGit).catch(() => setGit({error: "not a readable git repository"}));
        api("/api/pipelines/last-runs", "GET").then(d => setRun(d[id])).catch(() => setRun(undefined));
    }, [id]);

    const loadProject = useCallback(() =>
        api(`/api/projects/${id}`, "GET").then(p => { setProject(p); setMissing(false); }).catch(() => setMissing(true)), [id]);

    useEffect(() => {
        loadProject();
        loadGit();
        api("/api/git/profiles", "GET").then(d => setProfiles(d.profiles ?? [])).catch(() => setProfiles([]));
    }, [id, loadProject, loadGit]);

    if (missing) {
        return (
            <section className="section">
                <Link to="/projects" className="back-link">← Projects</Link>
                <h1 className="section-title">Project not found</h1>
            </section>
        );
    }
    if (!project) return <section className="section"><p>Loading…</p></section>;

    const badge = badgeFor(git);
    const profile = profiles.find(p => p.id === project.gitProfile);
    const refresh = () => { loadProject(); loadGit(); };

    // Pull, push, commit and merge use the project's git profile (credentials and author identity).
    const needsProfile = (action: () => void) => {
        if (project.gitProfile && profile) action(); else { setPendingAction(() => action); setDialog("profile"); }
    };

    const pull = async () => {
        setPulling(true);
        try {
            const r = await api(`/api/projects/${id}/pull`, "POST");
            setNotice({title: `Pulled ${project.name}`, message: r.output || "Done."});
            loadGit();
        } catch (e: any) {
            if (e.code === PROFILE_REQUIRED) needsProfile(pull);
            else setNotice({title: `Pull failed: ${project.name}`, message: e.message, error: true});
        } finally {
            setPulling(false);
        }
    };

    const push = async () => {
        setPushing(true);
        try {
            const r = await api(`/api/projects/${id}/push`, "POST");
            setNotice({title: `Pushed ${project.name}`, message: r.output || "Done."});
            loadGit();
        } catch (e: any) {
            if (e.code === PROFILE_REQUIRED) needsProfile(push);
            else setNotice({title: `Push failed: ${project.name}`, message: e.message, error: true});
        } finally {
            setPushing(false);
        }
    };

    const done = (title: string, message: string) => { setDialog(null); setNotice({title, message}); refresh(); };

    return (
        <section className="section project-detail">
            <Link to="/projects" className="back-link">← Projects</Link>
            <h1 className="section-title">{project.name}</h1>

            {dialog === "switch" && <SwitchModal project={project} onClose={() => setDialog(null)}
                                                 onSwitched={() => { setDialog(null); refresh(); }}/>}
            {dialog === "newBranch" && <NewBranchModal project={project} onClose={() => setDialog(null)}
                                                       onDone={b => done("Branch created", `Created and switched to ${b}.`)}/>}
            {dialog === "commit" && <CommitModal project={project} onClose={() => setDialog(null)}
                                                 onDone={sha => done("Committed", `Created commit ${sha.slice(0, 8)}.`)}/>}
            {dialog === "merge" && <MergeModal project={project} onClose={() => setDialog(null)}
                                               onDone={(from, into) => done("Merged", `Merged ${from} into ${into}.`)}/>}
            {dialog === "profile" && <ProfilePickerModal targets={[project]} profiles={profiles}
                                                         onCancel={() => { setDialog(null); setPendingAction(null); }}
                                                         onOpenSettings={() => navigate("/settings")}
                                                         onPicked={() => {
                                                             const next = pendingAction;
                                                             setDialog(null); setPendingAction(null);
                                                             loadProject().then(() => next?.());
                                                         }}/>}
            {notice && <Notice {...notice} onClose={() => setNotice(null)}/>}

            <div className="detail-layout">
                <div className="detail-main">
            <div className="card detail-card">
                <div className="card-header">
                    <div>
                        <div className="card-title">Overview</div>
                        <div className="card-subtitle">{project.path}</div>
                    </div>
                    <span className={`badge ${badge.cls}`} title={badge.title}>{badge.text}</span>
                </div>
                <div className="card-body">
                    <GitInfo git={git} run={run} profile={profile}/>
                </div>
            </div>

            <ProjectPlanSummary projectId={id}/>

            <div className="card detail-card">
                <div className="card-header">
                    <div>
                        <div className="card-title">Files</div>
                        <div className="card-subtitle">Browsing {git?.branch && git.branch !== "HEAD" ? git.branch : "the current commit"}</div>
                    </div>
                </div>
                <div className="card-body">
                    {git === undefined
                        ? <p className="muted">Loading…</p>
                        : git.error
                        ? <p className="muted">{git.error}</p>
                        : <ProjectFiles projectId={id} defaultRef={git?.branch && git.branch !== "HEAD" ? git.branch : "HEAD"}/>}
                </div>
            </div>
                </div>
            <div className="card detail-card actions-card">
                <div className="card-header">
                    <div>
                        <div className="card-title">Git actions</div>
                        <div className="card-subtitle">Pull, push, commit and merge use the project's git profile.</div>
                    </div>
                </div>
                <div className="card-body">
                    <div className="action-buttons">
                        <button type="button" className="btn btn-sm btn-secondary" disabled={!!git?.error} onClick={() => setDialog("switch")}>Switch branch</button>
                        <button type="button" className="btn btn-sm btn-secondary" disabled={!!git?.error} onClick={() => setDialog("newBranch")}>New branch</button>
                        <button type="button" className="btn btn-sm btn-primary" disabled={!!git?.error || pulling}
                                title="git pull --ff-only (also fetches tags)" onClick={() => needsProfile(pull)}>
                            {pulling ? "Pulling…" : "Pull"}
                        </button>
                        <button type="button" className="btn btn-sm btn-primary" disabled={!!git?.error || pushing}
                                title="git push (sets upstream to origin if the branch has none)" onClick={() => needsProfile(push)}>
                            {pushing ? "Pushing…" : "Push"}
                        </button>
                        <button type="button" className="btn btn-sm btn-secondary" disabled={!!git?.error} onClick={() => needsProfile(() => setDialog("commit"))}>Commit</button>
                        <button type="button" className="btn btn-sm btn-secondary" disabled={!!git?.error} onClick={() => needsProfile(() => setDialog("merge"))}>Merge</button>
                        <button type="button" className="btn btn-sm btn-ghost" onClick={() => { setPendingAction(null); setDialog("profile"); }}>Git profile</button>
                    </div>
                </div>
            </div>
            </div>
        </section>
    );
}

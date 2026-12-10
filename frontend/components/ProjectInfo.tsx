import * as React from "react";

export interface Project { id: string; name: string; path: string; gitProfile: string; }
export interface ProfileInfo { id: string; name: string; host: string; username: string; }
export interface GitStatus {
    branch?: string; sha?: string; subject?: string; dirty?: number;
    upstream?: string; ahead?: number; behind?: number; fetchedAt?: string;
    error?: string;
}

export interface PipelineRun { status: "success" | "error" | "warning"; finishedAt: string; }

// "just now", "5m ago", "3h ago", "2d ago"
export function age(iso: string): string {
    const s = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
    const units: [number, string][] = [[86400, "d"], [3600, "h"], [60, "m"]];
    for (const [size, name] of units) if (s >= size) return `${Math.floor(s / size)}${name} ago`;
    return "just now";
}
export const fetchedText = (iso?: string) => (iso ? `fetched ${age(iso)}` : "never fetched");

const RUN_BADGES = {
    success: {cls: "badge-online", text: "Success"},
    error: {cls: "badge-danger", text: "Error"},
    warning: {cls: "badge-warning", text: "Warning"},
};

export function PipelineRow({run}: {run?: PipelineRun}) {
    const badge = run ? RUN_BADGES[run.status] ?? {cls: "badge-muted", text: run.status} : {cls: "badge-muted", text: "Never run"};
    return (
        <>
            <dt>Last pipeline</dt>
            <dd>
                <span className={`badge ${badge.cls}`}>{badge.text}</span>
                {run && <small className="git-fetched" title={new Date(run.finishedAt).toLocaleString()}>{age(run.finishedAt)}</small>}
            </dd>
        </>
    );
}

export function GitInfo({git, run, profile}: {git?: GitStatus; run?: PipelineRun; profile?: ProfileInfo}) {
    const profileRow = <><dt>Git profile</dt><dd>{profile ? `${profile.name} (${profile.host})` : <span className="muted">Not assigned</span>}</dd></>;
    if (!git) return <div className="git-info muted">Loading git status…</div>;
    if (git.error) return <dl className="git-info"><dt>Git</dt><dd>{git.error}</dd>{profileRow}<PipelineRow run={run}/></dl>;

    let origin: React.ReactNode;
    if (!git.upstream) {
        origin = "no upstream";
    } else {
        const bits = [];
        if (git.behind) bits.push(`${git.behind} behind`);
        if (git.ahead) bits.push(`${git.ahead} ahead`);
        origin = <span className={git.behind ? "warn-text" : undefined}>{bits.length ? bits.join(", ") : "in sync"}</span>;
    }
    return (
        <dl className="git-info">
            <dt>Branch</dt>
            <dd>
                {git.branch === "HEAD" ? "detached HEAD" : git.branch}
            </dd>
            <dt>Commit</dt>
            <dd title={git.subject}>
                {git.sha ? <><code>{git.sha}</code> <span className="git-subject">{git.subject}</span></> : "no commits yet"}
            </dd>
            <dt>vs origin</dt>
            <dd title={git.upstream}>
                {origin}
                {git.upstream && <small className="git-fetched">{fetchedText(git.fetchedAt)}</small>}
            </dd>
            {profileRow}
            <PipelineRow run={run}/>
        </dl>
    );
}


export function badgeFor(git?: GitStatus): {cls: string; text: string; title?: string} {
    if (!git) return {cls: "badge-info", text: "Checking"};
    if (git.error) return {cls: "badge-danger", text: "Error", title: git.error};
    if (git.dirty) return {cls: "badge-warning", text: "Dirty", title: `${git.dirty} uncommitted change(s)`};
    return {cls: "badge-online", text: "Clean"};
}


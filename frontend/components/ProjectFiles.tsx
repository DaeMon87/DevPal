import * as React from "react";
import {useEffect, useState} from "react";
import {useNavigate} from "react-router-dom";
import {api} from "../lib/api";
import {age} from "./ProjectInfo";
import RefSelect from "./RefSelect";
import {entryIcon, formatSize} from "./FileIcons";

interface Entry {
    name: string; path: string; type: string; size?: number;
    commit?: {sha: string; author: string; date: string; subject: string};
}

// GitLab-style file list: the directory's entries with the last commit that touched each.
export default function ProjectFiles(props: {projectId: string; defaultRef: string}) {
    const navigate = useNavigate();
    const [ref, setRef] = useState(props.defaultRef);
    const [path, setPath] = useState("");
    const [entries, setEntries] = useState<Entry[] | null>(null);
    const [error, setError] = useState("");

    useEffect(() => setRef(props.defaultRef), [props.defaultRef]);

    useEffect(() => {
        setEntries(null);
        setError("");
        const q = new URLSearchParams({ref, path, commits: "1"});
        api(`/api/projects/${props.projectId}/tree?${q}`, "GET")
            .then(d => setEntries(d.entries ?? []))
            .catch(e => {
                if (path) setPath(""); // the directory may not exist on this ref
                setEntries([]);
                setError(e.message);
            });
    }, [props.projectId, ref, path]);

    const openBrowser = (file?: string) => {
        const q = new URLSearchParams({ref});
        if (file) q.set("path", file);
        navigate(`/projects/${props.projectId}/browse?${q}`);
    };
    const open = (e: Entry) => e.type === "dir" ? setPath(e.path) : e.type === "submodule" ? undefined : openBrowser(e.path);
    const parts = path ? path.split("/") : [];

    return (
        <div className="files-section">
            <div className="files-toolbar">
                <RefSelect projectId={props.projectId} value={ref} onChange={r => { setRef(r); setPath(""); }}/>
                <nav className="files-breadcrumb" aria-label="Path">
                    <span className="crumb" role="link" tabIndex={0} onClick={() => setPath("")}
                          onKeyDown={e => e.key === "Enter" && setPath("")}>root</span>
                    {parts.map((seg, i) => {
                        const to = parts.slice(0, i + 1).join("/");
                        return (
                            <React.Fragment key={to}>
                                <span className="crumb-sep">/</span>
                                <span className="crumb" role="link" tabIndex={0} onClick={() => setPath(to)}
                                      onKeyDown={e => e.key === "Enter" && setPath(to)}>{seg}</span>
                            </React.Fragment>
                        );
                    })}
                </nav>
                <button type="button" className="btn btn-secondary btn-sm" onClick={() => openBrowser()}>Browse files</button>
            </div>
            {error && <p className="settings-message error" role="alert">{error}</p>}
            <div className="files-scroll">
            <table className="files-table">
                <thead>
                    <tr><th>Name</th><th>Last commit</th><th className="files-age">Last update</th></tr>
                </thead>
                <tbody>
                    {path && (
                        <tr className="clickable" onClick={() => setPath(parts.slice(0, -1).join("/"))}>
                            <td colSpan={3}><span className="file-name">..</span></td>
                        </tr>
                    )}
                    {entries === null && <tr><td colSpan={3} className="settings-note">Loading…</td></tr>}
                    {entries && entries.length === 0 && !error && <tr><td colSpan={3} className="settings-note">This directory is empty.</td></tr>}
                    {entries?.map(e => (
                        <tr key={e.path} className={e.type === "submodule" ? "" : "clickable"} onClick={() => open(e)}>
                            <td>
                                <span className="file-name" role="link" tabIndex={0} onKeyDown={ev => ev.key === "Enter" && open(e)}>
                                    {entryIcon(e.type)}{e.name}
                                </span>
                                {e.type === "file" && e.size !== undefined && <span className="file-size">{formatSize(e.size)}</span>}
                            </td>
                            <td className="files-commit" title={e.commit ? `${e.commit.author} · ${e.commit.sha.slice(0, 8)}` : undefined}>
                                {e.commit?.subject}
                            </td>
                            <td className="files-age">{e.commit ? age(e.commit.date) : ""}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
            </div>
        </div>
    );
}

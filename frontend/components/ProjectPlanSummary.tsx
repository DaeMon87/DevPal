import * as React from "react";
import {useEffect, useState} from "react";
import {Link} from "react-router-dom";
import {api} from "../lib/api";
import {StatusBadge} from "./TaskStatus";
import type {Task} from "./TaskStatus";

const SHOWN = 3;

// The planning card on the project screen: a link to the notes and the latest tasks.
export default function ProjectPlanSummary({projectId}: {projectId: string}) {
    const [tasks, setTasks] = useState<Task[] | null>(null);
    const [total, setTotal] = useState(0);
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        setTasks(null);
        api(`/api/projects/${projectId}/tasks?limit=${SHOWN}`, "GET")
            .then(d => { setTasks(d.tasks); setTotal(d.total); setFailed(false); })
            .catch(() => setFailed(true));
    }, [projectId]);

    const plan = `/projects/${projectId}/plan`;
    return (
        <div className="card detail-card">
            <div className="card-header">
                <div>
                    <div className="card-title">Plan</div>
                    <div className="card-subtitle">Project notes and tasks</div>
                </div>
                <Link to={plan} className="btn btn-sm btn-secondary">Open plan</Link>
            </div>
            <div className="card-body">
                <p className="plan-notes-link"><Link to={plan}>Project notes →</Link></p>
                {failed ? <p className="muted">Could not load tasks.</p>
                    : tasks === null ? <p className="muted">Loading…</p>
                    : tasks.length === 0 ? <p className="muted">No tasks yet.</p>
                    : <>
                        <ul className="task-summary">
                            {tasks.map(t => (
                                <li key={t.id}>
                                    <StatusBadge status={t.status}/>
                                    <span className="task-summary-title" title={t.title}>{t.title}</span>
                                </li>
                            ))}
                        </ul>
                        {total > tasks.length && <p className="muted"><Link to={plan}>Showing the latest {tasks.length} of {total} tasks</Link></p>}
                    </>}
            </div>
        </div>
    );
}

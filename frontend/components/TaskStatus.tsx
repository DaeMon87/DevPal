import * as React from "react";

export type TaskStatus = "open" | "in_progress" | "completed" | "closed";
export interface Task {
    id: number; projectId: string; title: string; description: string; status: TaskStatus; createdAt: string; updatedAt: string;
}

export const TASK_STATUSES: {value: TaskStatus; label: string; cls: string}[] = [
    {value: "open", label: "Open", cls: "badge-info"},
    {value: "in_progress", label: "In progress", cls: "badge-warning"},
    {value: "completed", label: "Completed", cls: "badge-online"},
    {value: "closed", label: "Closed", cls: "badge-muted"},
];

export function StatusBadge({status}: {status: string}) {
    const s = TASK_STATUSES.find(x => x.value === status);
    return <span className={`badge ${s?.cls ?? "badge-muted"}`}>{s?.label ?? status}</span>;
}

export function StatusSelect({status, disabled, onChange, label}: {
    status: TaskStatus; disabled?: boolean; onChange: (s: TaskStatus) => void; label: string;
}) {
    return (
        <select className="form-input status-select" value={status} disabled={disabled} aria-label={label}
                onChange={e => onChange(e.target.value as TaskStatus)}>
            {TASK_STATUSES.map(s => <option key={s.value} value={s.value}>{s.label}</option>)}
        </select>
    );
}

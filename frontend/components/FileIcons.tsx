import * as React from "react";

export function FolderIcon() {
    return (
        <svg className="file-icon folder" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path fill="currentColor" d="M10 4H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-8l-2-2Z"/>
        </svg>
    );
}

export function FileIcon({kind = "file"}: {kind?: string}) {
    return (
        <svg className={"file-icon " + kind} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path fill="currentColor" d="M6 2a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8l-6-6H6Zm7 1.5L18.5 9H13V3.5Z"/>
        </svg>
    );
}

export const entryIcon = (type: string) => type === "dir" ? <FolderIcon/> : <FileIcon kind={type}/>;

export function formatSize(n: number): string {
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

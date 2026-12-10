import * as React from "react";
import {useEffect, useState} from "react";
import {api} from "../lib/api";

interface Refs { current: string; branches: string[]; tags: string[]; }

// Branch and tag picker for browsing a repository at a given ref.
export default function RefSelect(props: {projectId: string; value: string; onChange: (ref: string) => void; label?: string}) {
    const [refs, setRefs] = useState<Refs | null>(null);
    useEffect(() => {
        api(`/api/projects/${props.projectId}/refs`, "GET").then(setRefs).catch(() => setRefs({current: "", branches: [], tags: []}));
    }, [props.projectId]);

    const known = refs && (refs.branches.includes(props.value) || refs.tags.includes(props.value));
    return (
        <select className="form-input ref-select" aria-label={props.label ?? "Branch or tag"} value={props.value}
                onChange={e => props.onChange(e.target.value)}>
            {!known && <option value={props.value}>{props.value === "HEAD" ? `HEAD${refs?.current ? ` (${refs.current})` : ""}` : props.value}</option>}
            {!!refs?.branches.length && (
                <optgroup label="Branches">
                    {refs.branches.map(b => <option key={b} value={b}>{b}</option>)}
                </optgroup>
            )}
            {!!refs?.tags.length && (
                <optgroup label="Tags">
                    {refs.tags.map(t => <option key={"t:" + t} value={t}>{t}</option>)}
                </optgroup>
            )}
        </select>
    );
}

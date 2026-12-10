import * as React from "react";
import {useEffect, useState} from "react";

interface Health { status: string; version: string; }

export default function Dashboard() {
    const [health, setHealth] = useState<Health | null>(null);
    useEffect(() => {
        fetch("/api/health").then(r => r.json()).then(setHealth).catch(() => setHealth(null));
    }, []);
    return (
        <section className="section">
            <h1 className="section-title">Dashboard</h1>
            <div className="card card-holo">
                <div className="card-body">
                    Backend: {health ? `${health.status} (${health.version})` : "unreachable"}
                </div>
            </div>
        </section>
    );
}

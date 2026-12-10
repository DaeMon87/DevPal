import * as React from "react";
import * as ReactDOM from "react-dom/client";
import {BrowserRouter, Route, Routes} from "react-router-dom";
import AppLayout from "./components/AppLayout";
import Dashboard from "./pages/Dashboard";
import Projects from "./pages/Projects";
import ProjectDetail from "./pages/ProjectDetail";
import ProjectPlan from "./pages/ProjectPlan";
import ProjectBrowse from "./pages/ProjectBrowse";
import Pipelines from "./pages/Pipelines";
import Environments from "./pages/Environments";
import Settings from "./pages/Settings";
import Statistics from "./pages/Statistics";

ReactDOM.createRoot(document.querySelector("#application")!).render(
    <BrowserRouter>
        <Routes>
            <Route element={<AppLayout />}>
                <Route index element={<Dashboard />} />
                <Route path="/projects" element={<Projects />} />
                <Route path="/projects/:id" element={<ProjectDetail />} />
                <Route path="/projects/:id/plan" element={<ProjectPlan />} />
                <Route path="/projects/:id/browse" element={<ProjectBrowse />} />
                <Route path="/pipelines" element={<Pipelines />} />
                <Route path="/environments" element={<Environments />} />
                <Route path="/statistics" element={<Statistics />} />
                <Route path="/settings" element={<Settings />} />
            </Route>
        </Routes>
    </BrowserRouter>
);

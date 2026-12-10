import * as React from "react";
import {useEffect} from "react";
import {Outlet, useLocation, useNavigationType} from "react-router-dom";
import NavBar from "./NavBar";

// React Router keeps the scroll position between pages, so a page opened from far down another page
// would start part-way down. Start every new page at the top. Back and forward are left to the browser,
// and changes that only touch the query string (such as choosing a file in the browser) don't scroll.
function ScrollToTop() {
    const {pathname} = useLocation();
    const type = useNavigationType();
    useEffect(() => {
        if (type !== "POP") window.scrollTo(0, 0);
    }, [pathname]); // eslint-disable-line react-hooks/exhaustive-deps
    return null;
}

// Publishes the nav bar's real height as --nav-height, so sticky elements can sit just below it.
function useNavHeight() {
    useEffect(() => {
        const nav = document.querySelector<HTMLElement>(".site-nav");
        if (!nav) return;
        const set = () => document.documentElement.style.setProperty("--nav-height", `${nav.offsetHeight}px`);
        set();
        const observer = new ResizeObserver(set);
        observer.observe(nav);
        return () => observer.disconnect();
    }, []);
}

export default function AppLayout() {
    useNavHeight();
    return (
        <>
            <ScrollToTop />
            <NavBar />
            <main className="site-main">
                <Outlet />
            </main>
        </>
    );
}

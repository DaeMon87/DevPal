import * as React from "react";
import {NavLink, useLocation} from "react-router-dom";

function HomeIcon() {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path
                fill="currentColor"
                d="M12 3 3 10.2V21h6.5v-6h5V21H21V10.2L12 3Zm7 16.5h-3.5v-6h-7v6H5v-8.7L12 5.2l7 5.6v8.7Z"
            />
        </svg>
    );
}

function ProjectsIcon() {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path
                fill="currentColor"
                d="M10 4H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-8l-2-2Zm10 14H4V8h16v10Z"
            />
        </svg>
    );
}

function PipelinesIcon() {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path
                fill="currentColor"
                d="M3 5h6v6H3V5Zm12 0h6v6h-6V5ZM9 14h6v6H9v-6Zm-4-1.5h2V14h6v-1.5h2V14h-2v-.5H9V14H5v-1.5Zm1-1.5h2v2H6v-2Z"
            />
        </svg>
    );
}

function EnvironmentsIcon() {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path
                fill="currentColor"
                d="M4 4h16a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1Zm1 2v4h14V6H5Zm-1 8h16a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1Zm1 2v2h14v-2H5ZM7 7h2v2H7V7Zm0 9h2v2H7v-2Z"
            />
        </svg>
    );
}

function StatisticsIcon() {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path
                fill="currentColor"
                d="M4 19h16v2H4v-2Zm2-2h2V9H6v8Zm4 0h2V5h-2v12Zm4 0h2v-6h-2v6Zm4 0h2V7h-2v10Z"
            />
        </svg>
    );
}

function SettingsIcon() {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path
                fill="currentColor"
                d="M19.14 12.94c.04-.31.06-.63.06-.94s-.02-.63-.06-.94l2.03-1.58a.5.5 0 0 0 .12-.64l-1.92-3.32a.5.5 0 0 0-.6-.22l-2.39.96a7.07 7.07 0 0 0-1.63-.94l-.36-2.54A.5.5 0 0 0 13.9 2h-3.8a.5.5 0 0 0-.49.42l-.36 2.54c-.59.24-1.13.55-1.63.94l-2.39-.96a.5.5 0 0 0-.6.22L2.71 8.48a.5.5 0 0 0 .12.64l2.03 1.58c-.04.31-.06.63-.06.94s.02.63.06.94l-2.03 1.58a.5.5 0 0 0-.12.64l1.92 3.32c.14.24.43.34.68.22l2.39-.96c.5.39 1.04.7 1.63.94l.36 2.54c.05.24.25.42.49.42h3.8c.24 0 .44-.18.49-.42l.36-2.54c.59-.24 1.13-.55 1.63-.94l2.39.96c.25.1.54 0 .68-.22l1.92-3.32a.5.5 0 0 0-.12-.64l-2.03-1.58ZM12 15.5A3.5 3.5 0 1 1 12 8a3.5 3.5 0 0 1 0 7.5Z"
            />
        </svg>
    );
}

function MenuIcon({open}: {open: boolean}) {
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            {open ? (
                <path
                    fill="currentColor"
                    d="M18.3 5.71 12 12l6.3 6.29-1.41 1.42L10.59 13.4 4.3 19.71 2.89 18.3 9.17 12 2.89 5.71 4.3 4.29l6.29 6.3 6.29-6.3z"
                />
            ) : (
                <path
                    fill="currentColor"
                    d="M3 6h18v2H3V6zm0 5h18v2H3v-2zm0 5h18v2H3v-2z"
                />
            )}
        </svg>
    );
}

type TextLink = {
    to: string;
    label: string;
    icon: React.ReactNode;
    end?: boolean;
};

const homeLink: TextLink = {
    to: "/",
    label: "DevPal",
    icon: <HomeIcon />,
    end: true,
};

const textLinks: TextLink[] = [
    {to: "/projects", label: "Projects", icon: <ProjectsIcon />},
    {to: "/pipelines", label: "Pipelines", icon: <PipelinesIcon />},
    {to: "/environments", label: "Environments", icon: <EnvironmentsIcon />},
];

const iconLinks = [
    {to: "/statistics", label: "Statistics", icon: <StatisticsIcon />},
    {to: "/settings", label: "Settings", icon: <SettingsIcon />},
] as const;

function linkClassName(base: string) {
    return ({isActive}: {isActive: boolean}) =>
        `${base}${isActive ? " is-active" : ""}`;
}

function TextNavLabel({label, icon}: {label: string; icon: React.ReactNode}) {
    return (
        <>
            <span className="site-nav-link-icon">{icon}</span>
            <span className="site-nav-link-text">{label}</span>
        </>
    );
}

export default function NavBar() {
    const location = useLocation();
    const navRef = React.useRef<HTMLElement>(null);
    const measureRef = React.useRef<HTMLDivElement>(null);
    const menuRef = React.useRef<HTMLDivElement>(null);
    const [compact, setCompact] = React.useState(false);
    const [menuOpen, setMenuOpen] = React.useState(false);

    const updateCompactMode = React.useCallback(() => {
        const nav = navRef.current;
        const measure = measureRef.current;
        if (!nav || !measure) {
            return;
        }

        const needed = measure.scrollWidth;
        const available = nav.clientWidth;
        setCompact(needed > available);
    }, []);

    React.useLayoutEffect(() => {
        updateCompactMode();

        const nav = navRef.current;
        if (!nav || typeof ResizeObserver === "undefined") {
            window.addEventListener("resize", updateCompactMode);
            return () => window.removeEventListener("resize", updateCompactMode);
        }

        const observer = new ResizeObserver(() => updateCompactMode());
        observer.observe(nav);
        return () => observer.disconnect();
    }, [updateCompactMode]);

    React.useEffect(() => {
        setMenuOpen(false);
    }, [location.pathname]);

    React.useEffect(() => {
        if (!menuOpen) {
            return;
        }

        const onPointerDown = (event: MouseEvent) => {
            const target = event.target as Node;
            if (navRef.current?.contains(target)) {
                return;
            }
            setMenuOpen(false);
        };

        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape") {
                setMenuOpen(false);
            }
        };

        document.addEventListener("mousedown", onPointerDown);
        document.addEventListener("keydown", onKeyDown);
        return () => {
            document.removeEventListener("mousedown", onPointerDown);
            document.removeEventListener("keydown", onKeyDown);
        };
    }, [menuOpen]);

    React.useEffect(() => {
        if (!compact) {
            setMenuOpen(false);
        }
    }, [compact]);

    return (
        <nav ref={navRef} className={`site-nav${compact ? " is-compact" : ""}`} aria-label="Main">
            <div
                ref={measureRef}
                className="site-nav-measure"
                aria-hidden="true"
            >
                <span className="site-nav-link">
                    <TextNavLabel label={homeLink.label} icon={homeLink.icon} />
                </span>
                {textLinks.map((link) => (
                    <span key={link.to} className="site-nav-link">
                        <TextNavLabel label={link.label} icon={link.icon} />
                    </span>
                ))}
                <span className="site-nav-measure-spacer" />
                {iconLinks.map((link) => (
                    <span key={link.to} className="site-nav-icon-link">
                        {link.icon}
                    </span>
                ))}
            </div>

            <div className="site-nav-inner">
                <div className="site-nav-links">
                    <NavLink
                        to={homeLink.to}
                        end={homeLink.end}
                        className={linkClassName("site-nav-link")}
                    >
                        <TextNavLabel label={homeLink.label} icon={homeLink.icon} />
                    </NavLink>

                    {!compact && textLinks.map((link) => (
                        <NavLink
                            key={link.to}
                            to={link.to}
                            className={linkClassName("site-nav-link")}
                        >
                            <TextNavLabel label={link.label} icon={link.icon} />
                        </NavLink>
                    ))}
                </div>

                {!compact ? (
                    <div className="site-nav-icons">
                        {iconLinks.map((link) => (
                            <NavLink
                                key={link.to}
                                to={link.to}
                                aria-label={link.label}
                                title={link.label}
                                className={linkClassName("site-nav-icon-link")}
                            >
                                {link.icon}
                            </NavLink>
                        ))}
                    </div>
                ) : (
                    <button
                        type="button"
                        className={`site-nav-burger${menuOpen ? " is-open" : ""}`}
                        aria-label={menuOpen ? "Close menu" : "Open menu"}
                        aria-expanded={menuOpen}
                        aria-controls="site-nav-menu"
                        onClick={() => setMenuOpen((open) => !open)}
                    >
                        <MenuIcon open={menuOpen} />
                    </button>
                )}
            </div>

            {compact ? (
                <div
                    ref={menuRef}
                    id="site-nav-menu"
                    className={`site-nav-menu${menuOpen ? " is-open" : ""}`}
                    role="menu"
                    aria-hidden={!menuOpen}
                >
                    <div className="site-nav-menu-panel">
                        <div className="site-nav-menu-inner">
                            {textLinks.map((link) => (
                                <NavLink
                                    key={link.to}
                                    to={link.to}
                                    role="menuitem"
                                    tabIndex={menuOpen ? 0 : -1}
                                    className={linkClassName("site-nav-menu-link")}
                                >
                                    <span className="site-nav-menu-icon">{link.icon}</span>
                                    {link.label}
                                </NavLink>
                            ))}
                            <div className="site-nav-menu-divider" />
                            {iconLinks.map((link) => (
                                <NavLink
                                    key={link.to}
                                    to={link.to}
                                    role="menuitem"
                                    tabIndex={menuOpen ? 0 : -1}
                                    className={linkClassName("site-nav-menu-link site-nav-menu-link-icon")}
                                >
                                    <span className="site-nav-menu-icon">{link.icon}</span>
                                    {link.label}
                                </NavLink>
                            ))}
                        </div>
                    </div>
                </div>
            ) : null}
        </nav>
    );
}

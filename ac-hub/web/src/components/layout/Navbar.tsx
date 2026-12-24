import { useState } from "react";
import { NavLink } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Activity, Award, ExternalLink, Menu, Moon, ShieldCheck, Sun, Users, X } from "lucide-react";
import { api, IS_MOCK } from "@/api/client";
import type { CruiseStatus, ServerInfo } from "@/api/types";
import { cn } from "@/lib/cn";
import { useTheme } from "@/lib/theme";
import { Badge } from "@/components/ui/Badge";

const NAV_ITEMS = [
  { to: "/", label: "实时", icon: Activity, end: true },
  { to: "/leaderboard", label: "圈速榜", icon: Award, end: false },
  { to: "/drivers", label: "车手", icon: Users, end: false },
  { to: "/admin", label: "管理", icon: ShieldCheck, end: false },
];

function safeAccentHex(raw?: string, fallback = "#007a4d"): string {
  const trimmed = (raw ?? "").trim();
  return /^#[0-9a-fA-F]{6}$/.test(trimmed) ? trimmed : fallback;
}

function cruiseRoutePath(item: CruiseStatus): string {
  const id = (item.id ?? "shutoko").trim().toLowerCase();
  if (id === "" || id === "shutoko") return "/shutoko";
  if (id === "akina") return "/akina";
  return `/cruise/${encodeURIComponent(id)}`;
}

function resolveEnabledCruises(info?: ServerInfo): CruiseStatus[] {
  if (info?.cruises && info.cruises.length > 0) {
    return info.cruises.filter((c) => c.enabled);
  }
  if (info?.cruise?.enabled) {
    return [
      {
        id: "shutoko",
        navBadge: "C1",
        navLabel: "SHUTOKO",
        accent: "#007a4d",
        ...info.cruise,
      },
    ];
  }
  return [];
}

export function Navbar({ wsConnected }: { wsConnected: boolean }) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const { theme, toggleTheme } = useTheme();

  const { data: serverInfo } = useQuery({
    queryKey: ["server-info"],
    queryFn: api.getServerInfo,
    refetchInterval: 15000,
  });

  const joinUrl = serverInfo?.joinUrl?.trim() || "";
  const cruises = resolveEnabledCruises(serverInfo);
  const udpOk = serverInfo?.udpConnected ?? false;
  const themeLabel = theme === "dark" ? "切换白天模式" : "切换夜间模式";

  return (
    <header
      className="sticky top-0 z-40 border-b border-[var(--border-subtle)] backdrop-blur-md"
      style={{ backgroundColor: "var(--nav-bg)" }}
    >
      <div className="mx-auto flex h-14 max-w-[1980px] items-center justify-between px-3 sm:px-6">
        <div className="flex items-center gap-2.5 xl:gap-5 min-w-0">
          <div className="flex items-center gap-2 sm:gap-2.5 shrink-0">
            <div className="ds-masthead ds-masthead--red ac-masthead">
              <a href="https://nosleeplu.com/" className="ds-home" aria-label="Home">
                <svg viewBox="0 0 88 76" aria-hidden="true">
                  <path d="M36 36 C 46 20, 62 24, 54 42" fill="none" stroke="#111115" strokeWidth="5" strokeLinecap="round" />
                  <g className="cube-pink">
                    <polygon points="28,6 50,16 28,27 6,16" fill="#FF8AC0" stroke="#111115" strokeWidth="3.5" strokeLinejoin="round" />
                    <polygon points="6,16 28,27 28,51 6,40" fill="#FF4D9D" stroke="#111115" strokeWidth="3.5" strokeLinejoin="round" />
                    <polygon points="28,27 50,16 50,40 28,51" fill="#E0247A" stroke="#111115" strokeWidth="3.5" strokeLinejoin="round" />
                  </g>
                  <g className="cube-cyan">
                    <polygon points="58,25 80,35 58,46 36,35" fill="#7CEBFF" stroke="#111115" strokeWidth="3.5" strokeLinejoin="round" />
                    <polygon points="36,35 58,46 58,70 36,59" fill="#00D2FF" stroke="#111115" strokeWidth="3.5" strokeLinejoin="round" />
                    <polygon points="58,46 80,35 80,59 58,70" fill="#009FCC" stroke="#111115" strokeWidth="3.5" strokeLinejoin="round" />
                  </g>
                </svg>
              </a>
              <NavLink to="/" className="ds-masthead-lockup ac-masthead-link">
                <span className="ds-masthead-wordmark">AC HUB</span>
                <span className="ds-kessoku-bars" aria-hidden="true">
                  <span />
                  <span />
                  <span />
                  <span />
                </span>
              </NavLink>
            </div>
            <span
              title={wsConnected ? "实时 WS 已连接" : udpOk ? "UDP 在线" : "等待连接"}
              className="flex items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-xs font-medium text-[var(--text-secondary)] shrink-0"
            >
              <span
                className={cn(
                  "h-2 w-2 rounded-full",
                  wsConnected
                    ? "bg-[#22c55e] shadow-[0_0_8px_#22c55e]"
                    : udpOk
                      ? "bg-[#eab308]"
                      : "bg-[var(--text-muted)]"
                )}
              />
              <span className="hidden xl:inline">{wsConnected ? "LIVE" : udpOk ? "UDP" : "OFFLINE"}</span>
            </span>
            {IS_MOCK && <Badge variant="purple" className="hidden xl:inline-flex">MOCK</Badge>}
          </div>

          <nav className="hidden lg:flex items-center gap-1">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) =>
                    cn(
                      "inline-flex items-center gap-1.5 rounded-md px-2 xl:px-3 py-1.5 text-sm font-medium whitespace-nowrap shrink-0 transition-colors",
                      isActive
                        ? "bg-[var(--bg-elevated)] text-[color:var(--text-primary)] border border-[var(--border-strong)]"
                        : "text-[color:var(--text-muted)] hover:bg-[var(--bg-surface)] hover:text-[color:var(--text-primary)] border border-transparent"
                    )
                  }
                >
                  <Icon className="size-4 text-[#e10600]" />
                  {item.label}
                </NavLink>
              );
            })}
            {cruises.map((item) => {
              const to = cruiseRoutePath(item);
              const badge = (item.navBadge ?? "").trim() || "C1";
              const label = (item.navLabel ?? "").trim() || "SHUTOKO";
              const accent = safeAccentHex(item.accent, "#007a4d");
              return (
                <NavLink
                  key={item.id || to}
                  to={to}
                  className={({ isActive }) =>
                    cn(
                      "inline-flex items-center gap-1.5 rounded-md px-2 xl:px-3 py-1.5 text-sm font-medium whitespace-nowrap shrink-0 transition-colors",
                      isActive
                        ? "bg-[var(--bg-elevated)] text-[color:var(--text-primary)] border border-[var(--border-strong)]"
                        : "text-[color:var(--text-muted)] hover:bg-[var(--bg-surface)] hover:text-[color:var(--text-primary)] border border-transparent"
                    )
                  }
                >
                  <span
                    className={cn(
                      "inline-flex items-center justify-center rounded border px-1.5 py-0.5 text-xs font-extrabold leading-none tracking-tight text-white tabular-telemetry shrink-0",
                      item.online
                        ? "border-white/25 shadow-xs"
                        : "border-[var(--border-subtle)] bg-[var(--text-muted)]"
                    )}
                    style={item.online ? { backgroundColor: accent } : undefined}
                  >
                    {badge}
                  </span>
                  <span className="font-bold tracking-wide">{label}</span>
                  <span className="tabular-telemetry text-sm font-semibold text-[color:var(--text-secondary)]">
                    {item.online ? `${item.connectedDrivers}/${item.maxClients || 16}` : "—"}
                  </span>
                </NavLink>
              );
            })}
          </nav>
        </div>

        <div className="flex items-center gap-1.5 sm:gap-2 shrink-0">
          {serverInfo && (
            <span className="hidden xl:inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)] mr-1">
              <span className="tabular-telemetry text-[var(--text-primary)] font-medium">
                {serverInfo.connectedDrivers}/{serverInfo.maxClients}
              </span>
              <span>在线</span>
            </span>
          )}

          <button
            type="button"
            onClick={toggleTheme}
            title={themeLabel}
            aria-label={themeLabel}
            className="inline-flex h-8 sm:h-9 w-8 sm:w-9 shrink-0 items-center justify-center rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors cursor-pointer"
          >
            {theme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </button>

          {joinUrl ? (
            <a
              href={joinUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-8 sm:h-9 items-center gap-1.5 rounded-md bg-[#e10600] px-2.5 sm:px-3 text-xs sm:text-sm font-semibold whitespace-nowrap shrink-0 text-white shadow-sm shadow-[#e10600]/30 transition-colors hover:bg-[#ff1e17]"
            >
              <span>进入服务器</span>
              <ExternalLink className="h-3.5 w-3.5 shrink-0" />
            </a>
          ) : (
            <button
              type="button"
              disabled
              title="服务器未配置 joinUrl"
              className="inline-flex h-8 sm:h-9 items-center gap-1.5 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 sm:px-3 text-xs sm:text-sm font-medium whitespace-nowrap shrink-0 text-[var(--text-muted)] cursor-not-allowed"
            >
              <span>进入服务器</span>
            </button>
          )}

          <button
            type="button"
            aria-label="打开导航菜单"
            onClick={() => setDrawerOpen((v) => !v)}
            className="inline-flex lg:hidden h-9 w-9 items-center justify-center rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer"
          >
            {drawerOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
          </button>
        </div>
      </div>

      {/* Mobile / Compact Drawer Menu */}
      {drawerOpen && (
        <div className="lg:hidden border-t border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-3 space-y-1">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                onClick={() => setDrawerOpen(false)}
                className={({ isActive }) =>
                  cn(
                    "flex items-center gap-2.5 rounded-md px-3 py-2.5 text-sm font-medium transition-colors",
                    isActive
                      ? "bg-[var(--bg-elevated)] text-[var(--text-primary)] border border-[var(--border-strong)]"
                      : "text-[var(--text-secondary)] hover:bg-[var(--bg-surface)]"
                  )
                }
              >
                <Icon className="size-4 text-[#e10600]" />
                {item.label}
              </NavLink>
            );
          })}
          {cruises.map((item) => {
            const to = cruiseRoutePath(item);
            const badge = (item.navBadge ?? "").trim() || "C1";
            const label = (item.navLabel ?? "").trim() || "SHUTOKO";
            const accent = safeAccentHex(item.accent, "#007a4d");
            return (
              <NavLink
                key={item.id || to}
                to={to}
                onClick={() => setDrawerOpen(false)}
                className={({ isActive }) =>
                  cn(
                    "flex items-center justify-between rounded-md px-3 py-2.5 text-sm font-medium transition-colors",
                    isActive
                      ? "bg-[var(--bg-elevated)] text-[color:var(--text-primary)] border border-[var(--border-strong)]"
                      : "text-[color:var(--text-secondary)] hover:bg-[var(--bg-surface)]"
                  )
                }
              >
                <span className="inline-flex items-center gap-2">
                  <span
                    className={cn(
                      "inline-flex items-center justify-center rounded border px-1.5 py-0.5 text-xs font-extrabold leading-none tracking-tight text-white tabular-telemetry shrink-0",
                      item.online
                        ? "border-white/25"
                        : "border-[var(--border-subtle)] bg-[var(--text-muted)]"
                    )}
                    style={item.online ? { backgroundColor: accent } : undefined}
                  >
                    {badge}
                  </span>
                  <span className="font-bold tracking-wide">{label}</span>
                </span>
                <span className="tabular-telemetry text-sm font-semibold text-[color:var(--text-secondary)]">
                  {item.online ? `${item.connectedDrivers}/${item.maxClients || 16}` : "—"}
                </span>
              </NavLink>
            );
          })}
          <button
            type="button"
            onClick={() => {
              toggleTheme();
              setDrawerOpen(false);
            }}
            className="flex w-full items-center gap-2.5 rounded-md px-3 py-2.5 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-surface)] transition-colors cursor-pointer"
          >
            {theme === "dark" ? (
              <Sun className="size-4 text-[#e10600]" />
            ) : (
              <Moon className="size-4 text-[#e10600]" />
            )}
            <span>{themeLabel}</span>
          </button>
          {serverInfo && (
            <div className="mt-2 flex items-center justify-between rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2 text-xs text-[var(--text-secondary)]">
              <span className="truncate max-w-[12.5rem]">{serverInfo.serverName}</span>
              <span className="tabular-telemetry text-[var(--text-primary)]">
                {serverInfo.connectedDrivers}/{serverInfo.maxClients} 在线
              </span>
            </div>
          )}
        </div>
      )}
    </header>
  );
}

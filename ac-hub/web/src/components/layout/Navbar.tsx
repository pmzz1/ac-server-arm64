import { useState } from "react";
import { NavLink } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Activity, Award, ExternalLink, Menu, ShieldCheck, Users, X } from "lucide-react";
import { api, IS_MOCK } from "@/api/client";
import { cn } from "@/lib/cn";
import { Badge } from "@/components/ui/Badge";

const NAV_ITEMS = [
  { to: "/", label: "Live", icon: Activity, end: true },
  { to: "/leaderboard", label: "Leaderboard", icon: Award, end: false },
  { to: "/drivers", label: "Drivers", icon: Users, end: false },
  { to: "/admin", label: "Admin", icon: ShieldCheck, end: false },
];

export function Navbar({ wsConnected }: { wsConnected: boolean }) {
  const [drawerOpen, setDrawerOpen] = useState(false);

  const { data: serverInfo } = useQuery({
    queryKey: ["server-info"],
    queryFn: api.getServerInfo,
    refetchInterval: 15000,
  });

  const joinUrl = serverInfo?.joinUrl?.trim() || "";
  const udpOk = serverInfo?.udpConnected ?? false;

  return (
    <header className="sticky top-0 z-40 border-b border-[#26262b] bg-[#0a0a0b]/95 backdrop-blur-md">
      <div className="mx-auto flex h-14 max-w-[1800px] items-center justify-between px-3 sm:px-6">
        <div className="flex items-center gap-4 lg:gap-6">
          <NavLink to="/" className="flex items-center gap-2.5 group">
            <span className="flex h-7 w-7 items-center justify-center rounded bg-[#e10600] text-xs font-extrabold tracking-tighter text-white shadow-sm shadow-[#e10600]/30">
              AC
            </span>
            <div className="flex items-center gap-2">
              <span className="text-sm sm:text-base font-bold tracking-tight text-white">AC HUB</span>
              <span
                title={wsConnected ? "实时 WS 已连接" : udpOk ? "UDP 在线" : "等待连接"}
                className="flex items-center gap-1.5 rounded-full border border-[#26262b] bg-[#131316] px-2 py-0.5 text-xs font-medium text-zinc-300"
              >
                <span
                  className={cn(
                    "h-2 w-2 rounded-full",
                    wsConnected
                      ? "bg-[#22c55e] shadow-[0_0_8px_#22c55e]"
                      : udpOk
                        ? "bg-[#eab308]"
                        : "bg-zinc-500"
                  )}
                />
                <span className="hidden sm:inline">{wsConnected ? "LIVE" : udpOk ? "UDP" : "OFFLINE"}</span>
              </span>
              {IS_MOCK && <Badge variant="purple">MOCK</Badge>}
            </div>
          </NavLink>

          <nav className="hidden md:flex items-center gap-1">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) =>
                    cn(
                      "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors",
                      isActive
                        ? "bg-[#1a1a20] text-white border border-[#2e2e36]"
                        : "text-zinc-400 hover:bg-[#131316] hover:text-zinc-100 border border-transparent"
                    )
                  }
                >
                  <Icon className="size-4 text-[#e10600]" />
                  {item.label}
                </NavLink>
              );
            })}
          </nav>
        </div>

        <div className="flex items-center gap-2">
          {serverInfo && (
            <span className="hidden xl:inline-flex items-center gap-1.5 text-xs text-zinc-300 mr-1">
              <span className="tabular-telemetry text-zinc-100 font-medium">
                {serverInfo.connectedDrivers}/{serverInfo.maxClients}
              </span>
              <span>在线</span>
            </span>
          )}

          {joinUrl ? (
            <a
              href={joinUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-8 sm:h-9 items-center gap-1.5 rounded-md bg-[#e10600] px-3 text-xs sm:text-sm font-semibold text-white shadow-sm shadow-[#e10600]/30 transition-colors hover:bg-[#ff1e17]"
            >
              <span>Join Server</span>
              <ExternalLink className="h-3.5 w-3.5" />
            </a>
          ) : (
            <button
              type="button"
              disabled
              title="服务器未配置 joinUrl"
              className="inline-flex h-8 sm:h-9 items-center gap-1.5 rounded-md border border-[#26262b] bg-[#131316] px-3 text-xs sm:text-sm font-medium text-zinc-400 cursor-not-allowed"
            >
              <span>Join Server</span>
            </button>
          )}

          <button
            type="button"
            aria-label="打开导航菜单"
            onClick={() => setDrawerOpen((v) => !v)}
            className="inline-flex md:hidden h-9 w-9 items-center justify-center rounded-md border border-[#26262b] bg-[#131316] text-zinc-200 hover:bg-[#1a1a20] cursor-pointer"
          >
            {drawerOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
          </button>
        </div>
      </div>

      {/* 375px Mobile Drawer Menu */}
      {drawerOpen && (
        <div className="md:hidden border-t border-[#26262b] bg-[#0e0e11] px-3 py-3 space-y-1">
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
                      ? "bg-[#1a1a20] text-white border border-[#2e2e36]"
                      : "text-zinc-300 hover:bg-[#131316]"
                  )
                }
              >
                <Icon className="size-4 text-[#e10600]" />
                {item.label}
              </NavLink>
            );
          })}
          {serverInfo && (
            <div className="mt-2 flex items-center justify-between rounded-md border border-[#26262b] bg-[#131316] px-3 py-2 text-xs text-zinc-300">
              <span className="truncate max-w-[12.5rem]">{serverInfo.serverName}</span>
              <span className="tabular-telemetry text-zinc-100">
                {serverInfo.connectedDrivers}/{serverInfo.maxClients} 在线
              </span>
            </div>
          )}
        </div>
      )}
    </header>
  );
}

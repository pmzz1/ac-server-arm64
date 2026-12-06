import { NavLink, Route, Routes } from "react-router-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  Bell,
  FileCog,
  HardDriveUpload,
  ListOrdered,
  LogOut,
  ShieldCheck,
  Sliders,
} from "lucide-react";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import { Button } from "@/components/ui/Button";
import { Badge } from "@/components/ui/Badge";
import { LoginView } from "@/pages/admin/LoginView";
import { OverviewTab } from "@/pages/admin/OverviewTab";
import { ConfigTab } from "@/pages/admin/ConfigTab";
import { EntryListTab } from "@/pages/admin/EntryListTab";
import { ContentTab } from "@/pages/admin/ContentTab";
import { NotifiersTab } from "@/pages/admin/NotifiersTab";
import { SettingsTab } from "@/pages/admin/SettingsTab";

const ADMIN_TABS = [
  { to: "/admin", label: "Overview", icon: Activity, end: true },
  { to: "/admin/config", label: "Event", icon: FileCog, end: false },
  { to: "/admin/entrylist", label: "Entry List", icon: ListOrdered, end: false },
  { to: "/admin/content", label: "Content", icon: HardDriveUpload, end: false },
  { to: "/admin/notifiers", label: "Notifications", icon: Bell, end: false },
  { to: "/admin/settings", label: "Settings", icon: Sliders, end: false },
];

export function AdminLayout() {
  useDocumentTitle("Admin");
  const queryClient = useQueryClient();

  const {
    data: authMe,
    isLoading: authLoading,
    isError: authError,
    refetch: refetchAuth,
  } = useQuery({
    queryKey: ["auth-me"],
    queryFn: api.getMe,
    retry: false,
  });

  const isAuthed = Boolean(authMe?.authenticated) && !authError;

  const { data: status } = useQuery({
    queryKey: ["admin-server-status"],
    queryFn: api.getServerStatus,
    enabled: isAuthed,
  });

  const handleLogout = async () => {
    await api.logout().catch(() => {});
    queryClient.invalidateQueries({ queryKey: ["auth-me"] });
    refetchAuth();
  };

  if (authLoading) {
    return <div className="py-16 text-center text-sm text-zinc-300">正在校验管理员会话...</div>;
  }

  if (!isAuthed) {
    return (
      <LoginView
        onSuccess={() => {
          queryClient.invalidateQueries({ queryKey: ["auth-me"] });
          refetchAuth();
        }}
      />
    );
  }

  const managed = status?.managed ?? false;

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-2.5">
          <ShieldCheck className="h-5 w-5 text-[#e10600]" />
          <h1 className="text-lg sm:text-xl font-bold text-white">Admin</h1>
          <Badge variant="outline">{authMe?.username}</Badge>
        </div>
        <Button size="sm" variant="outline" onClick={handleLogout}>
          <LogOut className="h-3.5 w-3.5" /> 退出
        </Button>
      </div>

      {/* Read-Only Observer Mode Notice */}
      {status && !managed && (
        <div className="flex items-start gap-2.5 rounded-lg border border-[#eab308]/40 bg-[#eab308]/10 px-4 py-3 text-sm text-[#fde047] leading-relaxed">
          <AlertTriangle className="size-4 shrink-0 mt-1 text-[#eab308]" />
          <span>
            当前处于只读观察模式，启停与预设写入已锁定，广播、踢人与会话切换仍可直接生效。
          </span>
        </div>
      )}

      {/* Sub-navigation tabs (scrollable on 375px) */}
      <nav className="flex items-center gap-1 overflow-x-auto rounded-lg border border-[#26262b] bg-[#0e0e11] p-1">
        {ADMIN_TABS.map((tab) => {
          const Icon = tab.icon;
          return (
            <NavLink
              key={tab.to}
              to={tab.to}
              end={tab.end}
              className={({ isActive }) =>
                cn(
                  "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium whitespace-nowrap transition-colors",
                  isActive
                    ? "bg-[#1e1e24] text-white border border-[#32323b]"
                    : "text-zinc-400 hover:text-zinc-200 border border-transparent"
                )
              }
            >
              <Icon className="size-4 text-[#e10600]" />
              {tab.label}
            </NavLink>
          );
        })}
      </nav>

      <Routes>
        <Route index element={<OverviewTab />} />
        <Route path="config" element={<ConfigTab managed={managed} />} />
        <Route path="entrylist" element={<EntryListTab />} />
        <Route path="content" element={<ContentTab />} />
        <Route path="notifiers" element={<NotifiersTab />} />
        <Route path="settings" element={<SettingsTab />} />
      </Routes>
    </div>
  );
}

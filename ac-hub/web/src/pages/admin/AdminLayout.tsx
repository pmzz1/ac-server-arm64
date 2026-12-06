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
  { to: "/admin", label: "概览与控制", icon: Activity, end: true },
  { to: "/admin/config", label: "赛事配置", icon: FileCog, end: false },
  { to: "/admin/entrylist", label: "Entry List", icon: ListOrdered, end: false },
  { to: "/admin/content", label: "内容分块上传", icon: HardDriveUpload, end: false },
  { to: "/admin/notifiers", label: "推送通知", icon: Bell, end: false },
  { to: "/admin/settings", label: "设置与作废", icon: Sliders, end: false },
];

export function AdminLayout() {
  useDocumentTitle("管理面板");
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
    return <div className="py-16 text-center text-sm text-zinc-400">正在校验管理员会话...</div>;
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
    <div className="space-y-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-2.5">
          <ShieldCheck className="h-5 w-5 text-[#e10600]" />
          <h1 className="text-lg sm:text-xl font-bold text-white">AC Hub 管理控制台</h1>
          <Badge variant="outline">已登录: {authMe?.username}</Badge>
        </div>
        <Button size="sm" variant="outline" onClick={handleLogout}>
          <LogOut className="h-3.5 w-3.5" /> 退出登录
        </Button>
      </div>

      {/* Phase A Read-Only Observer Mode Notice */}
      {status && !managed && (
        <div className="flex items-start gap-2.5 rounded-lg border border-[#eab308]/40 bg-[#eab308]/10 px-4 py-3 text-xs sm:text-sm text-[#fde047]">
          <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5 text-[#eab308]" />
          <div>
            <span className="font-semibold">Phase A 只读观察模式：</span>
            当前未启用进程托管（<code className="font-mono">managed: false</code>），服务器启停、重启与预设应用写入配置已锁定（后端返回 409）。聊天广播、踢出玩家、切换/重开会话仍可通过实时 UDP 插件直接生效。
          </div>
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
                  "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs sm:text-sm font-medium whitespace-nowrap transition-colors",
                  isActive
                    ? "bg-[#1e1e24] text-white border border-[#32323b]"
                    : "text-zinc-400 hover:text-zinc-200 border border-transparent"
                )
              }
            >
              <Icon className="h-3.5 w-3.5 text-[#e10600]" />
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

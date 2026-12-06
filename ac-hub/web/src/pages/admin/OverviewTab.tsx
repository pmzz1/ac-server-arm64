import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Play,
  RotateCw,
  Send,
  Server,
  SkipForward,
  Square,
  Terminal,
  Trash2,
  UserX,
  Users,
} from "lucide-react";
import { api } from "@/api/client";
import { connectAdminLogsWs } from "@/api/ws";
import { formatDurationSec } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input, Select } from "@/components/ui/FormControls";

export function OverviewTab() {
  const queryClient = useQueryClient();
  const [chatTarget, setChatTarget] = useState<string>("all");
  const [chatMessage, setChatMessage] = useState("");
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);
  const [logs, setLogs] = useState<string[]>([]);
  const [logsConnected, setLogsConnected] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const logBoxRef = useRef<HTMLDivElement | null>(null);

  const { data: status } = useQuery({
    queryKey: ["admin-server-status"],
    queryFn: api.getServerStatus,
    refetchInterval: 5000,
  });

  const { data: live } = useQuery({
    queryKey: ["live-state"],
    queryFn: api.getLiveState,
    refetchInterval: 4000,
  });

  useEffect(() => {
    const handle = connectAdminLogsWs(
      (line) => {
        setLogs((prev) => [...prev.slice(-249), line]);
      },
      setLogsConnected
    );
    return () => handle.close();
  }, []);

  useEffect(() => {
    if (autoScroll && logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [logs, autoScroll]);

  const notify = (ok: boolean, text: string) => {
    setFeedback({ ok, text });
    window.setTimeout(() => setFeedback(null), 4000);
  };

  const processAction = useMutation({
    mutationFn: (action: "start" | "stop" | "restart") => {
      if (action === "start") return api.startServer();
      if (action === "stop") return api.stopServer();
      return api.restartServer();
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-server-status"] });
      notify(true, "进程控制指令已下发");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "操作失败"),
  });

  const nextSessMutation = useMutation({
    mutationFn: api.nextSession,
    onSuccess: () => notify(true, "已切换到下一会话"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "切换失败"),
  });

  const restartSessMutation = useMutation({
    mutationFn: api.restartSession,
    onSuccess: () => notify(true, "已重开当前会话"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "重开失败"),
  });

  const chatMutation = useMutation({
    mutationFn: () => {
      const carId = chatTarget === "all" ? null : Number(chatTarget);
      return api.sendChat(carId, chatMessage.trim());
    },
    onSuccess: () => {
      setChatMessage("");
      notify(true, "消息已发送");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "发送失败"),
  });

  const kickMutation = useMutation({
    mutationFn: (carId: number) => api.kickDriver(carId),
    onSuccess: () => notify(true, "已踢出目标车手"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "踢人失败"),
  });

  const managed = status?.managed ?? false;
  const connectedCars = (live?.cars ?? []).filter((c) => c.connected);

  return (
    <div className="space-y-5">
      {feedback && (
        <div
          className="rounded-md border px-4 py-2.5 text-sm font-medium leading-relaxed"
          style={{
            backgroundColor: feedback.ok ? "var(--alert-ok-bg)" : "var(--alert-err-bg)",
            borderColor: feedback.ok ? "var(--alert-ok-border)" : "var(--alert-err-border)",
            color: feedback.ok ? "var(--alert-ok-text)" : "var(--alert-err-text)",
          }}
        >
          {feedback.text}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        {/* Process Control */}
        <Card className="lg:col-span-5">
          <CardHeader>
            <div className="flex items-center gap-2">
              <Server className="size-4 text-[#e10600]" />
              <CardTitle>服务器进程</CardTitle>
            </div>
            <Badge variant={managed ? "green" : "yellow"}>
              {managed ? "托管模式" : "观察模式"}
            </Badge>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid grid-cols-2 gap-3">
              <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3">
                <div className="text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                  状态
                </div>
                <div className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
                  {status?.running ? "运行中" : "外部托管"}
                </div>
              </div>
              <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3">
                <div className="text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                  PID / 重启次数
                </div>
                <div className="mt-1 tabular-telemetry text-sm font-semibold text-[var(--text-primary)]">
                  {status?.pid || "—"}
                  <span className="text-[var(--text-muted)]"> / </span>
                  {status?.restarts ?? 0}
                </div>
              </div>
              <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3 col-span-2">
                <div className="text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                  运行时长
                </div>
                <div className="mt-1 tabular-telemetry text-sm font-semibold text-[var(--text-primary)]">
                  {formatDurationSec(status?.uptimeSec ?? 0)}
                </div>
              </div>
            </div>

            {status?.lastError && (
              <div
                className="rounded border p-2.5 text-sm leading-relaxed"
                style={{
                  backgroundColor: "var(--alert-err-bg)",
                  borderColor: "var(--alert-err-border)",
                  color: "var(--alert-err-text)",
                }}
              >
                最近错误: {status.lastError}
              </div>
            )}

            <div className="flex flex-wrap gap-2">
              <Button
                variant="primary"
                size="sm"
                disabled={!managed || processAction.isPending}
                title={!managed ? "只读观察模式下已锁定进程启停" : undefined}
                onClick={() => processAction.mutate("start")}
              >
                <Play className="h-3.5 w-3.5" /> 启动
              </Button>
              <Button
                variant="danger"
                size="sm"
                disabled={!managed || processAction.isPending}
                title={!managed ? "只读观察模式下已锁定进程启停" : undefined}
                onClick={() => processAction.mutate("stop")}
              >
                <Square className="h-3.5 w-3.5" /> 停止
              </Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={!managed || processAction.isPending}
                title={!managed ? "只读观察模式下已锁定进程启停" : undefined}
                onClick={() => processAction.mutate("restart")}
              >
                <RotateCw className="h-3.5 w-3.5" /> 重启
              </Button>
            </div>
          </CardContent>
        </Card>

        {/* Live Plugin Control */}
        <Card className="lg:col-span-7">
          <CardHeader className="flex-wrap">
            <div className="flex items-center gap-2">
              <SkipForward className="size-4 text-[#e10600]" />
              <CardTitle>会话控制</CardTitle>
            </div>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={nextSessMutation.isPending}
                onClick={() => nextSessMutation.mutate()}
              >
                <SkipForward className="h-3.5 w-3.5" /> 下一会话
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={restartSessMutation.isPending}
                onClick={() => restartSessMutation.mutate()}
              >
                <RotateCw className="h-3.5 w-3.5" /> 重开
              </Button>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!chatMessage.trim()) return;
                chatMutation.mutate();
              }}
              className="flex flex-col sm:flex-row gap-2"
            >
              <Select
                value={chatTarget}
                onChange={(e) => setChatTarget(e.target.value)}
                className="sm:w-44"
              >
                <option value="all">广播给所有车手</option>
                {connectedCars.map((c) => (
                  <option key={c.carId} value={String(c.carId)}>
                    私聊 #{c.carId} {c.driverName}
                  </option>
                ))}
              </Select>
              <Input
                value={chatMessage}
                onChange={(e) => setChatMessage(e.target.value)}
                placeholder="输入服务器公告或私聊内容..."
                className="flex-1"
              />
              <Button type="submit" variant="primary" disabled={chatMutation.isPending || !chatMessage.trim()}>
                <Send className="h-3.5 w-3.5" /> 发送
              </Button>
            </form>

            <div>
              <div className="mb-2 flex items-center gap-2 text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                <span>在线车手</span>
                <CountPill count={connectedCars.length} />
              </div>
              {connectedCars.length === 0 ? (
                <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)]">
                  <EmptyState
                    icon={Users}
                    title="暂无在线车手"
                    description="车手进入服务器后可在此执行踢出操作。"
                    className="py-6"
                  />
                </div>
              ) : (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 max-h-48 overflow-y-auto">
                  {connectedCars.map((c) => (
                    <div
                      key={c.carId}
                      className="flex items-center justify-between gap-2 rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5 text-sm"
                    >
                      <div className="min-w-0">
                        <div className="font-semibold text-[var(--text-primary)] truncate">
                          #{c.carId} {c.driverName}
                        </div>
                        <div className="text-xs text-[var(--text-muted)] truncate">
                          {c.carName || c.carModel}
                        </div>
                      </div>
                      <Button
                        size="sm"
                        variant="danger"
                        disabled={kickMutation.isPending}
                        onClick={() => kickMutation.mutate(c.carId)}
                      >
                        <UserX className="h-3.5 w-3.5" /> 踢出
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Live WebSocket Terminal Logs */}
      <Card className="overflow-hidden">
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Terminal className="size-4 text-[#e10600]" />
            <CardTitle>实时日志</CardTitle>
            <Badge variant={logsConnected ? "green" : "yellow"}>
              {logsConnected ? "已连接" : "重连中"}
            </Badge>
          </div>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant={autoScroll ? "secondary" : "outline"}
              onClick={() => setAutoScroll((v) => !v)}
            >
              {autoScroll ? "自动滚动: 开" : "自动滚动: 关"}
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setLogs([])}>
              <Trash2 className="h-3.5 w-3.5" /> 清空
            </Button>
          </div>
        </CardHeader>
        <div
          ref={logBoxRef}
          className="h-72 overflow-y-auto p-4 font-mono text-xs leading-6"
          style={{ backgroundColor: "var(--console-bg)", color: "var(--console-text)" }}
        >
          {logs.length === 0 ? (
            <EmptyState
              icon={Terminal}
              title="等待日志流输出"
              description="后端日志推送到达后将实时显示在这里。"
              className="py-12"
            />
          ) : (
            logs.map((line, i) => (
              <div key={i} className="whitespace-pre-wrap break-all hover:bg-[var(--bg-hover)] px-1 rounded">
                {line}
              </div>
            ))
          )}
        </div>
      </Card>
    </div>
  );
}

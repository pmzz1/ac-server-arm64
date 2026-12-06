import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Play,
  RotateCw,
  Send,
  SkipForward,
  Square,
  Terminal,
  Trash2,
  UserX,
} from "lucide-react";
import { api } from "@/api/client";
import { connectAdminLogsWs } from "@/api/ws";
import { formatDurationSec } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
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
    onSuccess: () => notify(true, "已发送切换下一会话指令 (UDP 207)"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "切换失败"),
  });

  const restartSessMutation = useMutation({
    mutationFn: api.restartSession,
    onSuccess: () => notify(true, "已发送重开当前会话指令 (UDP 208)"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "重开失败"),
  });

  const chatMutation = useMutation({
    mutationFn: () => {
      const carId = chatTarget === "all" ? null : Number(chatTarget);
      return api.sendChat(carId, chatMessage.trim());
    },
    onSuccess: () => {
      setChatMessage("");
      notify(true, "消息已发送到服务器聊天频道");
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
    <div className="space-y-4">
      {feedback && (
        <div
          className={`rounded-md border px-3.5 py-2 text-xs font-medium ${
            feedback.ok
              ? "border-[#22c55e]/40 bg-[#22c55e]/10 text-[#4ade80]"
              : "border-red-500/40 bg-red-950/50 text-red-300"
          }`}
        >
          {feedback.text}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        {/* Process Control */}
        <Card className="lg:col-span-5">
          <CardHeader className="py-2.5">
            <CardTitle>进程状态与控制</CardTitle>
            <Badge variant={managed ? "green" : "yellow"}>
              {managed ? "Phase B 受控模式" : "Phase A 只读观察"}
            </Badge>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid grid-cols-2 gap-2.5 text-xs">
              <div className="rounded border border-[#26262b] bg-[#0a0a0b] p-2.5">
                <div className="text-zinc-400">运行状态</div>
                <div className="mt-1 font-semibold text-white">
                  {status?.running ? "运行中" : "未启动 / 外部托管"}
                </div>
              </div>
              <div className="rounded border border-[#26262b] bg-[#0a0a0b] p-2.5">
                <div className="text-zinc-400">PID / 重启次数</div>
                <div className="mt-1 tabular-telemetry font-semibold text-white">
                  {status?.pid || "—"} / {status?.restarts ?? 0}
                </div>
              </div>
              <div className="rounded border border-[#26262b] bg-[#0a0a0b] p-2.5 col-span-2">
                <div className="text-zinc-400">运行时长</div>
                <div className="mt-1 tabular-telemetry font-semibold text-white">
                  {formatDurationSec(status?.uptimeSec ?? 0)}
                </div>
              </div>
            </div>

            {status?.lastError && (
              <div className="rounded border border-red-800/50 bg-red-950/40 p-2 text-xs text-red-300">
                最近错误: {status.lastError}
              </div>
            )}

            <div className="flex flex-wrap gap-2">
              <Button
                variant="primary"
                size="sm"
                disabled={!managed || processAction.isPending}
                title={!managed ? "Phase A 只读观察模式下已锁定进程启停" : undefined}
                onClick={() => processAction.mutate("start")}
              >
                <Play className="h-3.5 w-3.5" /> 启动
              </Button>
              <Button
                variant="danger"
                size="sm"
                disabled={!managed || processAction.isPending}
                title={!managed ? "Phase A 只读观察模式下已锁定进程启停" : undefined}
                onClick={() => processAction.mutate("stop")}
              >
                <Square className="h-3.5 w-3.5" /> 停止
              </Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={!managed || processAction.isPending}
                title={!managed ? "Phase A 只读观察模式下已锁定进程启停" : undefined}
                onClick={() => processAction.mutate("restart")}
              >
                <RotateCw className="h-3.5 w-3.5" /> 重启进程
              </Button>
            </div>
          </CardContent>
        </Card>

        {/* Live Plugin Control */}
        <Card className="lg:col-span-7">
          <CardHeader className="py-2.5">
            <CardTitle>实时插件控制（Phase A/B 均可用）</CardTitle>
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
                <RotateCw className="h-3.5 w-3.5" /> 重开本场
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
              <div className="mb-2 text-xs font-medium text-zinc-400">
                当前在线车手管理 ({connectedCars.length})
              </div>
              {connectedCars.length === 0 ? (
                <div className="rounded border border-[#24242b] bg-[#0a0a0b] py-4 text-center text-xs text-zinc-500">
                  暂无在线车手
                </div>
              ) : (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-44 overflow-y-auto">
                  {connectedCars.map((c) => (
                    <div
                      key={c.carId}
                      className="flex items-center justify-between gap-2 rounded border border-[#24242b] bg-[#0a0a0b] px-3 py-2 text-xs"
                    >
                      <div className="min-w-0">
                        <div className="font-semibold text-zinc-100 truncate">
                          #{c.carId} {c.driverName}
                        </div>
                        <div className="text-[11px] text-zinc-500 truncate">{c.carName || c.carModel}</div>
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
        <CardHeader className="py-2.5 flex-wrap">
          <div className="flex items-center gap-2">
            <Terminal className="h-4 w-4 text-[#e10600]" />
            <CardTitle>实时终端日志 (WS /api/admin/logs)</CardTitle>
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
          className="h-72 overflow-y-auto bg-[#070708] p-3 font-mono text-xs leading-5 text-zinc-300"
        >
          {logs.length === 0 ? (
            <div className="text-zinc-500">等待日志流输出...</div>
          ) : (
            logs.map((line, i) => (
              <div key={i} className="whitespace-pre-wrap break-all hover:bg-white/5 px-1 rounded">
                {line}
              </div>
            ))
          )}
        </div>
      </Card>
    </div>
  );
}

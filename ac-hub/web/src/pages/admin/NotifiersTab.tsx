import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellRing, Plus, Send, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { NotifierConfig } from "@/api/types";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { Dialog } from "@/components/ui/DataDisplay";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input, Select, Switch } from "@/components/ui/FormControls";

const EVENT_OPTIONS = [
  { id: "pb", label: "个人最佳" },
  { id: "record", label: "全场新纪录" },
  { id: "session_end", label: "会话结束成绩单" },
];

export function NotifiersTab() {
  const queryClient = useQueryClient();
  const { data: notifiers = [], isLoading } = useQuery({
    queryKey: ["admin-notifiers"],
    queryFn: api.getNotifiers,
  });

  const [editing, setEditing] = useState<(Omit<NotifierConfig, "id"> & { id?: string }) | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const notify = (ok: boolean, text: string) => {
    setMsg({ ok, text });
    window.setTimeout(() => setMsg(null), 4000);
  };

  const saveMutation = useMutation({
    mutationFn: (item: Omit<NotifierConfig, "id"> & { id?: string }) => {
      if (item.id) return api.updateNotifier(item.id, item as NotifierConfig);
      return api.createNotifier(item);
    },
    onSuccess: () => {
      setEditing(null);
      queryClient.invalidateQueries({ queryKey: ["admin-notifiers"] });
      notify(true, "推送通道已保存");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "保存失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteNotifier(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-notifiers"] });
      notify(true, "推送通道已删除");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "删除失败"),
  });

  const testMutation = useMutation({
    mutationFn: (id: string) => api.testNotifier(id),
    onSuccess: () => notify(true, "测试消息已发送"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "测试发送失败"),
  });

  const openNew = () => {
    setEditing({
      kind: "discord",
      url: "",
      token: "",
      target: "",
      events: ["pb", "record", "session_end"],
      enabled: true,
    });
  };

  const toggleEvent = (evt: string) => {
    if (!editing) return;
    const has = editing.events.includes(evt);
    setEditing({
      ...editing,
      events: has ? editing.events.filter((e) => e !== evt) : [...editing.events, evt],
    });
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-zinc-300 leading-relaxed">
          配置 Discord、OneBot QQ 群或 Webhook 推送新纪录与比赛战报。
        </p>
        <Button size="sm" variant="primary" onClick={openNew}>
          <Plus className="h-3.5 w-3.5" /> 新增通道
        </Button>
      </div>

      {msg && (
        <div
          className={`rounded-md border px-4 py-2.5 text-sm font-medium leading-relaxed ${
            msg.ok
              ? "border-[#22c55e]/40 bg-[#22c55e]/10 text-[#4ade80]"
              : "border-red-500/40 bg-red-950/50 text-red-300"
          }`}
        >
          {msg.text}
        </div>
      )}

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <BellRing className="size-4 text-[#e10600]" />
            <CardTitle>Notifications</CardTitle>
            <CountPill count={notifiers.length} />
          </div>
        </CardHeader>
        <CardContent className="p-4 sm:p-5 space-y-3">
          {isLoading ? (
            <div className="py-8 text-center text-sm text-zinc-300">加载中...</div>
          ) : notifiers.length === 0 ? (
            <EmptyState
              icon={BellRing}
              title="暂无推送通道"
              description="点击右上角「新增通道」即可配置战报与纪录推送。"
            />
          ) : (
            notifiers.map((n) => (
              <div
                key={n.id}
                className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-md border border-[#26262b] bg-[#0a0a0b] p-3.5 text-sm"
              >
                <div className="space-y-1.5 min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant="accent">{n.kind.toUpperCase()}</Badge>
                    <Badge variant={n.enabled ? "green" : "outline"}>
                      {n.enabled ? "已启用" : "已停用"}
                    </Badge>
                    {n.target && <span className="text-zinc-200 font-medium">目标: {n.target}</span>}
                  </div>
                  <div className="tabular-telemetry text-xs text-zinc-400 truncate">{n.url}</div>
                  <div className="flex flex-wrap gap-1.5">
                    {n.events.map((ev) => (
                      <Badge key={ev} variant="outline">
                        {ev}
                      </Badge>
                    ))}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={testMutation.isPending}
                    onClick={() => testMutation.mutate(n.id)}
                  >
                    <Send className="h-3.5 w-3.5" /> 测试
                  </Button>
                  <Button size="sm" variant="outline" onClick={() => setEditing(structuredClone(n))}>
                    编辑
                  </Button>
                  <Button
                    size="sm"
                    variant="danger"
                    disabled={deleteMutation.isPending}
                    onClick={() => deleteMutation.mutate(n.id)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>

      <Dialog
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
        title={editing?.id ? "编辑推送通道" : "新增推送通道"}
      >
        {editing && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              saveMutation.mutate(editing);
            }}
            className="space-y-3.5 text-sm"
          >
            <div>
              <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                Type
              </label>
              <Select
                value={editing.kind}
                onChange={(e) =>
                  setEditing({ ...editing, kind: e.target.value as NotifierConfig["kind"] })
                }
              >
                <option value="discord">Discord Webhook</option>
                <option value="onebot">OneBot QQ 群</option>
                <option value="webhook">JSON Webhook</option>
              </Select>
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                Webhook URL
              </label>
              <Input
                value={editing.url}
                onChange={(e) => setEditing({ ...editing, url: e.target.value })}
                placeholder="http://127.0.0.1:3000/send_group_msg"
                required
              />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                  Token
                </label>
                <Input
                  value={editing.token}
                  onChange={(e) => setEditing({ ...editing, token: e.target.value })}
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                  Target
                </label>
                <Input
                  value={editing.target}
                  onChange={(e) => setEditing({ ...editing, target: e.target.value })}
                />
              </div>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                Events
              </label>
              <div className="flex flex-wrap gap-2">
                {EVENT_OPTIONS.map((ev) => {
                  const active = editing.events.includes(ev.id);
                  return (
                    <button
                      key={ev.id}
                      type="button"
                      onClick={() => toggleEvent(ev.id)}
                      className={`rounded border px-2.5 py-1 text-xs cursor-pointer ${
                        active
                          ? "border-[#e10600] bg-[#e10600]/20 text-white"
                          : "border-[#26262b] bg-[#0a0a0b] text-zinc-300"
                      }`}
                    >
                      {ev.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="pt-1">
              <Switch
                label="启用此通道"
                checked={editing.enabled}
                onCheckedChange={(v) => setEditing({ ...editing, enabled: v })}
              />
            </div>

            <div className="flex justify-end gap-2 pt-3 border-t border-[#26262b]">
              <Button variant="ghost" onClick={() => setEditing(null)}>
                取消
              </Button>
              <Button type="submit" variant="primary" disabled={saveMutation.isPending}>
                保存
              </Button>
            </div>
          </form>
        )}
      </Dialog>
    </div>
  );
}

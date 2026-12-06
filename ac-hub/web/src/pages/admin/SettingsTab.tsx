import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, CheckCircle2, Plus, Save, ShieldAlert, Sliders, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { AdminSettings } from "@/api/types";
import { formatCarName, formatTrackName } from "@/lib/contentFormat";
import { formatLapMs } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input } from "@/components/ui/FormControls";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/DataDisplay";

interface SectorRow {
  trackId: string;
  s1End: number;
  s2End: number;
}

export function SettingsTab() {
  const queryClient = useQueryClient();
  const { data: settings } = useQuery({
    queryKey: ["admin-settings"],
    queryFn: api.getSettings,
  });

  const [onlyInvalidated, setOnlyInvalidated] = useState(false);

  const { data: entries = [], isLoading: lapsLoading } = useQuery({
    queryKey: ["admin-laps", onlyInvalidated],
    queryFn: () => api.getAdminLaps({ onlyInvalidated, limit: 100 }),
  });

  const [rows, setRows] = useState<SectorRow[]>([]);
  const [newTrackId, setNewTrackId] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (!settings) return;
    const list: SectorRow[] = [];
    for (const [k, v] of Object.entries(settings)) {
      if (k.startsWith("sectors:") && Array.isArray(v) && v.length === 2) {
        list.push({
          trackId: k.slice("sectors:".length),
          s1End: Number(v[0]) || 0.3333,
          s2End: Number(v[1]) || 0.6667,
        });
      }
    }
    setRows(list);
  }, [settings]);

  const saveSettingsMutation = useMutation({
    mutationFn: () => {
      const next: AdminSettings = { ...(settings || {}) };
      for (const k of Object.keys(next)) {
        if (k.startsWith("sectors:")) delete next[k];
      }
      for (const r of rows) {
        if (r.trackId.trim()) {
          next[`sectors:${r.trackId.trim()}`] = [r.s1End, r.s2End];
        }
      }
      return api.saveSettings(next);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-settings"] });
      setMsg({ ok: true, text: "扇区分界点设置已保存" });
    },
    onError: (err) => setMsg({ ok: false, text: err instanceof Error ? err.message : "保存失败" }),
  });

  const invalidateMutation = useMutation({
    mutationFn: ({ lapId, invalidated }: { lapId: number; invalidated: boolean }) =>
      api.invalidateLap(lapId, invalidated),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-laps"] });
      queryClient.invalidateQueries({ queryKey: ["leaderboard"] });
    },
  });

  return (
    <div className="space-y-5">
      {msg && (
        <div
          className="rounded-md border px-4 py-2.5 text-sm font-medium leading-relaxed"
          style={{
            backgroundColor: msg.ok ? "var(--alert-ok-bg)" : "var(--alert-err-bg)",
            borderColor: msg.ok ? "var(--alert-ok-border)" : "var(--alert-err-border)",
            color: msg.ok ? "var(--alert-ok-text)" : "var(--alert-err-text)",
          }}
        >
          {msg.text}
        </div>
      )}

      {/* Sector Splits */}
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Sliders className="size-4 text-[#e10600]" />
            <CardTitle>扇区分界 (S1 / S2 / S3)</CardTitle>
            <CountPill count={rows.length} />
          </div>
          <Button
            size="sm"
            variant="primary"
            disabled={saveSettingsMutation.isPending}
            onClick={() => saveSettingsMutation.mutate()}
          >
            <Save className="h-3.5 w-3.5" /> 保存
          </Button>
        </CardHeader>
        <CardContent className="p-4 sm:p-5 space-y-3 text-sm">
          <div className="flex flex-col sm:flex-row gap-2">
            <Input
              value={newTrackId}
              onChange={(e) => setNewTrackId(e.target.value)}
              placeholder="输入赛道 ID，例如 spa 或 ks_red_bull_ring|layout_gp"
              className="sm:max-w-xs"
            />
            <Button
              size="sm"
              variant="secondary"
              disabled={!newTrackId.trim()}
              onClick={() => {
                if (rows.some((r) => r.trackId === newTrackId.trim())) return;
                setRows([...rows, { trackId: newTrackId.trim(), s1End: 0.3333, s2End: 0.6667 }]);
                setNewTrackId("");
              }}
            >
              <Plus className="h-3.5 w-3.5" /> 添加赛道分界
            </Button>
          </div>

          {rows.length === 0 ? (
            <EmptyState
              icon={Sliders}
              title="暂无自定义扇区分界"
              description="未单独配置的赛道默认按 1/3 与 2/3 圈长划分。"
            />
          ) : (
            <div className="space-y-2.5">
              {rows.map((r, idx) => (
                <div
                  key={r.trackId}
                  className="grid grid-cols-1 sm:grid-cols-4 gap-3 rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3 items-end"
                >
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                      赛道
                    </label>
                    <Input value={r.trackId} disabled />
                  </div>
                  <div>
                    <label
                      title="spline 比例 0~1"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      S1 终点
                    </label>
                    <Input
                      type="number"
                      step="0.01"
                      min="0.05"
                      max="0.9"
                      value={r.s1End}
                      onChange={(e) =>
                        setRows(
                          rows.map((item, i) =>
                            i === idx ? { ...item, s1End: Number(e.target.value) } : item
                          )
                        )
                      }
                    />
                  </div>
                  <div>
                    <label
                      title="spline 比例 0~1"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      S2 终点
                    </label>
                    <Input
                      type="number"
                      step="0.01"
                      min="0.1"
                      max="0.95"
                      value={r.s2End}
                      onChange={(e) =>
                        setRows(
                          rows.map((item, i) =>
                            i === idx ? { ...item, s2End: Number(e.target.value) } : item
                          )
                        )
                      }
                    />
                  </div>
                  <div className="flex justify-end">
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={() => setRows(rows.filter((_, i) => i !== idx))}
                    >
                      <Trash2 className="h-3.5 w-3.5" /> 移除
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Lap Invalidation Management */}
      <Card className="overflow-hidden">
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldAlert className="size-4 text-[#e10600]" />
            <CardTitle>圈速审核</CardTitle>
            <CountPill count={entries.length} />
          </div>
          <div className="flex items-center gap-1.5">
            <Button
              size="sm"
              variant={!onlyInvalidated ? "primary" : "outline"}
              onClick={() => setOnlyInvalidated(false)}
            >
              全部记录
            </Button>
            <Button
              size="sm"
              variant={onlyInvalidated ? "primary" : "outline"}
              onClick={() => setOnlyInvalidated(true)}
            >
              仅已作废
            </Button>
          </div>
        </CardHeader>
        {lapsLoading ? (
          <div className="py-12 text-center text-sm text-[var(--text-secondary)]">
            正在加载圈速审核记录...
          </div>
        ) : entries.length === 0 ? (
          <EmptyState
            icon={ShieldAlert}
            title="暂无待审核圈速"
            description="服务器产生跑圈记录后可在此作废或恢复成绩。"
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>ID</TableHead>
                <TableHead>车手</TableHead>
                <TableHead>赛道 / 车型</TableHead>
                <TableHead className="text-right">BEST</TableHead>
                <TableHead className="text-center">状态</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {entries.map((entry) => (
                <TableRow key={entry.lapId}>
                  <TableCell className="tabular-telemetry text-[var(--text-muted)]">
                    #{entry.lapId}
                  </TableCell>
                  <TableCell className="font-medium text-[var(--text-primary)]">
                    {entry.driverName}
                  </TableCell>
                  <TableCell className="text-sm text-[var(--text-secondary)]">
                    {formatTrackName(undefined, entry.trackId)} · {formatCarName(entry.carName, entry.carModel)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry font-semibold text-[var(--text-primary)]">
                    {formatLapMs(entry.lapMs)}
                  </TableCell>
                  <TableCell className="text-center">
                    {entry.invalidatedByAdmin ? (
                      <Badge variant="red">已作废</Badge>
                    ) : entry.valid ? (
                      <Badge variant="green">有效</Badge>
                    ) : (
                      <Badge variant="yellow">Cut</Badge>
                    )}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      size="sm"
                      variant={entry.invalidatedByAdmin ? "secondary" : "danger"}
                      disabled={invalidateMutation.isPending}
                      onClick={() =>
                        invalidateMutation.mutate({
                          lapId: entry.lapId,
                          invalidated: !entry.invalidatedByAdmin,
                        })
                      }
                    >
                      {entry.invalidatedByAdmin ? (
                        <>
                          <CheckCircle2 className="h-3.5 w-3.5" /> 恢复
                        </>
                      ) : (
                        <>
                          <Ban className="h-3.5 w-3.5" /> 作废
                        </>
                      )}
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>
    </div>
  );
}

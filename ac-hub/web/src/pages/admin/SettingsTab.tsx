import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, CheckCircle2, Plus, Save, Sliders, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { AdminSettings } from "@/api/types";
import { formatLapMs } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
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

  const { data: board } = useQuery({
    queryKey: ["leaderboard-admin-all"],
    queryFn: () => api.getLeaderboard({ validOnly: false, limit: 50 }),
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
      setMsg({ ok: true, text: "赛道扇区分界点设置已保存" });
    },
    onError: (err) => setMsg({ ok: false, text: err instanceof Error ? err.message : "保存失败" }),
  });

  const invalidateMutation = useMutation({
    mutationFn: ({ lapId, invalidated }: { lapId: number; invalidated: boolean }) =>
      api.invalidateLap(lapId, invalidated),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["leaderboard-admin-all"] });
      queryClient.invalidateQueries({ queryKey: ["leaderboard"] });
    },
  });

  return (
    <div className="space-y-4">
      {msg && (
        <div
          className={`rounded-md border px-3.5 py-2 text-xs font-medium ${
            msg.ok
              ? "border-[#22c55e]/40 bg-[#22c55e]/10 text-[#4ade80]"
              : "border-red-500/40 bg-red-950/50 text-red-300"
          }`}
        >
          {msg.text}
        </div>
      )}

      {/* Sector Splits */}
      <Card>
        <CardHeader className="py-2.5 flex-wrap">
          <div className="flex items-center gap-2">
            <Sliders className="h-4 w-4 text-[#e10600]" />
            <CardTitle>赛道自定义扇区分界点 (spline 比例 0~1)</CardTitle>
          </div>
          <Button
            size="sm"
            variant="primary"
            disabled={saveSettingsMutation.isPending}
            onClick={() => saveSettingsMutation.mutate()}
          >
            <Save className="h-3.5 w-3.5" /> 保存设置
          </Button>
        </CardHeader>
        <CardContent className="p-3 space-y-3 text-xs">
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

          <div className="space-y-2">
            {rows.map((r, idx) => (
              <div
                key={r.trackId}
                className="grid grid-cols-1 sm:grid-cols-4 gap-2 rounded border border-[#26262b] bg-[#0a0a0b] p-2.5 items-end"
              >
                <div>
                  <label className="mb-1 block text-zinc-400">赛道 ID</label>
                  <Input value={r.trackId} disabled />
                </div>
                <div>
                  <label className="mb-1 block text-zinc-400">S1 终点 (0~1)</label>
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
                  <label className="mb-1 block text-zinc-400">S2 终点 (0~1)</label>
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
        </CardContent>
      </Card>

      {/* Lap Invalidation Management */}
      <Card className="overflow-hidden">
        <CardHeader className="py-2.5">
          <CardTitle>圈速作废审核</CardTitle>
        </CardHeader>
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Lap ID</TableHead>
              <TableHead>车手</TableHead>
              <TableHead>赛道 / 车型</TableHead>
              <TableHead className="text-right">圈速</TableHead>
              <TableHead className="text-center">状态</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(board?.entries ?? []).map((entry) => (
              <TableRow key={entry.lapId}>
                <TableCell className="tabular-telemetry text-zinc-400">#{entry.lapId}</TableCell>
                <TableCell className="font-medium text-zinc-100">{entry.driverName}</TableCell>
                <TableCell className="text-xs text-zinc-400">
                  {entry.trackId} · {entry.carName || entry.carModel}
                </TableCell>
                <TableCell className="text-right tabular-telemetry font-semibold text-white">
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
      </Card>
    </div>
  );
}

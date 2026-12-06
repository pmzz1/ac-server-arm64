import { useState } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Award, Ban, CheckCircle2, Crown, Trophy } from "lucide-react";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import {
  formatGapMs,
  formatLapMs,
  formatSectorMs,
  formatTimestamp,
  getSectorColorClass,
} from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Select, Switch } from "@/components/ui/FormControls";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
} from "@/components/ui/DataDisplay";

export function LeaderboardPage() {
  useDocumentTitle("圈速榜");
  const queryClient = useQueryClient();
  const [activeTab, setActiveTab] = useState<"board" | "records">("board");
  const [track, setTrack] = useState("");
  const [car, setCar] = useState("");
  const [period, setPeriod] = useState<"all" | "30d" | "7d">("all");
  const [validOnly, setValidOnly] = useState(true);

  const { data: tracks = [] } = useQuery({
    queryKey: ["tracks"],
    queryFn: api.getTracks,
  });

  const { data: cars = [] } = useQuery({
    queryKey: ["cars"],
    queryFn: api.getCars,
  });

  const { data: authMe } = useQuery({
    queryKey: ["auth-me"],
    queryFn: api.getMe,
    retry: false,
  });

  const isAdmin = Boolean(authMe?.authenticated);

  const { data: board, isLoading } = useQuery({
    queryKey: ["leaderboard", track, car, period, validOnly],
    queryFn: () =>
      api.getLeaderboard({
        track: track || undefined,
        car: car || undefined,
        period,
        validOnly,
        limit: 100,
      }),
    enabled: activeTab === "board",
  });

  const { data: records = [], isLoading: recordsLoading } = useQuery({
    queryKey: ["records"],
    queryFn: api.getRecords,
    enabled: activeTab === "records",
  });

  const invalidateMutation = useMutation({
    mutationFn: ({ lapId, invalidated }: { lapId: number; invalidated: boolean }) =>
      api.invalidateLap(lapId, invalidated),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["leaderboard"] });
    },
  });

  const tb = board?.theoreticalBest;
  const entries = board?.entries ?? [];

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-lg sm:text-xl font-bold text-white flex items-center gap-2">
            <Award className="h-5 w-5 text-[#e10600]" />
            <span>圈速榜与赛道纪录</span>
          </h1>
          <p className="text-xs sm:text-sm text-zinc-400">
            汇总实时遥测与 Stracker 历史圈速，支持按赛道、车型与时间窗口筛选。
          </p>
        </div>

        <Tabs
          value={activeTab}
          onChange={setActiveTab}
          items={[
            { value: "board", label: "圈速排行榜", icon: <Trophy className="h-3.5 w-3.5" /> },
            { value: "records", label: "赛道纪录总览", icon: <Crown className="h-3.5 w-3.5" /> },
          ]}
        />
      </div>

      {activeTab === "board" ? (
        <>
          {/* Filter Bar */}
          <Card>
            <CardContent className="p-3.5 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 items-end">
              <div>
                <label className="mb-1 block text-xs font-medium text-zinc-400">赛道</label>
                <Select value={track} onChange={(e) => setTrack(e.target.value)}>
                  <option value="">全部 / 默认赛道</option>
                  {tracks.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name} ({t.lapCount} 圈)
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-zinc-400">车型</label>
                <Select value={car} onChange={(e) => setCar(e.target.value)}>
                  <option value="">全部车型</option>
                  {cars.map((c) => (
                    <option key={c.model} value={c.model}>
                      {c.name || c.model}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-zinc-400">时间范围</label>
                <Select
                  value={period}
                  onChange={(e) => setPeriod(e.target.value as "all" | "30d" | "7d")}
                >
                  <option value="all">全部历史</option>
                  <option value="30d">近 30 天</option>
                  <option value="7d">近 7 天</option>
                </Select>
              </div>

              <div className="flex h-9 items-center justify-between rounded-md border border-[#26262b] bg-[#0a0a0b] px-3">
                <span className="text-xs text-zinc-300">仅显示有效圈</span>
                <Switch checked={validOnly} onCheckedChange={setValidOnly} />
              </div>
            </CardContent>
          </Card>

          {/* Theoretical Best Card */}
          <Card className="border-[#a855f7]/35 bg-gradient-to-r from-[#17121f] via-[#131316] to-[#131316]">
            <CardContent className="p-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div className="space-y-0.5">
                <div className="flex items-center gap-2">
                  <Badge variant="purple">理论最佳圈 (Theoretical Best)</Badge>
                  {board?.trackId && (
                    <span className="text-xs text-zinc-400">
                      {board.trackId}
                      {board.carModel ? ` · ${board.carModel}` : ""}
                    </span>
                  )}
                </div>
                <div className="tabular-telemetry text-2xl sm:text-3xl font-bold text-[#d8b4fe]">
                  {formatLapMs(tb?.lapMs)}
                </div>
              </div>

              <div className="grid grid-cols-3 gap-2 sm:gap-4">
                {[
                  { label: "最佳 S1", val: tb?.s1Ms },
                  { label: "最佳 S2", val: tb?.s2Ms },
                  { label: "最佳 S3", val: tb?.s3Ms },
                ].map((sec) => (
                  <div
                    key={sec.label}
                    className="rounded-md border border-[#a855f7]/25 bg-[#0e0c14] px-3 py-2 text-center"
                  >
                    <div className="text-[11px] text-zinc-400">{sec.label}</div>
                    <div className="tabular-telemetry text-sm sm:text-base font-semibold text-[#c084fc]">
                      {formatSectorMs(sec.val)}
                    </div>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>

          {/* Leaderboard Table */}
          <Card className="overflow-hidden">
            <CardHeader className="py-2.5">
              <CardTitle>圈速明细 ({entries.length})</CardTitle>
              {isAdmin && <Badge variant="accent">管理员作废控制已激活</Badge>}
            </CardHeader>

            {isLoading ? (
              <div className="py-12 text-center text-sm text-zinc-400">正在加载圈速数据...</div>
            ) : entries.length === 0 ? (
              <div className="py-12 text-center text-sm text-zinc-500">当前筛选条件下暂无圈速记录</div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead className="w-12">排名</TableHead>
                    <TableHead>车手</TableHead>
                    <TableHead>车型</TableHead>
                    <TableHead className="text-right">圈速</TableHead>
                    <TableHead className="text-right">Gap</TableHead>
                    <TableHead className="text-right">S1</TableHead>
                    <TableHead className="text-right">S2</TableHead>
                    <TableHead className="text-right">S3</TableHead>
                    <TableHead className="text-center">Cuts</TableHead>
                    <TableHead className="text-right hidden md:table-cell">Grip</TableHead>
                    <TableHead className="text-right hidden md:table-cell">极速</TableHead>
                    <TableHead className="text-center">来源</TableHead>
                    <TableHead className="text-right hidden lg:table-cell">记录时间</TableHead>
                    {isAdmin && <TableHead className="text-right">管理</TableHead>}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {entries.map((entry) => {
                    const isInvalid = !entry.valid || entry.invalidatedByAdmin;
                    return (
                      <TableRow
                        key={entry.lapId}
                        className={cn(entry.invalidatedByAdmin && "opacity-55 bg-red-950/10")}
                      >
                        <TableCell className="tabular-telemetry font-bold">
                          <span
                            className={cn(
                              "inline-flex h-6 w-6 items-center justify-center rounded text-xs",
                              entry.rank === 1 && !isInvalid
                                ? "bg-[#a855f7]/20 text-[#d8b4fe] border border-[#a855f7]/40"
                                : "bg-[#1c1c22] text-zinc-200"
                            )}
                          >
                            {entry.rank}
                          </span>
                        </TableCell>
                        <TableCell>
                          <div className="flex items-center gap-1.5 min-w-[100px]">
                            <Link
                              to={`/drivers/${encodeURIComponent(entry.driverGuid)}`}
                              className="font-semibold text-zinc-100 hover:text-[#ff4b45] hover:underline truncate max-w-[130px]"
                            >
                              {entry.driverName}
                            </Link>
                            {entry.invalidatedByAdmin && <Badge variant="red">已作废</Badge>}
                            {!entry.valid && !entry.invalidatedByAdmin && (
                              <Badge variant="yellow">无效</Badge>
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="text-xs text-zinc-300 whitespace-nowrap">
                          {entry.carName || entry.carModel}
                        </TableCell>
                        <TableCell
                          className={cn(
                            "text-right tabular-telemetry font-semibold whitespace-nowrap",
                            entry.invalidatedByAdmin && "line-through text-zinc-500",
                            !entry.invalidatedByAdmin && entry.rank === 1
                              ? "text-[#a855f7]"
                              : "text-white"
                          )}
                        >
                          {formatLapMs(entry.lapMs)}
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-zinc-400 whitespace-nowrap">
                          {entry.rank === 1 ? "—" : formatGapMs(entry.gapMs)}
                        </TableCell>
                        <TableCell
                          className={cn(
                            "text-right tabular-telemetry whitespace-nowrap",
                            getSectorColorClass(entry.s1Ms, entry.s1Ms, tb?.s1Ms)
                          )}
                        >
                          {formatSectorMs(entry.s1Ms)}
                        </TableCell>
                        <TableCell
                          className={cn(
                            "text-right tabular-telemetry whitespace-nowrap",
                            getSectorColorClass(entry.s2Ms, entry.s2Ms, tb?.s2Ms)
                          )}
                        >
                          {formatSectorMs(entry.s2Ms)}
                        </TableCell>
                        <TableCell
                          className={cn(
                            "text-right tabular-telemetry whitespace-nowrap",
                            getSectorColorClass(entry.s3Ms, entry.s3Ms, tb?.s3Ms)
                          )}
                        >
                          {formatSectorMs(entry.s3Ms)}
                        </TableCell>
                        <TableCell className="text-center tabular-telemetry">
                          {entry.cuts > 0 ? (
                            <span className="text-red-400 font-semibold">{entry.cuts}</span>
                          ) : (
                            <span className="text-zinc-500">0</span>
                          )}
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-zinc-300 hidden md:table-cell">
                          {(entry.grip * 100).toFixed(0)}%
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-zinc-300 hidden md:table-cell whitespace-nowrap">
                          {entry.maxSpeedKmh ? `${entry.maxSpeedKmh.toFixed(1)} km/h` : "—"}
                        </TableCell>
                        <TableCell className="text-center">
                          <Badge variant={entry.source === "live" ? "green" : "outline"}>
                            {entry.source}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-xs text-zinc-400 hidden lg:table-cell whitespace-nowrap">
                          {formatTimestamp(entry.recordedAt)}
                        </TableCell>
                        {isAdmin && (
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
                        )}
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            )}
          </Card>
        </>
      ) : (
        <Card className="overflow-hidden">
          <CardHeader className="py-2.5">
            <CardTitle>赛道 × 车型最快纪录总览 ({records.length})</CardTitle>
          </CardHeader>
          {recordsLoading ? (
            <div className="py-12 text-center text-sm text-zinc-400">正在加载纪录总览...</div>
          ) : records.length === 0 ? (
            <div className="py-12 text-center text-sm text-zinc-500">暂无赛道纪录</div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>赛道</TableHead>
                  <TableHead>车型</TableHead>
                  <TableHead>纪录保持者</TableHead>
                  <TableHead className="text-right">最快有效圈</TableHead>
                  <TableHead className="text-right">总圈数</TableHead>
                  <TableHead className="text-right">刷出时间</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {records.map((rec) => (
                  <TableRow
                    key={`${rec.trackId}-${rec.carModel}`}
                    className="cursor-pointer"
                    onClick={() => {
                      setTrack(rec.trackId);
                      setCar(rec.carModel);
                      setActiveTab("board");
                    }}
                  >
                    <TableCell className="font-medium text-zinc-100">
                      {rec.trackName || rec.trackId}
                    </TableCell>
                    <TableCell className="text-zinc-300">{rec.carName || rec.carModel}</TableCell>
                    <TableCell>
                      <Link
                        to={`/drivers/${encodeURIComponent(rec.driverGuid)}`}
                        onClick={(e) => e.stopPropagation()}
                        className="font-semibold text-[#ff6862] hover:underline"
                      >
                        {rec.driverName}
                      </Link>
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry font-bold text-[#a855f7]">
                      {formatLapMs(rec.lapMs)}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-zinc-300">
                      {rec.totalLaps}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-xs text-zinc-400">
                      {formatTimestamp(rec.recordedAt)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>
      )}
    </div>
  );
}

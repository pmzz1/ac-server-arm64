import { useState } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Award, Ban, CheckCircle2, Crown, Trophy } from "lucide-react";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { formatCarName, formatTrackName } from "@/lib/contentFormat";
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
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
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
  useDocumentTitle("Leaderboard");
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
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h1 className="text-lg sm:text-xl font-bold text-white flex items-center gap-2">
          <Award className="h-5 w-5 text-[#e10600]" />
          <span>Leaderboard</span>
        </h1>

        <Tabs
          value={activeTab}
          onChange={setActiveTab}
          items={[
            { value: "board", label: "Lap Times", icon: <Trophy className="size-4" /> },
            { value: "records", label: "Records", icon: <Crown className="size-4" /> },
          ]}
        />
      </div>

      {activeTab === "board" ? (
        <>
          {/* Filter Bar */}
          <Card>
            <CardContent className="p-4 sm:p-5 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 items-end">
              <div>
                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                  Track
                </label>
                <Select value={track} onChange={(e) => setTrack(e.target.value)}>
                  <option value="">全部赛道</option>
                  {tracks.map((t) => (
                    <option key={t.id} value={t.id}>
                      {formatTrackName(t.name, t.id)} ({t.lapCount} 圈)
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                  Car
                </label>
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
                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-zinc-400">
                  Period
                </label>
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
                <span className="text-xs font-semibold uppercase tracking-wide text-zinc-300">
                  Valid only
                </span>
                <Switch checked={validOnly} onCheckedChange={setValidOnly} />
              </div>
            </CardContent>
          </Card>

          {/* Theoretical Best Card */}
          <Card className="border-[#a855f7]/35 bg-gradient-to-r from-[#17121f] via-[#131316] to-[#131316]">
            <CardContent className="p-4 sm:p-5 flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="space-y-1">
                <div className="flex items-center gap-2">
                  <Badge variant="purple">Theoretical Best</Badge>
                  {board?.trackId && (
                    <span className="text-xs text-zinc-300">
                      {formatTrackName(undefined, board.trackId)}
                      {board.carModel ? ` · ${formatCarName(undefined, board.carModel)}` : ""}
                    </span>
                  )}
                </div>
                <div className="tabular-telemetry text-2xl sm:text-3xl font-bold text-[#d8b4fe]">
                  {formatLapMs(tb?.lapMs)}
                </div>
              </div>

              <div className="grid grid-cols-3 gap-2.5 sm:gap-4">
                {[
                  { label: "S1", val: tb?.s1Ms },
                  { label: "S2", val: tb?.s2Ms },
                  { label: "S3", val: tb?.s3Ms },
                ].map((sec) => (
                  <div
                    key={sec.label}
                    className="rounded-md border border-[#a855f7]/25 bg-[#0e0c14] px-3 py-2 text-center"
                  >
                    <div className="text-xs font-semibold uppercase tracking-wide text-zinc-400">
                      {sec.label}
                    </div>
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
            <CardHeader>
              <div className="flex items-center gap-2">
                <Trophy className="size-4 text-[#e10600]" />
                <CardTitle>Lap Times</CardTitle>
                <CountPill count={entries.length} />
              </div>
              {isAdmin && <Badge variant="accent">Moderation</Badge>}
            </CardHeader>

            {isLoading ? (
              <div className="py-12 text-center text-sm text-zinc-300">正在加载圈速数据...</div>
            ) : entries.length === 0 ? (
              <EmptyState
                icon={Trophy}
                title="暂无圈速记录"
                description="尝试切换赛道、车型或放宽有效圈筛选条件。"
              />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead className="w-12">POS</TableHead>
                    <TableHead>DRIVER</TableHead>
                    <TableHead>CAR</TableHead>
                    <TableHead className="text-right">BEST</TableHead>
                    <TableHead className="text-right">GAP</TableHead>
                    <TableHead className="text-right">S1</TableHead>
                    <TableHead className="text-right">S2</TableHead>
                    <TableHead className="text-right">S3</TableHead>
                    <TableHead className="text-center">CUTS</TableHead>
                    <TableHead className="text-right hidden md:table-cell">GRIP</TableHead>
                    <TableHead className="text-right hidden md:table-cell">TOP SPEED</TableHead>
                    <TableHead className="text-center">SOURCE</TableHead>
                    <TableHead className="text-right hidden lg:table-cell">DATE</TableHead>
                    {isAdmin && <TableHead className="text-right">ACTION</TableHead>}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {entries.map((entry) => {
                    const isInvalid = !entry.valid || entry.invalidatedByAdmin;
                    return (
                      <TableRow
                        key={entry.lapId}
                        className={cn(entry.invalidatedByAdmin && "bg-red-950/20")}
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
                          <div className="flex items-center gap-1.5 min-w-[6rem]">
                            <Link
                              to={`/drivers/${encodeURIComponent(entry.driverGuid)}`}
                              className="font-semibold text-zinc-100 hover:text-[#ff4b45] hover:underline truncate max-w-[7.75rem]"
                            >
                              {entry.driverName}
                            </Link>
                            {entry.invalidatedByAdmin && <Badge variant="red">已作废</Badge>}
                            {!entry.valid && !entry.invalidatedByAdmin && (
                              <Badge variant="yellow">无效</Badge>
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="text-sm text-zinc-300 whitespace-nowrap">
                          {entry.carName || entry.carModel}
                        </TableCell>
                        <TableCell
                          className={cn(
                            "text-right tabular-telemetry font-semibold whitespace-nowrap",
                            entry.invalidatedByAdmin && "line-through text-zinc-400",
                            !entry.invalidatedByAdmin && entry.rank === 1
                              ? "text-[#a855f7]"
                              : "text-white"
                          )}
                        >
                          {formatLapMs(entry.lapMs)}
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-zinc-300 whitespace-nowrap">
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
                            <span className="text-zinc-400">0</span>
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
          <CardHeader>
            <div className="flex items-center gap-2">
              <Crown className="size-4 text-[#e10600]" />
              <CardTitle>Records</CardTitle>
              <CountPill count={records.length} />
            </div>
          </CardHeader>
          {recordsLoading ? (
            <div className="py-12 text-center text-sm text-zinc-300">正在加载纪录总览...</div>
          ) : records.length === 0 ? (
            <EmptyState
              icon={Crown}
              title="暂无赛道纪录"
              description="完成有效圈后将自动统计每组赛道与车型的最快纪录。"
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>TRACK</TableHead>
                  <TableHead>CAR</TableHead>
                  <TableHead>DRIVER</TableHead>
                  <TableHead className="text-right">BEST</TableHead>
                  <TableHead className="text-right">LAPS</TableHead>
                  <TableHead className="text-right">DATE</TableHead>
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
                      {formatTrackName(rec.trackName, rec.trackId)}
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

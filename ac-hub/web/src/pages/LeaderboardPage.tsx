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
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h1 className="text-lg sm:text-xl font-bold text-[var(--text-primary)] flex items-center gap-2">
          <Award className="h-5 w-5 text-[#e10600]" />
          <span>圈速榜</span>
        </h1>

        <Tabs
          value={activeTab}
          onChange={setActiveTab}
          items={[
            { value: "board", label: "圈速排行", icon: <Trophy className="size-4" /> },
            { value: "records", label: "赛道纪录", icon: <Crown className="size-4" /> },
          ]}
        />
      </div>

      {activeTab === "board" ? (
        <>
          {/* Filter Bar */}
          <Card>
            <CardContent className="p-4 sm:p-5 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 items-end">
              <div>
                <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                  赛道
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
                <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                  车型
                </label>
                <Select value={car} onChange={(e) => setCar(e.target.value)}>
                  <option value="">全部车型</option>
                  {cars.map((c) => (
                    <option key={c.model} value={c.model}>
                      {formatCarName(c.name, c.model)}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                  时间范围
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

              <div className="flex h-9 items-center justify-between rounded-md border border-[var(--border-subtle)] bg-[var(--bg-base)] px-3">
                <span className="text-xs font-semibold tracking-wide text-[var(--text-secondary)]">
                  仅有效圈
                </span>
                <Switch checked={validOnly} onCheckedChange={setValidOnly} />
              </div>
            </CardContent>
          </Card>

          {/* Theoretical Best Card */}
          <Card
            style={{
              borderColor: "var(--tb-border)",
              backgroundImage:
                "linear-gradient(to right, var(--tb-from), var(--bg-surface), var(--bg-surface))",
            }}
          >
            <CardContent className="p-4 sm:p-5 flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="space-y-1">
                <div className="flex items-center gap-2">
                  <Badge variant="purple">理论最佳</Badge>
                  {board?.trackId && (
                    <span className="text-xs text-[var(--text-secondary)]">
                      {formatTrackName(undefined, board.trackId)}
                      {board.carModel ? ` · ${formatCarName(undefined, board.carModel)}` : ""}
                    </span>
                  )}
                </div>
                <div
                  className="tabular-telemetry text-2xl sm:text-3xl font-bold"
                  style={{ color: "var(--tb-text)" }}
                >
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
                    className="rounded-md border px-3 py-2 text-center"
                    style={{
                      borderColor: "var(--tb-border)",
                      backgroundColor: "var(--tb-card-bg)",
                    }}
                  >
                    <div className="text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                      {sec.label}
                    </div>
                    <div
                      className="tabular-telemetry text-sm sm:text-base font-semibold"
                      style={{ color: "var(--tb-subtext)" }}
                    >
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
                <CardTitle>圈速排行</CardTitle>
                <CountPill count={entries.length} />
              </div>
              {isAdmin && (
                <Link to="/admin/settings" className="inline-flex items-center">
                  <Badge variant="accent" className="hover:opacity-85 transition-opacity">
                    圈速审核 →
                  </Badge>
                </Link>
              )}
            </CardHeader>

            {isLoading ? (
              <div className="py-12 text-center text-sm text-[var(--text-secondary)]">
                正在加载圈速数据...
              </div>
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
                    <TableHead>车手</TableHead>
                    <TableHead>车型</TableHead>
                    <TableHead className="text-right">BEST</TableHead>
                    <TableHead className="text-right">GAP</TableHead>
                    <TableHead className="text-right">S1</TableHead>
                    <TableHead className="text-right">S2</TableHead>
                    <TableHead className="text-right">S3</TableHead>
                    <TableHead className="text-center">CUTS</TableHead>
                    <TableHead className="text-right hidden md:table-cell">GRIP</TableHead>
                    <TableHead className="text-right hidden md:table-cell">尾速</TableHead>
                    <TableHead className="text-center">来源</TableHead>
                    <TableHead className="text-right hidden lg:table-cell">时间</TableHead>
                    {isAdmin && <TableHead className="text-right">操作</TableHead>}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {entries.map((entry) => {
                    const isInvalid = !entry.valid || entry.invalidatedByAdmin;
                    return (
                      <TableRow
                        key={entry.lapId}
                        style={
                          entry.invalidatedByAdmin
                            ? { backgroundColor: "var(--row-invalid-bg)" }
                            : undefined
                        }
                      >
                        <TableCell className="tabular-telemetry font-bold">
                          <span
                            className={cn(
                              "inline-flex h-6 w-6 items-center justify-center rounded text-xs border",
                              entry.rank === 1 && !isInvalid
                                ? "bg-[var(--badge-purple-bg)] text-[var(--badge-purple-text)] border-[var(--badge-purple-border)]"
                                : "bg-[var(--bg-elevated)] text-[var(--text-primary)] border-[var(--border-subtle)]"
                            )}
                          >
                            {entry.rank}
                          </span>
                        </TableCell>
                        <TableCell>
                          <div className="flex items-center gap-1.5 min-w-[6rem]">
                            <Link
                              to={`/drivers/${encodeURIComponent(entry.driverGuid)}`}
                              className="font-semibold text-[var(--text-primary)] hover:text-[var(--accent-text)] hover:underline truncate max-w-[7.75rem]"
                            >
                              {entry.driverName}
                            </Link>
                            {entry.invalidatedByAdmin && <Badge variant="red">已作废</Badge>}
                            {!entry.valid && !entry.invalidatedByAdmin && (
                              <Badge variant="yellow">无效</Badge>
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="text-sm text-[var(--text-secondary)] whitespace-nowrap">
                          {entry.carName || entry.carModel}
                        </TableCell>
                        <TableCell
                          className={cn(
                            "text-right tabular-telemetry font-semibold whitespace-nowrap",
                            entry.invalidatedByAdmin && "line-through text-[var(--text-muted)]",
                            !entry.invalidatedByAdmin && entry.rank === 1
                              ? "text-[var(--sector-purple)]"
                              : "text-[var(--text-primary)]"
                          )}
                        >
                          {formatLapMs(entry.lapMs)}
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-[var(--text-secondary)] whitespace-nowrap">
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
                            <span className="text-[var(--accent-text)] font-semibold">{entry.cuts}</span>
                          ) : (
                            <span className="text-[var(--text-muted)]">0</span>
                          )}
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-[var(--text-secondary)] hidden md:table-cell">
                          {(entry.grip * 100).toFixed(0)}%
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-[var(--text-secondary)] hidden md:table-cell whitespace-nowrap">
                          {entry.maxSpeedKmh ? `${entry.maxSpeedKmh.toFixed(1)} km/h` : "—"}
                        </TableCell>
                        <TableCell className="text-center">
                          <Badge variant={entry.source === "live" ? "green" : "outline"}>
                            {entry.source}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-right tabular-telemetry text-xs text-[var(--text-muted)] hidden lg:table-cell whitespace-nowrap">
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
              <CardTitle>赛道纪录</CardTitle>
              <CountPill count={records.length} />
            </div>
          </CardHeader>
          {recordsLoading ? (
            <div className="py-12 text-center text-sm text-[var(--text-secondary)]">
              正在加载纪录总览...
            </div>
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
                  <TableHead>赛道</TableHead>
                  <TableHead>车型</TableHead>
                  <TableHead>车手</TableHead>
                  <TableHead className="text-right">BEST</TableHead>
                  <TableHead className="text-right">圈数</TableHead>
                  <TableHead className="text-right">时间</TableHead>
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
                    <TableCell className="font-medium text-[var(--text-primary)]">
                      {formatTrackName(rec.trackName, rec.trackId)}
                    </TableCell>
                    <TableCell className="text-[var(--text-secondary)]">
                      {formatCarName(rec.carName, rec.carModel)}
                    </TableCell>
                    <TableCell>
                      <Link
                        to={`/drivers/${encodeURIComponent(rec.driverGuid)}`}
                        onClick={(e) => e.stopPropagation()}
                        className="font-semibold text-[var(--accent-text)] hover:underline"
                      >
                        {rec.driverName}
                      </Link>
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry font-bold text-[var(--sector-purple)]">
                      {formatLapMs(rec.lapMs)}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-[var(--text-secondary)]">
                      {rec.totalLaps}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-xs text-[var(--text-muted)]">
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

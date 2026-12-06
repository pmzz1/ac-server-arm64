import { useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Calendar, CheckCircle2, History, TrendingUp, Trophy, UserX } from "lucide-react";
import { api } from "@/api/client";
import { formatCarName, formatTrackName } from "@/lib/contentFormat";
import {
  formatLapMs,
  formatRelativeTime,
  formatSectorMs,
  formatTimestamp,
  sessionTypeShort,
} from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { Select } from "@/components/ui/FormControls";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/DataDisplay";
import { DriverProgressionChart } from "@/components/drivers/DriverProgressionChart";
import { useDocumentTitle } from "@/lib/useDocumentTitle";

export function DriverDetailPage() {
  const { guid = "" } = useParams();
  const decodedGuid = decodeURIComponent(guid);

  const { data, isLoading } = useQuery({
    queryKey: ["driver-detail", decodedGuid],
    queryFn: () => api.getDriverDetail(decodedGuid),
    enabled: Boolean(decodedGuid),
  });

  useDocumentTitle(data?.driver?.name || "车手");

  const { data: sessions = [] } = useQuery({
    queryKey: ["sessions", 15],
    queryFn: () => api.getSessions(15),
  });

  const combos = useMemo(() => {
    const set = new Map<string, { key: string; trackId: string; carModel: string }>();
    for (const pt of data?.progression ?? []) {
      const key = `${pt.trackId}:::${pt.carModel}`;
      if (!set.has(key)) {
        set.set(key, { key, trackId: pt.trackId, carModel: pt.carModel });
      }
    }
    return Array.from(set.values());
  }, [data?.progression]);

  const [selectedCombo, setSelectedCombo] = useState<string>("");
  const activeCombo = selectedCombo || combos[0]?.key || "";

  const filteredProgression = useMemo(() => {
    if (!data?.progression) return [];
    if (!activeCombo) return data.progression;
    const [trackId, carModel] = activeCombo.split(":::");
    return data.progression.filter((p) => p.trackId === trackId && p.carModel === carModel);
  }, [data?.progression, activeCombo]);

  if (isLoading) {
    return (
      <div className="py-16 text-center text-sm text-[var(--text-secondary)]">
        正在加载车手详情...
      </div>
    );
  }

  if (!data) {
    return (
      <EmptyState
        icon={UserX}
        title="未找到车手数据"
        description="请返回车手列表确认 GUID 是否有效。"
      />
    );
  }

  const { driver, pbs, recentLaps } = data;
  const validRate =
    driver.totalLaps > 0 ? ((driver.validLaps / driver.totalLaps) * 100).toFixed(1) : "0.0";

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="space-y-1 min-w-0 max-w-full">
          <Link
            to="/drivers"
            className="inline-flex items-center gap-1 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> 返回车手列表
          </Link>
          <h1 className="text-xl sm:text-2xl font-bold text-[var(--text-primary)] break-words">
            {driver.name}
          </h1>
          <p className="tabular-telemetry text-xs text-[var(--text-muted)] break-all">
            GUID: {driver.guid}
          </p>
        </div>
      </div>

      {/* Career Stats */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-5">
        <Card>
          <CardContent className="p-4 sm:p-5">
            <div className="text-xs font-semibold tracking-wide text-[var(--text-muted)]">总圈数</div>
            <div className="mt-1 tabular-telemetry text-2xl font-bold text-[var(--text-primary)]">
              {driver.totalLaps}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4 sm:p-5">
            <div className="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-[var(--text-muted)]">
              <CheckCircle2 className="h-3.5 w-3.5 text-[var(--sector-green)]" /> 有效圈
            </div>
            <div className="mt-1 tabular-telemetry text-2xl font-bold text-[var(--sector-green)]">
              {driver.validLaps}{" "}
              <span className="text-sm font-normal text-[var(--text-secondary)]">({validRate}%)</span>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4 sm:p-5">
            <div className="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-[var(--text-muted)]">
              <Calendar className="h-3.5 w-3.5 text-sky-500" /> 首次记录
            </div>
            <div className="mt-1.5 tabular-telemetry text-sm font-semibold text-[var(--text-primary)]">
              {formatTimestamp(driver.firstSeen)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4 sm:p-5">
            <div className="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-[var(--text-muted)]">
              <History className="h-3.5 w-3.5 text-amber-500" /> 最近在线
            </div>
            <div className="mt-1.5 text-sm font-semibold text-[var(--text-primary)]">
              {formatRelativeTime(driver.lastSeen)}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Lap Progression */}
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <TrendingUp className="size-4 text-[#e10600]" />
            <CardTitle>圈速趋势</CardTitle>
          </div>
          {combos.length > 0 && (
            <div className="w-full sm:w-72">
              <Select value={activeCombo} onChange={(e) => setSelectedCombo(e.target.value)}>
                {combos.map((c) => (
                  <option key={c.key} value={c.key}>
                    {formatTrackName(undefined, c.trackId)} · {formatCarName(undefined, c.carModel)}
                  </option>
                ))}
              </Select>
            </div>
          )}
        </CardHeader>
        <CardContent className="p-4 sm:p-5">
          <DriverProgressionChart points={filteredProgression} />
        </CardContent>
      </Card>

      {/* PBs + Recent Sessions */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <Card className="lg:col-span-7 overflow-hidden">
          <CardHeader>
            <div className="flex items-center gap-2">
              <Trophy className="size-4 text-[var(--sector-purple)]" />
              <CardTitle>个人最佳 (PB)</CardTitle>
              <CountPill count={pbs.length} />
            </div>
          </CardHeader>
          {pbs.length === 0 ? (
            <EmptyState
              icon={Trophy}
              title="暂无 PB 记录"
              description="跑出有效圈后会自动生成各赛道与车型组合的最佳成绩。"
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>赛道</TableHead>
                  <TableHead>车型</TableHead>
                  <TableHead className="text-right">BEST</TableHead>
                  <TableHead className="text-right">S1 / S2 / S3</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pbs.map((pb) => (
                  <TableRow key={`${pb.trackId}-${pb.carModel}-${pb.lapId}`}>
                    <TableCell className="font-medium text-[var(--text-primary)]">
                      {formatTrackName(undefined, pb.trackId)}
                    </TableCell>
                    <TableCell className="text-sm text-[var(--text-secondary)]">
                      {formatCarName(pb.carName, pb.carModel)}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry font-bold text-[var(--sector-green)]">
                      {formatLapMs(pb.lapMs)}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-xs text-[var(--text-secondary)] whitespace-nowrap">
                      {formatSectorMs(pb.s1Ms)} / {formatSectorMs(pb.s2Ms)} / {formatSectorMs(pb.s3Ms)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>

        <Card className="lg:col-span-5 overflow-hidden">
          <CardHeader>
            <div className="flex items-center gap-2">
              <History className="size-4 text-[#e10600]" />
              <CardTitle>近期场次</CardTitle>
              <CountPill count={sessions.length} />
            </div>
          </CardHeader>
          <CardContent className="p-4 sm:p-5 space-y-2.5 max-h-[19rem] overflow-y-auto">
            {sessions.length === 0 ? (
              <EmptyState
                icon={History}
                title="暂无历史场次"
                description="服务器结束或进行会话后会在这里列出。"
              />
            ) : (
              sessions.map((s) => (
                <Link
                  key={s.id}
                  to={`/sessions/${encodeURIComponent(s.id)}`}
                  className="flex items-center justify-between gap-2 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5 text-sm hover:border-[#e10600]/60 transition-colors"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <Badge variant="outline">{sessionTypeShort(s.type)}</Badge>
                      <span className="font-semibold text-[var(--text-primary)] truncate">
                        {formatTrackName(s.trackName, s.trackId)}
                      </span>
                    </div>
                    <div className="mt-1 text-xs text-[var(--text-muted)]">
                      {formatTimestamp(s.startedAt)} · {s.driverCount} 车手 · {s.lapCount} 圈
                    </div>
                  </div>
                  <span className="text-xs font-medium text-[var(--accent-text)] shrink-0">详情 →</span>
                </Link>
              ))
            )}
          </CardContent>
        </Card>
      </div>

      {/* Recent Laps */}
      <Card className="overflow-hidden">
        <CardHeader>
          <div className="flex items-center gap-2">
            <TrendingUp className="size-4 text-[#e10600]" />
            <CardTitle>近期跑圈</CardTitle>
            <CountPill count={recentLaps.length} />
          </div>
        </CardHeader>
        {recentLaps.length === 0 ? (
          <EmptyState
            icon={TrendingUp}
            title="暂无近期跑圈"
            description="该车手暂未记录到近期完圈成绩。"
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>赛道</TableHead>
                <TableHead>车型</TableHead>
                <TableHead className="text-right">BEST</TableHead>
                <TableHead className="text-right">S1 / S2 / S3</TableHead>
                <TableHead className="text-center">状态</TableHead>
                <TableHead className="text-right">时间</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {recentLaps.map((lap) => (
                <TableRow key={lap.lapId}>
                  <TableCell className="text-[var(--text-primary)]">
                    {formatTrackName(undefined, lap.trackId)}
                  </TableCell>
                  <TableCell className="text-sm text-[var(--text-secondary)]">
                    {formatCarName(lap.carName, lap.carModel)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry font-semibold text-[var(--text-primary)]">
                    {formatLapMs(lap.lapMs)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-xs text-[var(--text-secondary)] whitespace-nowrap">
                    {formatSectorMs(lap.s1Ms)} / {formatSectorMs(lap.s2Ms)} / {formatSectorMs(lap.s3Ms)}
                  </TableCell>
                  <TableCell className="text-center">
                    {lap.invalidatedByAdmin ? (
                      <Badge variant="red">已作废</Badge>
                    ) : lap.valid ? (
                      <Badge variant="green">有效</Badge>
                    ) : (
                      <Badge variant="yellow">Cut ({lap.cuts})</Badge>
                    )}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-xs text-[var(--text-muted)]">
                    {formatTimestamp(lap.recordedAt)}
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

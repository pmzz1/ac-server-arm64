import { useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Calendar, CheckCircle2, History, TrendingUp, Trophy } from "lucide-react";
import { api } from "@/api/client";
import {
  formatLapMs,
  formatRelativeTime,
  formatSectorMs,
  formatTimestamp,
  sessionTypeShort,
} from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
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

  useDocumentTitle(data?.driver?.name || "车手档案");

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
    return <div className="py-16 text-center text-sm text-zinc-400">正在加载车手详情...</div>;
  }

  if (!data) {
    return <div className="py-16 text-center text-sm text-zinc-500">未找到车手数据</div>;
  }

  const { driver, pbs, recentLaps } = data;
  const validRate =
    driver.totalLaps > 0 ? ((driver.validLaps / driver.totalLaps) * 100).toFixed(1) : "0.0";

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="space-y-1 min-w-0 max-w-full">
          <Link
            to="/drivers"
            className="inline-flex items-center gap-1 text-xs text-zinc-400 hover:text-white"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> 返回车手列表
          </Link>
          <h1 className="text-xl sm:text-2xl font-bold text-white break-words">{driver.name}</h1>
          <p className="tabular-telemetry text-xs text-zinc-500 break-all">GUID: {driver.guid}</p>
        </div>
      </div>

      {/* Career Stats */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <Card>
          <CardContent className="p-3.5">
            <div className="text-xs text-zinc-400">生涯总圈数</div>
            <div className="mt-1 tabular-telemetry text-2xl font-bold text-white">
              {driver.totalLaps}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3.5">
            <div className="flex items-center gap-1 text-xs text-zinc-400">
              <CheckCircle2 className="h-3.5 w-3.5 text-[#22c55e]" /> 有效圈 / 有效率
            </div>
            <div className="mt-1 tabular-telemetry text-2xl font-bold text-[#22c55e]">
              {driver.validLaps} <span className="text-sm font-normal text-zinc-400">({validRate}%)</span>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3.5">
            <div className="flex items-center gap-1 text-xs text-zinc-400">
              <Calendar className="h-3.5 w-3.5 text-sky-400" /> 首次记录
            </div>
            <div className="mt-1 tabular-telemetry text-sm font-semibold text-zinc-100">
              {formatTimestamp(driver.firstSeen)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3.5">
            <div className="flex items-center gap-1 text-xs text-zinc-400">
              <History className="h-3.5 w-3.5 text-amber-400" /> 最近活跃
            </div>
            <div className="mt-1 text-sm font-semibold text-zinc-100">
              {formatRelativeTime(driver.lastSeen)}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* uPlot Lap Progression */}
      <Card>
        <CardHeader className="py-2.5 flex-wrap">
          <div className="flex items-center gap-2">
            <TrendingUp className="h-4 w-4 text-[#e10600]" />
            <CardTitle>圈速进步趋势曲线 (uPlot)</CardTitle>
          </div>
          {combos.length > 0 && (
            <div className="w-full sm:w-72">
              <Select value={activeCombo} onChange={(e) => setSelectedCombo(e.target.value)}>
                {combos.map((c) => (
                  <option key={c.key} value={c.key}>
                    {c.trackId} · {c.carModel}
                  </option>
                ))}
              </Select>
            </div>
          )}
        </CardHeader>
        <CardContent className="p-3 sm:p-4">
          <DriverProgressionChart points={filteredProgression} />
        </CardContent>
      </Card>

      {/* PBs + Recent Sessions */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <Card className="lg:col-span-7 overflow-hidden">
          <CardHeader className="py-2.5">
            <div className="flex items-center gap-2">
              <Trophy className="h-4 w-4 text-[#a855f7]" />
              <CardTitle>各赛道 + 车型个人最佳 (PB)</CardTitle>
            </div>
          </CardHeader>
          {pbs.length === 0 ? (
            <div className="py-8 text-center text-sm text-zinc-500">暂无 PB 记录</div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>赛道</TableHead>
                  <TableHead>车型</TableHead>
                  <TableHead className="text-right">PB 圈速</TableHead>
                  <TableHead className="text-right">S1 / S2 / S3</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pbs.map((pb) => (
                  <TableRow key={`${pb.trackId}-${pb.carModel}-${pb.lapId}`}>
                    <TableCell className="font-medium text-zinc-100">{pb.trackId}</TableCell>
                    <TableCell className="text-xs text-zinc-300">{pb.carName || pb.carModel}</TableCell>
                    <TableCell className="text-right tabular-telemetry font-bold text-[#22c55e]">
                      {formatLapMs(pb.lapMs)}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-xs text-zinc-400 whitespace-nowrap">
                      {formatSectorMs(pb.s1Ms)} / {formatSectorMs(pb.s2Ms)} / {formatSectorMs(pb.s3Ms)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>

        <Card className="lg:col-span-5 overflow-hidden">
          <CardHeader className="py-2.5">
            <CardTitle>近期服务器会话</CardTitle>
          </CardHeader>
          <CardContent className="p-3 space-y-2 max-h-[300px] overflow-y-auto">
            {sessions.length === 0 ? (
              <div className="py-6 text-center text-sm text-zinc-500">暂无历史会话</div>
            ) : (
              sessions.map((s) => (
                <Link
                  key={s.id}
                  to={`/sessions/${encodeURIComponent(s.id)}`}
                  className="flex items-center justify-between gap-2 rounded-md border border-[#24242b] bg-[#0e0e11] px-3 py-2 text-xs hover:border-[#e10600]/60 transition-colors"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <Badge variant="outline">{sessionTypeShort(s.type)}</Badge>
                      <span className="font-semibold text-zinc-100 truncate">{s.trackName || s.trackId}</span>
                    </div>
                    <div className="mt-1 text-[11px] text-zinc-400">
                      {formatTimestamp(s.startedAt)} · {s.driverCount} 车手 · {s.lapCount} 圈
                    </div>
                  </div>
                  <span className="text-[#ff6862] shrink-0">详情 →</span>
                </Link>
              ))
            )}
          </CardContent>
        </Card>
      </div>

      {/* Recent Laps */}
      <Card className="overflow-hidden">
        <CardHeader className="py-2.5">
          <CardTitle>最近跑圈记录 ({recentLaps.length})</CardTitle>
        </CardHeader>
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>赛道</TableHead>
              <TableHead>车型</TableHead>
              <TableHead className="text-right">圈速</TableHead>
              <TableHead className="text-right">S1 / S2 / S3</TableHead>
              <TableHead className="text-center">状态</TableHead>
              <TableHead className="text-right">时间</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {recentLaps.map((lap) => (
              <TableRow key={lap.lapId}>
                <TableCell className="text-zinc-100">{lap.trackId}</TableCell>
                <TableCell className="text-xs text-zinc-300">{lap.carName || lap.carModel}</TableCell>
                <TableCell className="text-right tabular-telemetry font-semibold text-white">
                  {formatLapMs(lap.lapMs)}
                </TableCell>
                <TableCell className="text-right tabular-telemetry text-xs text-zinc-400 whitespace-nowrap">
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
                <TableCell className="text-right tabular-telemetry text-xs text-zinc-400">
                  {formatTimestamp(lap.recordedAt)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Card>
    </div>
  );
}

import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Calendar, Flag, Layers } from "lucide-react";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import {
  formatGapMs,
  formatLapMs,
  formatSectorMs,
  formatTimestamp,
  sessionTypeLabel,
} from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/DataDisplay";

export function SessionDetailPage() {
  useDocumentTitle("会话详情");
  const { id = "" } = useParams();
  const decodedId = decodeURIComponent(id);

  const { data, isLoading } = useQuery({
    queryKey: ["session-detail", decodedId],
    queryFn: () => api.getSessionDetail(decodedId),
    enabled: Boolean(decodedId),
  });

  if (isLoading) {
    return <div className="py-16 text-center text-sm text-zinc-400">正在加载会话详情...</div>;
  }

  if (!data) {
    return <div className="py-16 text-center text-sm text-zinc-500">未找到会话记录</div>;
  }

  const { session, classification, laps } = data;

  return (
    <div className="space-y-4">
      <div>
        <Link to="/" className="inline-flex items-center gap-1 text-xs text-zinc-400 hover:text-white">
          <ArrowLeft className="h-3.5 w-3.5" /> 返回实时遥测
        </Link>
      </div>

      {/* Session Metadata Banner */}
      <Card>
        <CardContent className="p-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="accent">
                <Flag className="h-3 w-3" /> {sessionTypeLabel(session.type)}
              </Badge>
              <span className="tabular-telemetry text-xs text-zinc-500">ID: {session.id}</span>
            </div>
            <h1 className="text-lg sm:text-xl font-bold text-white">
              {session.name} · {session.trackName || session.trackId}
            </h1>
          </div>

          <div className="flex flex-wrap gap-3 text-xs">
            <div className="rounded border border-[#26262b] bg-[#0a0a0b] px-3 py-2">
              <div className="flex items-center gap-1 text-zinc-400">
                <Calendar className="h-3.5 w-3.5" /> 开始时间
              </div>
              <div className="mt-0.5 tabular-telemetry font-medium text-zinc-100">
                {formatTimestamp(session.startedAt)}
              </div>
            </div>
            <div className="rounded border border-[#26262b] bg-[#0a0a0b] px-3 py-2">
              <div className="flex items-center gap-1 text-zinc-400">
                <Layers className="h-3.5 w-3.5" /> 统计
              </div>
              <div className="mt-0.5 tabular-telemetry font-medium text-zinc-100">
                {session.driverCount} 车手 · {session.lapCount} 圈
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Classification Table */}
      <Card className="overflow-hidden">
        <CardHeader className="py-2.5">
          <CardTitle>分级成绩排名 (Classification)</CardTitle>
        </CardHeader>
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="w-12">Rank</TableHead>
              <TableHead>车手</TableHead>
              <TableHead>车辆</TableHead>
              <TableHead className="text-right">最佳圈</TableHead>
              <TableHead className="text-right">Gap</TableHead>
              <TableHead className="text-right">总圈数</TableHead>
              <TableHead className="text-right">有效圈</TableHead>
              <TableHead className="text-right">Cuts</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {classification.map((row) => (
              <TableRow key={`${row.driverGuid}-${row.carModel}`}>
                <TableCell className="tabular-telemetry font-bold">
                  <span
                    className={cn(
                      "inline-flex h-6 w-6 items-center justify-center rounded text-xs",
                      row.rank === 1
                        ? "bg-[#a855f7]/20 text-[#d8b4fe] border border-[#a855f7]/40"
                        : "bg-[#1c1c22] text-zinc-200"
                    )}
                  >
                    {row.rank}
                  </span>
                </TableCell>
                <TableCell>
                  <Link
                    to={`/drivers/${encodeURIComponent(row.driverGuid)}`}
                    className="font-semibold text-zinc-100 hover:text-[#ff4b45] hover:underline"
                  >
                    {row.driverName}
                  </Link>
                </TableCell>
                <TableCell className="text-xs text-zinc-300">{row.carName || row.carModel}</TableCell>
                <TableCell
                  className={cn(
                    "text-right tabular-telemetry font-semibold",
                    row.rank === 1 ? "text-[#a855f7]" : "text-white"
                  )}
                >
                  {formatLapMs(row.bestLapMs)}
                </TableCell>
                <TableCell className="text-right tabular-telemetry text-zinc-400">
                  {row.rank === 1 ? "—" : formatGapMs(row.gapMs)}
                </TableCell>
                <TableCell className="text-right tabular-telemetry text-zinc-200">{row.totalLaps}</TableCell>
                <TableCell className="text-right tabular-telemetry text-[#22c55e]">{row.validLaps}</TableCell>
                <TableCell className="text-right tabular-telemetry">
                  <span className={row.cuts > 0 ? "text-red-400" : "text-zinc-500"}>{row.cuts}</span>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Card>

      {/* All Laps in Session */}
      <Card className="overflow-hidden">
        <CardHeader className="py-2.5">
          <CardTitle>本场全部跑圈记录 ({laps.length})</CardTitle>
        </CardHeader>
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>车手</TableHead>
              <TableHead>车辆</TableHead>
              <TableHead className="text-right">圈速</TableHead>
              <TableHead className="text-right">S1 / S2 / S3</TableHead>
              <TableHead className="text-center">状态</TableHead>
              <TableHead className="text-right">时间</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {laps.map((lap) => (
              <TableRow key={lap.lapId}>
                <TableCell>
                  <Link
                    to={`/drivers/${encodeURIComponent(lap.driverGuid)}`}
                    className="font-medium text-zinc-100 hover:text-[#ff4b45] hover:underline"
                  >
                    {lap.driverName}
                  </Link>
                </TableCell>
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

import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Calendar, Flag, Layers } from "lucide-react";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { formatTrackName } from "@/lib/contentFormat";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import {
  formatGapMs,
  formatLapMs,
  formatSectorMs,
  formatTimestamp,
  sessionTypeLabel,
} from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/DataDisplay";

export function SessionDetailPage() {
  useDocumentTitle("Session");
  const { id = "" } = useParams();
  const decodedId = decodeURIComponent(id);

  const { data, isLoading } = useQuery({
    queryKey: ["session-detail", decodedId],
    queryFn: () => api.getSessionDetail(decodedId),
    enabled: Boolean(decodedId),
  });

  if (isLoading) {
    return <div className="py-16 text-center text-sm text-zinc-300">正在加载会话详情...</div>;
  }

  if (!data) {
    return (
      <EmptyState
        icon={Flag}
        title="未找到会话记录"
        description="请检查会话链接是否正确，或返回实时遥测页面。"
      />
    );
  }

  const { session, classification, laps } = data;

  return (
    <div className="space-y-5">
      <div>
        <Link to="/" className="inline-flex items-center gap-1 text-xs font-medium text-zinc-300 hover:text-white">
          <ArrowLeft className="h-3.5 w-3.5" /> 返回实时遥测
        </Link>
      </div>

      {/* Session Metadata Banner */}
      <Card>
        <CardContent className="p-4 sm:p-5 flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="space-y-1.5 min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="accent">
                <Flag className="h-3 w-3" /> {sessionTypeLabel(session.type)}
              </Badge>
              <span className="tabular-telemetry text-xs text-zinc-400 truncate">
                ID: {session.id}
              </span>
            </div>
            <h1 className="text-lg sm:text-xl font-bold text-white">
              {session.name} · {formatTrackName(session.trackName, session.trackId)}
            </h1>
          </div>

          <div className="flex flex-wrap gap-3 text-xs">
            <div className="rounded border border-[#26262b] bg-[#0a0a0b] px-3 py-2.5">
              <div className="flex items-center gap-1.5 font-semibold uppercase tracking-wide text-zinc-400">
                <Calendar className="h-3.5 w-3.5" /> DATE
              </div>
              <div className="mt-1 tabular-telemetry text-sm font-medium text-zinc-100">
                {formatTimestamp(session.startedAt)}
              </div>
            </div>
            <div className="rounded border border-[#26262b] bg-[#0a0a0b] px-3 py-2.5">
              <div className="flex items-center gap-1.5 font-semibold uppercase tracking-wide text-zinc-400">
                <Layers className="h-3.5 w-3.5" /> LAPS
              </div>
              <div className="mt-1 tabular-telemetry text-sm font-medium text-zinc-100">
                {session.driverCount} 车手 · {session.lapCount} 圈
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Classification Table */}
      <Card className="overflow-hidden">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Flag className="size-4 text-[#e10600]" />
            <CardTitle>Classification</CardTitle>
            <CountPill count={classification.length} />
          </div>
        </CardHeader>
        {classification.length === 0 ? (
          <EmptyState
            icon={Flag}
            title="暂无分级成绩"
            description="本场会话暂未产生任何完整圈速排名。"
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
                <TableHead className="text-right">LAPS</TableHead>
                <TableHead className="text-right">VALID</TableHead>
                <TableHead className="text-right">CUTS</TableHead>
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
                  <TableCell className="text-sm text-zinc-300">{row.carName || row.carModel}</TableCell>
                  <TableCell
                    className={cn(
                      "text-right tabular-telemetry font-semibold",
                      row.rank === 1 ? "text-[#a855f7]" : "text-white"
                    )}
                  >
                    {formatLapMs(row.bestLapMs)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-zinc-300">
                    {row.rank === 1 ? "—" : formatGapMs(row.gapMs)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-zinc-200">{row.totalLaps}</TableCell>
                  <TableCell className="text-right tabular-telemetry text-[#22c55e]">{row.validLaps}</TableCell>
                  <TableCell className="text-right tabular-telemetry">
                    <span className={row.cuts > 0 ? "text-red-400" : "text-zinc-400"}>{row.cuts}</span>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>

      {/* All Laps in Session */}
      <Card className="overflow-hidden">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Layers className="size-4 text-[#e10600]" />
            <CardTitle>All Laps</CardTitle>
            <CountPill count={laps.length} />
          </div>
        </CardHeader>
        {laps.length === 0 ? (
          <EmptyState
            icon={Layers}
            title="暂无跑圈明细"
            description="本场会话暂无任何完整圈速记录。"
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>DRIVER</TableHead>
                <TableHead>CAR</TableHead>
                <TableHead className="text-right">BEST</TableHead>
                <TableHead className="text-right">S1 / S2 / S3</TableHead>
                <TableHead className="text-center">STATUS</TableHead>
                <TableHead className="text-right">DATE</TableHead>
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
                  <TableCell className="text-sm text-zinc-300">{lap.carName || lap.carModel}</TableCell>
                  <TableCell className="text-right tabular-telemetry font-semibold text-white">
                    {formatLapMs(lap.lapMs)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-xs text-zinc-300 whitespace-nowrap">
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
        )}
      </Card>
    </div>
  );
}

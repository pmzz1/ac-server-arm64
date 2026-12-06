import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Search, Users } from "lucide-react";
import { api } from "@/api/client";
import { formatTrackName } from "@/lib/contentFormat";
import { formatRelativeTime } from "@/lib/format";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import { Badge } from "@/components/ui/Badge";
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

export function DriversPage() {
  useDocumentTitle("车手");
  const [search, setSearch] = useState("");
  const { data: drivers = [], isLoading } = useQuery({
    queryKey: ["drivers"],
    queryFn: api.getDrivers,
  });

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return drivers;
    return drivers.filter(
      (d) =>
        d.name.toLowerCase().includes(q) ||
        d.guid.toLowerCase().includes(q) ||
        (d.bestTrack || "").toLowerCase().includes(q)
    );
  }, [drivers, search]);

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h1 className="text-lg sm:text-xl font-bold text-[var(--text-primary)] flex items-center gap-2">
          <Users className="h-5 w-5 text-[#e10600]" />
          <span>车手</span>
        </h1>

        <div className="relative w-full sm:w-72">
          <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-[var(--text-muted)]" />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="搜索车手昵称、GUID 或赛道..."
            className="pl-9"
          />
        </div>
      </div>

      <Card className="overflow-hidden">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Users className="size-4 text-[#e10600]" />
            <CardTitle>车手列表</CardTitle>
            <CountPill count={filtered.length} />
          </div>
        </CardHeader>
        {isLoading ? (
          <div className="py-12 text-center text-sm text-[var(--text-secondary)]">
            正在加载车手列表...
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={Users}
            title="未找到匹配车手"
            description="尝试更换搜索关键字，或等待新车手加入服务器。"
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>车手</TableHead>
                <TableHead className="text-right">总圈数</TableHead>
                <TableHead className="text-right">有效圈</TableHead>
                <TableHead className="text-right hidden sm:table-cell">有效率</TableHead>
                <TableHead>常跑赛道</TableHead>
                <TableHead className="text-right">最近在线</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((d) => {
                const rate = d.totalLaps > 0 ? Math.round((d.validLaps / d.totalLaps) * 100) : 0;
                return (
                  <TableRow key={d.guid}>
                    <TableCell>
                      <Link
                        to={`/drivers/${encodeURIComponent(d.guid)}`}
                        className="font-semibold text-[var(--text-primary)] hover:text-[var(--accent-text)] hover:underline"
                      >
                        {d.name}
                      </Link>
                      <div className="tabular-telemetry text-xs text-[var(--text-muted)] truncate max-w-[10.5rem]">
                        {d.guid}
                      </div>
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry font-medium text-[var(--text-primary)]">
                      {d.totalLaps}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-[var(--sector-green)] font-medium">
                      {d.validLaps}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-[var(--text-secondary)] hidden sm:table-cell">
                      {rate}%
                    </TableCell>
                    <TableCell>
                      {d.bestTrack ? (
                        <Badge variant="outline">{formatTrackName(undefined, d.bestTrack)}</Badge>
                      ) : (
                        "—"
                      )}
                    </TableCell>
                    <TableCell className="text-right text-sm text-[var(--text-secondary)] whitespace-nowrap">
                      {formatRelativeTime(d.lastSeen)}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </Card>

      <Card className="sm:hidden">
        <CardContent className="p-4 text-sm text-[var(--text-secondary)] leading-relaxed">
          提示：表格支持左右滑动，点击车手名称即可进入个人遥测分析页。
        </CardContent>
      </Card>
    </div>
  );
}

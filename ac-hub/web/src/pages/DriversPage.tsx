import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Search, Users } from "lucide-react";
import { api } from "@/api/client";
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
  useDocumentTitle("Drivers");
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
        <h1 className="text-lg sm:text-xl font-bold text-white flex items-center gap-2">
          <Users className="h-5 w-5 text-[#e10600]" />
          <span>Drivers</span>
        </h1>

        <div className="relative w-full sm:w-72">
          <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-zinc-500" />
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
            <CardTitle>Drivers</CardTitle>
            <CountPill count={filtered.length} />
          </div>
        </CardHeader>
        {isLoading ? (
          <div className="py-12 text-center text-sm text-zinc-300">正在加载车手列表...</div>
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
                <TableHead>DRIVER</TableHead>
                <TableHead className="text-right">LAPS</TableHead>
                <TableHead className="text-right">VALID</TableHead>
                <TableHead className="text-right hidden sm:table-cell">RATE</TableHead>
                <TableHead>TRACK</TableHead>
                <TableHead className="text-right">LAST SEEN</TableHead>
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
                        className="font-semibold text-zinc-100 hover:text-[#ff4b45] hover:underline"
                      >
                        {d.name}
                      </Link>
                      <div className="tabular-telemetry text-xs text-zinc-400 truncate max-w-[10.5rem]">
                        {d.guid}
                      </div>
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry font-medium text-zinc-200">
                      {d.totalLaps}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-[#22c55e] font-medium">
                      {d.validLaps}
                    </TableCell>
                    <TableCell className="text-right tabular-telemetry text-zinc-300 hidden sm:table-cell">
                      {rate}%
                    </TableCell>
                    <TableCell>
                      {d.bestTrack ? <Badge variant="outline">{d.bestTrack}</Badge> : "—"}
                    </TableCell>
                    <TableCell className="text-right text-sm text-zinc-300 whitespace-nowrap">
                      {formatRelativeTime(d.lastSeen)}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </Card>

      {/* Mobile summary hint */}
      <Card className="sm:hidden">
        <CardContent className="p-4 text-sm text-zinc-300 leading-relaxed">
          提示：表格支持左右滑动，点击车手名称即可进入个人遥测分析页。
        </CardContent>
      </Card>
    </div>
  );
}

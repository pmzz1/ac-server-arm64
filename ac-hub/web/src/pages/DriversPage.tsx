import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Search, Users } from "lucide-react";
import { api } from "@/api/client";
import { formatRelativeTime } from "@/lib/format";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import { Badge } from "@/components/ui/Badge";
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

export function DriversPage() {
  useDocumentTitle("车手档案");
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
    <div className="space-y-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-lg sm:text-xl font-bold text-white flex items-center gap-2">
            <Users className="h-5 w-5 text-[#e10600]" />
            <span>车手档案库</span>
          </h1>
          <p className="text-xs sm:text-sm text-zinc-400">
            点击任意车手查看 PB 纪录、uPlot 圈速进步趋势与近期会话成绩。
          </p>
        </div>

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
        <CardHeader className="py-2.5">
          <CardTitle>已登记车手 ({filtered.length})</CardTitle>
        </CardHeader>
        {isLoading ? (
          <div className="py-12 text-center text-sm text-zinc-400">正在加载车手列表...</div>
        ) : filtered.length === 0 ? (
          <div className="py-12 text-center text-sm text-zinc-500">未找到匹配车手</div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>车手</TableHead>
                <TableHead className="text-right">总圈数</TableHead>
                <TableHead className="text-right">有效圈</TableHead>
                <TableHead className="text-right hidden sm:table-cell">有效率</TableHead>
                <TableHead>主力赛道</TableHead>
                <TableHead className="text-right">最近上线</TableHead>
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
                      <div className="tabular-telemetry text-[11px] text-zinc-500 truncate max-w-[180px]">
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
                    <TableCell className="text-right text-xs text-zinc-400 whitespace-nowrap">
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
        <CardContent className="p-3 text-xs text-zinc-400">
          提示：表格支持左右滑动，点击车手名称即可进入个人遥测分析页。
        </CardContent>
      </Card>
    </div>
  );
}

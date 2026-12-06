import { Link } from "react-router-dom";
import { Gauge } from "lucide-react";
import type { BestSectors, LiveCar } from "@/api/types";
import { cn } from "@/lib/cn";
import {
  formatGapMs,
  formatGear,
  formatLapMs,
  formatSectorMs,
  getSectorColorClass,
} from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/Card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/DataDisplay";

interface TimingTowerProps {
  cars: LiveCar[];
  bestSectors: BestSectors;
  selectedCarId: number | null;
  onSelectCar: (carId: number | null) => void;
}

export function TimingTower({ cars, bestSectors, selectedCarId, onSelectCar }: TimingTowerProps) {
  const sorted = [...cars]
    .filter((c) => c.connected)
    .sort((a, b) => (a.position || 999) - (b.position || 999));

  const overallBestLap = sorted.reduce<number | null>((min, c) => {
    if (c.bestLapMs && c.bestLapMs > 0 && (min === null || c.bestLapMs < min)) return c.bestLapMs;
    return min;
  }, null);

  return (
    <Card className="overflow-hidden">
      <CardHeader className="py-2.5">
        <div className="flex items-center gap-2">
          <Gauge className="h-4 w-4 text-[#e10600]" />
          <CardTitle>实时计时塔 (Timing Tower)</CardTitle>
        </div>
        <div className="flex items-center gap-2 text-[11px] text-zinc-400">
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-[#a855f7]" /> 全场最佳
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-[#22c55e]" /> PB
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-[#eab308]" /> 偏慢
          </span>
        </div>
      </CardHeader>

      {sorted.length === 0 ? (
        <div className="py-12 text-center text-sm text-zinc-500">当前赛道暂无在线车手</div>
      ) : (
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="w-10">Pos</TableHead>
              <TableHead>车手 / 车辆</TableHead>
              <TableHead className="text-right">最佳圈</TableHead>
              <TableHead className="text-right hidden sm:table-cell">上一圈</TableHead>
              <TableHead className="text-right">S1</TableHead>
              <TableHead className="text-right">S2</TableHead>
              <TableHead className="text-right">S3</TableHead>
              <TableHead className="text-right">Gap</TableHead>
              <TableHead className="text-right hidden lg:table-cell">速度 / 档位 / RPM</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {sorted.map((car) => {
              const isSelected = car.carId === selectedCarId;
              const isOverallBestLap = overallBestLap !== null && car.bestLapMs === overallBestLap;
              return (
                <TableRow
                  key={car.carId}
                  onClick={() => onSelectCar(isSelected ? null : car.carId)}
                  className={cn(
                    "cursor-pointer",
                    isSelected && "bg-[#e10600]/10 hover:bg-[#e10600]/15"
                  )}
                >
                  <TableCell className="tabular-telemetry font-bold">
                    <span
                      className={cn(
                        "inline-flex h-6 w-6 items-center justify-center rounded text-xs",
                        car.position === 1
                          ? "bg-[#a855f7]/20 text-[#d8b4fe] border border-[#a855f7]/40"
                          : "bg-[#1c1c22] text-zinc-200"
                      )}
                    >
                      {car.position || car.carId + 1}
                    </span>
                  </TableCell>
                  <TableCell>
                    <div className="flex flex-col min-w-[110px]">
                      <div className="flex items-center gap-1.5">
                        <Link
                          to={`/drivers/${encodeURIComponent(car.driverGuid)}`}
                          onClick={(e) => e.stopPropagation()}
                          className="font-semibold text-zinc-100 hover:text-[#ff4b45] hover:underline truncate max-w-[130px] sm:max-w-none"
                        >
                          {car.driverName}
                        </Link>
                        <Badge variant="outline" className="px-1 py-0 text-[10px]">
                          L{car.lapsCompleted}
                        </Badge>
                      </div>
                      <span className="text-[11px] text-zinc-400 truncate max-w-[140px] sm:max-w-[200px]">
                        {car.carName || car.carModel}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell
                    className={cn(
                      "text-right tabular-telemetry font-semibold whitespace-nowrap",
                      isOverallBestLap ? "text-[#a855f7]" : "text-zinc-100"
                    )}
                  >
                    {formatLapMs(car.bestLapMs)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-zinc-300 hidden sm:table-cell whitespace-nowrap">
                    {formatLapMs(car.lastLapMs)}
                  </TableCell>
                  <TableCell
                    className={cn(
                      "text-right tabular-telemetry whitespace-nowrap",
                      getSectorColorClass(car.lastS1Ms, car.bestS1Ms, bestSectors.s1Ms)
                    )}
                  >
                    {formatSectorMs(car.lastS1Ms)}
                  </TableCell>
                  <TableCell
                    className={cn(
                      "text-right tabular-telemetry whitespace-nowrap",
                      getSectorColorClass(car.lastS2Ms, car.bestS2Ms, bestSectors.s2Ms)
                    )}
                  >
                    {formatSectorMs(car.lastS2Ms)}
                  </TableCell>
                  <TableCell
                    className={cn(
                      "text-right tabular-telemetry whitespace-nowrap",
                      getSectorColorClass(car.lastS3Ms, car.bestS3Ms, bestSectors.s3Ms)
                    )}
                  >
                    {formatSectorMs(car.lastS3Ms)}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-zinc-300 whitespace-nowrap">
                    {car.position === 1 ? (
                      <span className="text-[#a855f7] font-medium">领跑</span>
                    ) : (
                      formatGapMs(car.gapMs)
                    )}
                  </TableCell>
                  <TableCell className="text-right tabular-telemetry text-xs text-zinc-300 hidden lg:table-cell whitespace-nowrap">
                    <span className="text-white font-medium">{Math.round(car.speedKmh)}</span>
                    <span className="text-zinc-500"> km/h · </span>
                    <span className="inline-block w-4 text-center rounded bg-[#1f1f26] text-[#eab308] font-bold">
                      {formatGear(car.gear)}
                    </span>
                    <span className="text-zinc-500"> · </span>
                    <span className="text-zinc-400">{car.rpm}</span>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
    </Card>
  );
}

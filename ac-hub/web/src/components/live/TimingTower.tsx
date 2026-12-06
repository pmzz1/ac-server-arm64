import { Link } from "react-router-dom";
import { ExternalLink, Gauge } from "lucide-react";
import type { BestSectors, LiveCar } from "@/api/types";
import { cn } from "@/lib/cn";
import {
  formatGear,
  formatIntervalSeconds,
  formatLapMs,
  formatSectorMs,
  getSectorColorClass,
} from "@/lib/format";
import { Card, CardHeader, CardTitle } from "@/components/ui/Card";

interface TimingTowerProps {
  cars: LiveCar[];
  bestSectors: BestSectors;
  selectedCarId: number | null;
  onSelectCar: (carId: number | null) => void;
}

const TEAM_COLORS = [
  { bg: "#e10600", text: "#ffffff" }, // 红
  { bg: "#3671c6", text: "#ffffff" }, // 蓝
  { bg: "#27f4d2", text: "#0a0a0b" }, // 青
  { bg: "#ff8000", text: "#0a0a0b" }, // 橙
  { bg: "#229971", text: "#ffffff" }, // 绿
  { bg: "#ff87bc", text: "#0a0a0b" }, // 粉
  { bg: "#005aff", text: "#ffffff" }, // 深蓝
  { bg: "#eab308", text: "#0a0a0b" }, // 金
  { bg: "#9333ea", text: "#ffffff" }, // 紫
  { bg: "#d4d4d8", text: "#0a0a0b" }, // 白灰
] as const;

function hashTeamColor(carModel: string, carSkin: string) {
  const key = `${carModel}|${carSkin}`;
  let h = 2166136261;
  for (let i = 0; i < key.length; i++) {
    h ^= key.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return TEAM_COLORS[(h >>> 0) % TEAM_COLORS.length];
}

function getDriverCode(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "DRV";
  const words = trimmed.split(/\s+/).filter(Boolean);
  if (words.length > 1) {
    const lastWordAscii = words[words.length - 1].replace(/[^A-Za-z]/g, "");
    if (lastWordAscii.length >= 2) {
      return lastWordAscii.slice(0, 3).toUpperCase();
    }
  }
  const ascii = trimmed.replace(/[^A-Za-z0-9]/g, "");
  if (ascii.length >= 2 && /^[A-Za-z0-9_.\s-]+$/.test(trimmed)) {
    return ascii.slice(0, 3).toUpperCase();
  }
  return Array.from(trimmed).slice(0, 3).join("").toUpperCase();
}

const MINI_SECTOR_COLORS: Record<number, string> = {
  0: "#3f3f46",
  1: "#eab308",
  2: "#22c55e",
  3: "#a855f7",
};

function normalizeMiniSectors(raw?: number[]): number[] {
  const out = new Array<number>(24).fill(0);
  if (!raw || raw.length === 0) return out;
  for (let i = 0; i < Math.min(24, raw.length); i++) {
    const v = raw[i];
    out[i] = v >= 0 && v <= 3 ? v : 0;
  }
  return out;
}

function formatPositionChange(delta: number) {
  if (delta > 0) {
    return <span className="tabular-telemetry text-xs font-semibold text-[#22c55e]">+{delta}</span>;
  }
  if (delta < 0) {
    return <span className="tabular-telemetry text-xs font-semibold text-red-400">−{Math.abs(delta)}</span>;
  }
  return <span className="tabular-telemetry text-xs text-zinc-500">−0</span>;
}

function GearArc({ gear, rpm }: { gear: number; rpm: number }) {
  const pct = Math.max(0.1, Math.min(1, rpm > 0 ? rpm / 18500 : gear > 0 ? gear / 8 : 0.15));
  const arcLen = 37.7; // pi * r (r=12)
  const dashOffset = arcLen * (1 - pct);
  return (
    <div className="relative flex flex-col items-center justify-center w-9 h-6">
      <svg viewBox="0 0 32 18" className="w-8 h-4 overflow-visible" aria-hidden="true">
        <path
          d="M 4 16 A 12 12 0 0 1 28 16"
          fill="none"
          stroke="#2a2a32"
          strokeWidth="2.5"
          strokeLinecap="round"
        />
        <path
          d="M 4 16 A 12 12 0 0 1 28 16"
          fill="none"
          stroke={pct > 0.85 ? "#e10600" : "#22c55e"}
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeDasharray={arcLen}
          strokeDashoffset={dashOffset}
        />
      </svg>
      <span className="tabular-telemetry -mt-2 text-xs font-bold leading-none text-white">
        {formatGear(gear)}
      </span>
    </div>
  );
}

function MiniSectorGroups({
  miniSectors,
  compact = false,
}: {
  miniSectors: number[];
  compact?: boolean;
}) {
  const groups = [
    miniSectors.slice(0, 8),
    miniSectors.slice(8, 16),
    miniSectors.slice(16, 24),
  ];
  return (
    <div className={cn("grid grid-cols-3", compact ? "gap-x-2" : "gap-x-3")}>
      {groups.map((grp, gi) => (
        <div key={gi} className="flex items-center justify-end gap-[2px]">
          {grp.map((state, bi) => (
            <span
              key={bi}
              className={cn("rounded-[1px]", compact ? "h-2.5 w-[3px]" : "h-3 w-[4px]")}
              style={{ backgroundColor: MINI_SECTOR_COLORS[state] ?? "#3f3f46" }}
            />
          ))}
        </div>
      ))}
    </div>
  );
}

function getPersonalBestSectorColor(
  valueMs: number | null | undefined,
  overallBestMs: number | null | undefined
): string {
  if (valueMs == null || valueMs <= 0) return "text-zinc-600";
  if (overallBestMs != null && overallBestMs > 0 && valueMs <= overallBestMs) {
    return "text-[#a855f7] font-semibold";
  }
  return "text-[#22c55e]";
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
    <Card className="overflow-hidden border-[#26262b] bg-[#0e0e12]">
      <CardHeader className="py-2.5 flex-wrap bg-[#121216]">
        <div className="flex items-center gap-2">
          <Gauge className="h-4 w-4 text-[#e10600]" />
          <CardTitle>实时计时塔 (F1 TV Telemetry)</CardTitle>
        </div>
        <div className="flex flex-wrap items-center gap-3 text-[11px] text-zinc-400">
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-[#a855f7]" /> 全场最佳
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-[#22c55e]" /> 个人最佳 / DRS区
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-[#eab308]" /> 偏慢
          </span>
        </div>
      </CardHeader>

      {sorted.length === 0 ? (
        <div className="py-12 text-center text-sm text-zinc-500">当前赛道暂无在线车手</div>
      ) : (
        <div className="divide-y divide-[#1f1f26]">
          {/* Desktop Column Header */}
          <div className="hidden md:grid md:grid-cols-[122px_34px_58px_118px_98px_minmax(186px,1fr)_38px] md:gap-1.5 md:px-2.5 lg:grid-cols-[152px_48px_72px_138px_118px_1fr_48px] lg:gap-2.5 lg:px-3 items-center bg-[#0b0b0e] py-1.5 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
            <div>名次 / 车号 / 车手</div>
            <div className="text-center">变化</div>
            <div className="text-center">档位 / 速度</div>
            <div>LAST / BEST</div>
            <div>INT / LDR</div>
            <div className="text-right pr-1">迷你扇区 · S1 / S2 / S3</div>
            <div className="text-center">圈数</div>
          </div>

          {sorted.map((car) => {
            const isSelected = car.carId === selectedCarId;
            const isLeader = car.position === 1;
            const teamColor = hashTeamColor(car.carModel || "", car.carSkin || "");
            const driverCode = getDriverCode(car.driverName);
            const carNumber = car.carId + 1;
            const miniSectors = normalizeMiniSectors(car.miniSectors);
            const lastLapInvalid = (car.lastLapCuts ?? 0) > 0;
            const intervalMs = car.intervalMs ?? 0;
            const posChange = car.positionChange ?? 0;

            // LAST lap coloring
            let lastLapColorClass = "text-zinc-100";
            if (lastLapInvalid) {
              lastLapColorClass = "text-red-400 line-through";
            } else if (
              car.lastLapMs &&
              car.lastLapMs > 0 &&
              overallBestLap &&
              car.lastLapMs <= overallBestLap
            ) {
              lastLapColorClass = "text-[#a855f7] font-semibold";
            } else if (
              car.lastLapMs &&
              car.lastLapMs > 0 &&
              car.bestLapMs &&
              car.lastLapMs <= car.bestLapMs
            ) {
              lastLapColorClass = "text-[#22c55e] font-medium";
            }

            const isBestOverall =
              car.bestLapMs && car.bestLapMs > 0 && overallBestLap && car.bestLapMs <= overallBestLap;

            // Sector row 1 (current sector with fallback to last completed sector)
            const curS1 = car.curS1Ms ?? 0;
            const s1Val = curS1 > 0 ? curS1 : car.lastS1Ms;
            const s1Fallback = !(curS1 > 0) && Boolean(car.lastS1Ms && car.lastS1Ms > 0);

            const curS2 = car.curS2Ms ?? 0;
            const s2Val = curS2 > 0 ? curS2 : car.lastS2Ms;
            const s2Fallback = !(curS2 > 0) && Boolean(car.lastS2Ms && car.lastS2Ms > 0);

            const s3Val = car.lastS3Ms;

            const s1Color = getSectorColorClass(s1Val, car.bestS1Ms, bestSectors.s1Ms);
            const s2Color = getSectorColorClass(s2Val, car.bestS2Ms, bestSectors.s2Ms);
            const s3Color = getSectorColorClass(s3Val, car.bestS3Ms, bestSectors.s3Ms);

            const intText = isLeader ? "LEADER" : formatIntervalSeconds(intervalMs);
            const ldrText = isLeader ? "LEADER" : formatIntervalSeconds(car.gapMs);
            const isDrsGap = !isLeader && intervalMs > 0 && intervalMs < 1000;

            return (
              <div
                key={car.carId}
                onClick={() => onSelectCar(isSelected ? null : car.carId)}
                title={`${car.driverName} · ${car.carName || car.carModel}`}
                className={cn(
                  "cursor-pointer transition-colors bg-[#101014]/90 hover:bg-[#18181f]",
                  isSelected && "bg-[#e10600]/12 hover:bg-[#e10600]/16 ring-1 ring-inset ring-[#e10600]/65"
                )}
              >
                {/* Desktop Row (>= md) */}
                <div className="hidden md:grid md:grid-cols-[122px_34px_58px_118px_98px_minmax(186px,1fr)_38px] md:gap-1.5 md:px-2.5 lg:grid-cols-[152px_48px_72px_138px_118px_1fr_48px] lg:gap-2.5 lg:px-3 items-center py-2">
                  {/* 1. Position + Car Number + 3-letter Team Badge */}
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      className={cn(
                        "tabular-telemetry w-5 text-center text-sm font-bold shrink-0",
                        isLeader ? "text-[#a855f7]" : "text-zinc-200"
                      )}
                    >
                      {car.position || carNumber}
                    </span>

                    <div
                      className={cn(
                        "inline-flex items-stretch overflow-hidden rounded border transition-all shrink-0",
                        isSelected
                          ? "border-white ring-1 ring-[#e10600] shadow-sm"
                          : "border-[#2b2b34]"
                      )}
                    >
                      <span
                        className="tabular-telemetry flex items-center justify-center px-1.5 py-0.5 text-[11px] font-extrabold leading-4"
                        style={
                          isSelected
                            ? { backgroundColor: "#ffffff", color: "#0a0a0b" }
                            : { backgroundColor: teamColor.bg, color: teamColor.text }
                        }
                      >
                        {carNumber}
                      </span>
                      <span
                        className={cn(
                          "tabular-telemetry flex items-center px-1.5 py-0.5 text-xs font-bold tracking-wider leading-4",
                          isSelected ? "bg-[#e10600] text-white" : "bg-[#1a1a21] text-zinc-100"
                        )}
                      >
                        {driverCode}
                      </span>
                    </div>

                    <Link
                      to={`/drivers/${encodeURIComponent(car.driverGuid)}`}
                      onClick={(e) => e.stopPropagation()}
                      title={`查看 ${car.driverName} 档案`}
                      className="text-zinc-500 hover:text-white p-0.5 rounded shrink-0"
                    >
                      <ExternalLink className="h-3 w-3" />
                    </Link>
                  </div>

                  {/* 2. Position Change */}
                  <div className="text-center">{formatPositionChange(posChange)}</div>

                  {/* 3. Gear / Speed */}
                  <div className="flex flex-col items-center justify-center leading-tight">
                    <GearArc gear={car.gear} rpm={car.rpm} />
                    <div className="mt-0.5 tabular-telemetry text-[11px] text-zinc-100 font-semibold whitespace-nowrap">
                      {Math.round(car.speedKmh)}
                      <span className="ml-0.5 text-[9px] font-normal text-zinc-500">km/h</span>
                    </div>
                  </div>

                  {/* 4. LAST / BEST */}
                  <div className="space-y-0.5">
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="text-[9px] font-semibold tracking-wider text-zinc-500">LAST</span>
                      <div className="flex items-center gap-1">
                        {lastLapInvalid && (
                          <span className="rounded bg-red-500/20 border border-red-500/40 px-1 text-[8px] font-bold text-red-400 leading-3">
                            INV
                          </span>
                        )}
                        <span className={cn("tabular-telemetry text-xs", lastLapColorClass)}>
                          {formatLapMs(car.lastLapMs)}
                        </span>
                      </div>
                    </div>
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="text-[9px] font-semibold tracking-wider text-zinc-500">BEST</span>
                      <span
                        className={cn(
                          "tabular-telemetry text-xs",
                          isBestOverall ? "text-[#a855f7] font-semibold" : "text-zinc-300"
                        )}
                      >
                        {formatLapMs(car.bestLapMs)}
                      </span>
                    </div>
                  </div>

                  {/* 5. INT / LDR */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between gap-1">
                      <span className="text-[9px] font-semibold tracking-wider text-zinc-500">INT</span>
                      {isLeader ? (
                        <span className="text-[10px] font-bold tracking-wider text-[#a855f7]">LEADER</span>
                      ) : (
                        <span
                          className={cn(
                            "tabular-telemetry inline-flex rounded-full border px-1.5 py-[1px] text-[10px] leading-tight",
                            isDrsGap
                              ? "border-[#22c55e]/75 bg-[#22c55e]/12 text-[#4ade80] font-semibold"
                              : "border-[#30303a] bg-[#14141a] text-zinc-200"
                          )}
                        >
                          {intText}
                        </span>
                      )}
                    </div>
                    <div className="flex items-center justify-between gap-1">
                      <span className="text-[9px] font-semibold tracking-wider text-zinc-500">LDR</span>
                      <span
                        className={cn(
                          "tabular-telemetry text-[11px]",
                          isLeader ? "text-[10px] font-semibold text-zinc-500" : "text-zinc-300"
                        )}
                      >
                        {ldrText}
                      </span>
                    </div>
                  </div>

                  {/* 6. 24 Mini Sectors + 2-Row Sector Times (Right-aligned) */}
                  <div className="ml-auto w-full max-w-[260px] space-y-1">
                    <MiniSectorGroups miniSectors={miniSectors} />
                    <div className="grid grid-cols-3 gap-x-3 text-right tabular-telemetry text-[11px] leading-tight">
                      <span className={cn(s1Color, s1Fallback && "opacity-65")}>
                        {formatSectorMs(s1Val)}
                      </span>
                      <span className={cn(s2Color, s2Fallback && "opacity-65")}>
                        {formatSectorMs(s2Val)}
                      </span>
                      <span className={s3Color}>{formatSectorMs(s3Val)}</span>
                    </div>
                    <div className="grid grid-cols-3 gap-x-3 text-right tabular-telemetry text-[11px] leading-tight">
                      <span className={getPersonalBestSectorColor(car.bestS1Ms, bestSectors.s1Ms)}>
                        {formatSectorMs(car.bestS1Ms)}
                      </span>
                      <span className={getPersonalBestSectorColor(car.bestS2Ms, bestSectors.s2Ms)}>
                        {formatSectorMs(car.bestS2Ms)}
                      </span>
                      <span className={getPersonalBestSectorColor(car.bestS3Ms, bestSectors.s3Ms)}>
                        {formatSectorMs(car.bestS3Ms)}
                      </span>
                    </div>
                  </div>

                  {/* 7. Far-right Circular Laps Completed Badge */}
                  <div className="flex items-center justify-center" title="已完成圈数">
                    <div
                      className={cn(
                        "flex h-8 w-8 flex-col items-center justify-center rounded-full border-2 bg-[#0b0b0f]",
                        isLeader ? "border-[#a855f7]/70" : "border-[#32323c]"
                      )}
                    >
                      <span className="tabular-telemetry text-xs font-bold leading-none text-white">
                        {car.lapsCompleted}
                      </span>
                    </div>
                  </div>
                </div>

                {/* Mobile Compact Card (< md, 375px safe, zero horizontal overflow) */}
                <div className="md:hidden px-3 py-2.5 space-y-2">
                  {/* Line 1: Pos + Car Badge + LAST/BEST + INT pill */}
                  <div className="flex items-center justify-between gap-2 min-w-0">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <span
                        className={cn(
                          "tabular-telemetry w-4 text-center text-xs font-bold shrink-0",
                          isLeader ? "text-[#a855f7]" : "text-zinc-200"
                        )}
                      >
                        {car.position || carNumber}
                      </span>
                      <div
                        className={cn(
                          "inline-flex items-stretch overflow-hidden rounded border shrink-0",
                          isSelected ? "border-white ring-1 ring-[#e10600]" : "border-[#2b2b34]"
                        )}
                      >
                        <span
                          className="tabular-telemetry px-1.5 py-0.5 text-[10px] font-extrabold"
                          style={
                            isSelected
                              ? { backgroundColor: "#ffffff", color: "#0a0a0b" }
                              : { backgroundColor: teamColor.bg, color: teamColor.text }
                          }
                        >
                          {carNumber}
                        </span>
                        <span
                          className={cn(
                            "tabular-telemetry px-1.5 py-0.5 text-[11px] font-bold tracking-wider",
                            isSelected ? "bg-[#e10600] text-white" : "bg-[#1a1a21] text-zinc-100"
                          )}
                        >
                          {driverCode}
                        </span>
                      </div>
                      <Link
                        to={`/drivers/${encodeURIComponent(car.driverGuid)}`}
                        onClick={(e) => e.stopPropagation()}
                        title={`查看 ${car.driverName} 档案`}
                        className="text-zinc-500 hover:text-white shrink-0"
                      >
                        <ExternalLink className="h-3 w-3" />
                      </Link>
                    </div>

                    <div className="flex items-center gap-2 min-w-0 shrink-0">
                      <div className="text-right leading-tight">
                        <div className="flex items-center justify-end gap-1">
                          <span className="text-[9px] text-zinc-500">L</span>
                          {lastLapInvalid && (
                            <span className="rounded bg-red-500/20 px-1 text-[8px] font-bold text-red-400">
                              INV
                            </span>
                          )}
                          <span className={cn("tabular-telemetry text-[11px]", lastLapColorClass)}>
                            {formatLapMs(car.lastLapMs)}
                          </span>
                        </div>
                        <div className="flex items-center justify-end gap-1">
                          <span className="text-[9px] text-zinc-500">B</span>
                          <span
                            className={cn(
                              "tabular-telemetry text-[11px]",
                              isBestOverall ? "text-[#a855f7] font-semibold" : "text-zinc-300"
                            )}
                          >
                            {formatLapMs(car.bestLapMs)}
                          </span>
                        </div>
                      </div>

                      {isLeader ? (
                        <span className="text-[10px] font-bold text-[#a855f7] shrink-0">LDR</span>
                      ) : (
                        <span
                          className={cn(
                            "tabular-telemetry inline-flex rounded-full border px-1.5 py-0.5 text-[10px] shrink-0",
                            isDrsGap
                              ? "border-[#22c55e]/75 bg-[#22c55e]/12 text-[#4ade80] font-semibold"
                              : "border-[#30303a] bg-[#14141a] text-zinc-200"
                          )}
                        >
                          {intText}
                        </span>
                      )}
                    </div>
                  </div>

                  {/* Line 2: 24 Mini Sectors + S1/S2/S3 Current/Last Row */}
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex-1 min-w-0 space-y-1">
                      <MiniSectorGroups miniSectors={miniSectors} compact />
                      <div className="grid grid-cols-3 gap-x-2 text-right tabular-telemetry text-[11px]">
                        <span className={cn(s1Color, s1Fallback && "opacity-65")}>
                          {formatSectorMs(s1Val)}
                        </span>
                        <span className={cn(s2Color, s2Fallback && "opacity-65")}>
                          {formatSectorMs(s2Val)}
                        </span>
                        <span className={s3Color}>{formatSectorMs(s3Val)}</span>
                      </div>
                    </div>

                    <div
                      title="已完成圈数"
                      className={cn(
                        "flex h-7 w-7 shrink-0 items-center justify-center rounded-full border-2 bg-[#0b0b0f]",
                        isLeader ? "border-[#a855f7]/70" : "border-[#32323c]"
                      )}
                    >
                      <span className="tabular-telemetry text-[11px] font-bold text-white">
                        {car.lapsCompleted}
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}

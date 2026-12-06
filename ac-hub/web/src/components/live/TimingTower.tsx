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
import { useTheme } from "@/lib/theme";
import { Card, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";

interface TimingTowerProps {
  cars: LiveCar[];
  bestSectors: BestSectors;
  selectedCarId: number | null;
  onSelectCar: (carId: number | null) => void;
}

const TEAM_COLORS = [
  { bg: "#e10600", text: "#ffffff" },
  { bg: "#3671c6", text: "#ffffff" },
  { bg: "#27f4d2", text: "#0a0a0b" },
  { bg: "#ff8000", text: "#0a0a0b" },
  { bg: "#229971", text: "#ffffff" },
  { bg: "#ff87bc", text: "#0a0a0b" },
  { bg: "#005aff", text: "#ffffff" },
  { bg: "#eab308", text: "#0a0a0b" },
  { bg: "#9333ea", text: "#ffffff" },
  { bg: "#d4d4d8", text: "#0a0a0b" },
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
    return (
      <span className="tabular-telemetry text-sm font-semibold text-[var(--sector-green)]">
        +{delta}
      </span>
    );
  }
  if (delta < 0) {
    return (
      <span className="tabular-telemetry text-sm font-semibold text-[var(--accent-text)]">
        −{Math.abs(delta)}
      </span>
    );
  }
  return <span className="tabular-telemetry text-sm text-[var(--text-muted)]">−0</span>;
}

function GearArc({ gear, rpm, isLight }: { gear: number; rpm: number; isLight: boolean }) {
  const pct = Math.max(0.1, Math.min(1, rpm > 0 ? rpm / 18500 : gear > 0 ? gear / 8 : 0.15));
  const arcLen = 37.7;
  const dashOffset = arcLen * (1 - pct);
  return (
    <div className="relative flex flex-col items-center justify-center w-10 h-6">
      <svg viewBox="0 0 32 18" className="w-8 h-4 overflow-visible" aria-hidden="true">
        <path
          d="M 4 16 A 12 12 0 0 1 28 16"
          fill="none"
          stroke={isLight ? "#d1d5db" : "#2a2a32"}
          strokeWidth="2.5"
          strokeLinecap="round"
        />
        <path
          d="M 4 16 A 12 12 0 0 1 28 16"
          fill="none"
          stroke={pct > 0.85 ? "#e10600" : isLight ? "#15803d" : "#22c55e"}
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeDasharray={arcLen}
          strokeDashoffset={dashOffset}
        />
      </svg>
      <span className="tabular-telemetry -mt-2 text-xs font-bold leading-none text-[var(--text-primary)]">
        {formatGear(gear)}
      </span>
    </div>
  );
}

function MiniSectorGroups({
  miniSectors,
  compact = false,
  isLight,
}: {
  miniSectors: number[];
  compact?: boolean;
  isLight: boolean;
}) {
  const colors: Record<number, string> = {
    0: isLight ? "#d4d8e1" : "#3f3f46",
    1: "var(--sector-yellow)",
    2: "var(--sector-green)",
    3: "var(--sector-purple)",
  };
  const groups = [
    miniSectors.slice(0, 8),
    miniSectors.slice(8, 16),
    miniSectors.slice(16, 24),
  ];
  return (
    <div className={cn("grid grid-cols-3", compact ? "gap-x-2" : "gap-x-3")}>
      {groups.map((grp, gi) => (
        <div key={gi} className="flex items-center justify-end gap-[0.125rem]">
          {grp.map((state, bi) => (
            <span
              key={bi}
              className={cn("rounded-[1px]", compact ? "h-2.5 w-[0.1875rem]" : "h-3 w-[0.25rem]")}
              style={{ backgroundColor: colors[state] ?? colors[0] }}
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
  if (valueMs == null || valueMs <= 0) return "text-[var(--text-muted)]";
  if (overallBestMs != null && overallBestMs > 0 && valueMs <= overallBestMs) {
    return "text-[var(--sector-purple)] font-semibold";
  }
  return "text-[var(--sector-green)]";
}

export function TimingTower({ cars, bestSectors, selectedCarId, onSelectCar }: TimingTowerProps) {
  const { theme } = useTheme();
  const isLight = theme === "light";

  const sorted = [...cars]
    .filter((c) => c.connected)
    .sort((a, b) => (a.position || 999) - (b.position || 999));

  const overallBestLap = sorted.reduce<number | null>((min, c) => {
    if (c.bestLapMs && c.bestLapMs > 0 && (min === null || c.bestLapMs < min)) return c.bestLapMs;
    return min;
  }, null);

  return (
    <Card className="overflow-hidden">
      <CardHeader className="py-3 flex-wrap bg-[var(--bg-subtle)]">
        <div className="flex items-center gap-2">
          <Gauge className="size-4 text-[#e10600]" />
          <CardTitle>Live Timing</CardTitle>
          <CountPill count={sorted.length} />
        </div>
        <div className="flex flex-wrap items-center gap-3 text-xs text-[var(--text-secondary)]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--sector-purple)]" /> 全场最佳
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--sector-green)]" /> 个人最佳 / DRS区
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--sector-yellow)]" /> 偏慢
          </span>
        </div>
      </CardHeader>

      {sorted.length === 0 ? (
        <EmptyState
          icon={Gauge}
          title="暂无车手在线"
          description="车手进入赛道后这里会实时显示圈速与扇区遥测。"
        />
      ) : (
        <div className="divide-y divide-[var(--border-subtle)]">
          {/* Desktop Column Header */}
          <div className="hidden lg:grid lg:grid-cols-[9.25rem_2.625rem_4.625rem_9.5rem_7.5rem_1fr_3.125rem] lg:gap-3 lg:px-4 items-center bg-[var(--bg-subtle)] py-2 text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
            <div>POS / DRIVER</div>
            <div className="text-center">CHG</div>
            <div className="text-center">GEAR</div>
            <div>LAST / BEST</div>
            <div>INT / GAP</div>
            <div className="text-right pr-1">S1 / S2 / S3</div>
            <div className="text-center">LAPS</div>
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

            let lastLapColorClass = "text-[var(--text-primary)]";
            if (lastLapInvalid) {
              lastLapColorClass = "text-[var(--accent-text)] line-through";
            } else if (
              car.lastLapMs &&
              car.lastLapMs > 0 &&
              overallBestLap &&
              car.lastLapMs <= overallBestLap
            ) {
              lastLapColorClass = "text-[var(--sector-purple)] font-semibold";
            } else if (
              car.lastLapMs &&
              car.lastLapMs > 0 &&
              car.bestLapMs &&
              car.lastLapMs <= car.bestLapMs
            ) {
              lastLapColorClass = "text-[var(--sector-green)] font-medium";
            }

            const isBestOverall =
              car.bestLapMs && car.bestLapMs > 0 && overallBestLap && car.bestLapMs <= overallBestLap;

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
                  "cursor-pointer transition-colors hover:bg-[var(--bg-hover)]",
                  isSelected && "ring-1 ring-inset ring-[#e10600]/65"
                )}
                style={isSelected ? { backgroundColor: "var(--row-selected-bg)" } : undefined}
              >
                {/* Desktop Row (>= lg) */}
                <div className="hidden lg:grid lg:grid-cols-[9.25rem_2.625rem_4.625rem_9.5rem_7.5rem_1fr_3.125rem] lg:gap-3 lg:px-4 items-center py-3">
                  {/* 1. Position + Car Number + 3-letter Team Badge */}
                  <div className="flex items-center gap-2 min-w-0">
                    <span
                      className={cn(
                        "tabular-telemetry w-5 text-center text-sm font-bold shrink-0",
                        isLeader ? "text-[var(--sector-purple)]" : "text-[var(--text-primary)]"
                      )}
                    >
                      {car.position || carNumber}
                    </span>

                    <div
                      className={cn(
                        "inline-flex items-stretch overflow-hidden rounded border transition-all shrink-0",
                        isSelected
                          ? "border-[#e10600] ring-1 ring-[#e10600] shadow-sm"
                          : "border-[var(--border-strong)]"
                      )}
                    >
                      <span
                        className="tabular-telemetry flex items-center justify-center px-1.5 py-0.5 text-xs font-extrabold leading-4"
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
                          "tabular-telemetry flex items-center px-2 py-0.5 text-xs font-bold tracking-wider leading-4",
                          isSelected
                            ? "bg-[#e10600] text-white"
                            : "bg-[var(--bg-elevated)] text-[var(--text-primary)]"
                        )}
                      >
                        {driverCode}
                      </span>
                    </div>

                    <Link
                      to={`/drivers/${encodeURIComponent(car.driverGuid)}`}
                      onClick={(e) => e.stopPropagation()}
                      title={`查看 ${car.driverName} 档案`}
                      className="text-[var(--text-muted)] hover:text-[var(--text-primary)] p-0.5 rounded shrink-0"
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                    </Link>
                  </div>

                  {/* 2. Position Change */}
                  <div className="text-center">{formatPositionChange(posChange)}</div>

                  {/* 3. Gear / Speed */}
                  <div className="flex flex-col items-center justify-center leading-tight">
                    <GearArc gear={car.gear} rpm={car.rpm} isLight={isLight} />
                    <div className="mt-0.5 tabular-telemetry text-xs text-[var(--text-primary)] font-semibold whitespace-nowrap">
                      {Math.round(car.speedKmh)}
                      <span className="ml-0.5 text-xs font-normal text-[var(--text-muted)]">km/h</span>
                    </div>
                  </div>

                  {/* 4. LAST / BEST */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-medium tracking-wide text-[var(--text-muted)]">LAST</span>
                      <div className="flex items-center gap-1">
                        {lastLapInvalid && (
                          <span className="rounded bg-[var(--badge-red-bg)] border border-[var(--badge-red-border)] px-1 text-xs font-bold text-[var(--badge-red-text)] leading-4">
                            INV
                          </span>
                        )}
                        <span className={cn("tabular-telemetry text-base leading-tight", lastLapColorClass)}>
                          {formatLapMs(car.lastLapMs)}
                        </span>
                      </div>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-medium tracking-wide text-[var(--text-muted)]">BEST</span>
                      <span
                        className={cn(
                          "tabular-telemetry text-base leading-tight",
                          isBestOverall
                            ? "text-[var(--sector-purple)] font-semibold"
                            : "text-[var(--text-secondary)]"
                        )}
                      >
                        {formatLapMs(car.bestLapMs)}
                      </span>
                    </div>
                  </div>

                  {/* 5. INT / LDR */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="text-xs font-medium tracking-wide text-[var(--text-muted)]">INT</span>
                      {isLeader ? (
                        <span className="text-xs font-bold tracking-wide text-[var(--sector-purple)]">
                          LEADER
                        </span>
                      ) : (
                        <span
                          className={cn(
                            "tabular-telemetry inline-flex rounded-full border px-2 py-0.5 text-xs leading-tight",
                            isDrsGap
                              ? "border-[var(--badge-green-border)] bg-[var(--badge-green-bg)] text-[var(--badge-green-text)] font-semibold"
                              : "border-[var(--border-strong)] bg-[var(--bg-subtle)] text-[var(--text-primary)]"
                          )}
                        >
                          {intText}
                        </span>
                      )}
                    </div>
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="text-xs font-medium tracking-wide text-[var(--text-muted)]">LDR</span>
                      <span
                        className={cn(
                          "tabular-telemetry text-xs",
                          isLeader ? "font-semibold text-[var(--text-muted)]" : "text-[var(--text-secondary)]"
                        )}
                      >
                        {ldrText}
                      </span>
                    </div>
                  </div>

                  {/* 6. 24 Mini Sectors + 2-Row Sector Times */}
                  <div className="ml-auto w-full max-w-[17rem] space-y-1">
                    <MiniSectorGroups miniSectors={miniSectors} isLight={isLight} />
                    <div className="grid grid-cols-3 gap-x-3 text-right tabular-telemetry text-sm leading-tight">
                      <span className={cn(s1Color, s1Fallback && "opacity-75")}>
                        {formatSectorMs(s1Val)}
                      </span>
                      <span className={cn(s2Color, s2Fallback && "opacity-75")}>
                        {formatSectorMs(s2Val)}
                      </span>
                      <span className={s3Color}>{formatSectorMs(s3Val)}</span>
                    </div>
                    <div className="grid grid-cols-3 gap-x-3 text-right tabular-telemetry text-sm leading-tight">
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
                        "flex h-9 w-9 flex-col items-center justify-center rounded-full border-2 bg-[var(--bg-subtle)]",
                        isLeader ? "border-[var(--sector-purple)]" : "border-[var(--border-strong)]"
                      )}
                    >
                      <span className="tabular-telemetry text-sm font-bold leading-none text-[var(--text-primary)]">
                        {car.lapsCompleted}
                      </span>
                    </div>
                  </div>
                </div>

                {/* Mobile & Tablet Compact Card (< lg) */}
                <div className="lg:hidden px-3 py-3 space-y-2.5">
                  <div className="flex items-center justify-between gap-2 min-w-0">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <span
                        className={cn(
                          "tabular-telemetry w-5 text-center text-sm font-bold shrink-0",
                          isLeader ? "text-[var(--sector-purple)]" : "text-[var(--text-primary)]"
                        )}
                      >
                        {car.position || carNumber}
                      </span>
                      <div
                        className={cn(
                          "inline-flex items-stretch overflow-hidden rounded border shrink-0",
                          isSelected ? "border-[#e10600] ring-1 ring-[#e10600]" : "border-[var(--border-strong)]"
                        )}
                      >
                        <span
                          className="tabular-telemetry px-1.5 py-0.5 text-xs font-extrabold"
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
                            "tabular-telemetry px-1.5 py-0.5 text-xs font-bold tracking-wider",
                            isSelected
                              ? "bg-[#e10600] text-white"
                              : "bg-[var(--bg-elevated)] text-[var(--text-primary)]"
                          )}
                        >
                          {driverCode}
                        </span>
                      </div>
                      <Link
                        to={`/drivers/${encodeURIComponent(car.driverGuid)}`}
                        onClick={(e) => e.stopPropagation()}
                        title={`查看 ${car.driverName} 档案`}
                        className="text-[var(--text-muted)] hover:text-[var(--text-primary)] shrink-0"
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                      </Link>
                    </div>

                    <div className="flex items-center gap-2 min-w-0 shrink-0">
                      <div className="text-right leading-tight space-y-0.5">
                        <div className="flex items-center justify-end gap-1">
                          <span className="text-xs font-medium text-[var(--text-muted)]">L</span>
                          {lastLapInvalid && (
                            <span className="rounded bg-[var(--badge-red-bg)] border border-[var(--badge-red-border)] px-1 text-xs font-bold text-[var(--badge-red-text)]">
                              INV
                            </span>
                          )}
                          <span className={cn("tabular-telemetry text-sm", lastLapColorClass)}>
                            {formatLapMs(car.lastLapMs)}
                          </span>
                        </div>
                        <div className="flex items-center justify-end gap-1">
                          <span className="text-xs font-medium text-[var(--text-muted)]">B</span>
                          <span
                            className={cn(
                              "tabular-telemetry text-sm",
                              isBestOverall
                                ? "text-[var(--sector-purple)] font-semibold"
                                : "text-[var(--text-secondary)]"
                            )}
                          >
                            {formatLapMs(car.bestLapMs)}
                          </span>
                        </div>
                      </div>

                      {isLeader ? (
                        <span className="text-xs font-bold text-[var(--sector-purple)] shrink-0">
                          LDR
                        </span>
                      ) : (
                        <span
                          className={cn(
                            "tabular-telemetry inline-flex rounded-full border px-2 py-0.5 text-xs shrink-0",
                            isDrsGap
                              ? "border-[var(--badge-green-border)] bg-[var(--badge-green-bg)] text-[var(--badge-green-text)] font-semibold"
                              : "border-[var(--border-strong)] bg-[var(--bg-subtle)] text-[var(--text-primary)]"
                          )}
                        >
                          {intText}
                        </span>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center justify-between gap-3">
                    <div className="flex-1 min-w-0 space-y-1.5">
                      <MiniSectorGroups miniSectors={miniSectors} compact isLight={isLight} />
                      <div className="grid grid-cols-3 gap-x-2 text-right tabular-telemetry text-sm">
                        <span className={cn(s1Color, s1Fallback && "opacity-75")}>
                          {formatSectorMs(s1Val)}
                        </span>
                        <span className={cn(s2Color, s2Fallback && "opacity-75")}>
                          {formatSectorMs(s2Val)}
                        </span>
                        <span className={s3Color}>{formatSectorMs(s3Val)}</span>
                      </div>
                    </div>

                    <div
                      title="已完成圈数"
                      className={cn(
                        "flex h-8 w-8 shrink-0 items-center justify-center rounded-full border-2 bg-[var(--bg-subtle)]",
                        isLeader ? "border-[var(--sector-purple)]" : "border-[var(--border-strong)]"
                      )}
                    >
                      <span className="tabular-telemetry text-xs font-bold text-[var(--text-primary)]">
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

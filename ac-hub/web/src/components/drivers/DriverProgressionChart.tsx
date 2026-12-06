import { useEffect, useMemo, useRef } from "react";
import uPlot from "uplot";
import { TrendingUp } from "lucide-react";
import type { DriverProgressionPoint } from "@/api/types";
import { formatLapMs } from "@/lib/format";
import { useTheme } from "@/lib/theme";
import { EmptyState } from "@/components/ui/EmptyState";

interface DriverProgressionChartProps {
  points: DriverProgressionPoint[];
}

export function DriverProgressionChart({ points }: DriverProgressionChartProps) {
  const { theme } = useTheme();
  const containerRef = useRef<HTMLDivElement | null>(null);

  const chartData = useMemo(() => {
    const sorted = [...points].sort((a, b) => a.recordedAt - b.recordedAt);
    const xs: number[] = [];
    const validYs: Array<number | null> = [];
    const invalidYs: Array<number | null> = [];

    for (const p of sorted) {
      xs.push(p.recordedAt);
      const sec = p.lapMs / 1000;
      if (p.valid) {
        validYs.push(sec);
        invalidYs.push(null);
      } else {
        validYs.push(null);
        invalidYs.push(sec);
      }
    }
    return { xs, validYs, invalidYs };
  }, [points]);

  useEffect(() => {
    const el = containerRef.current;
    if (!el || chartData.xs.length === 0) return;

    const isLight = theme === "light";
    const isDesktop = () => window.matchMedia("(min-width: 55rem)").matches;
    const desktop = isDesktop();
    const getWidth = () => Math.max(260, el.clientWidth || 320);
    const getHeight = () => (isDesktop() ? 350 : 260);

    const minTs = chartData.xs[0];
    const maxTs = chartData.xs[chartData.xs.length - 1];
    const isNarrowX = maxTs - minTs < 60;
    const fixedMinX = minTs - 1800;
    const fixedMaxX = maxTs + 1800;

    const axisFont = desktop
      ? "15px 'JetBrains Mono', monospace"
      : "11px 'JetBrains Mono', monospace";
    const axisStroke = isLight ? "#4b5563" : "#71717a";
    const gridStroke = isLight ? "#e5e7eb" : "rgba(255,255,255,0.05)";
    const tickStroke = isLight ? "#d1d5db" : "#27272a";
    const pointOutline = isLight ? "#ffffff" : "#0a0a0b";
    const validColor = isLight ? "#15803d" : "#22c55e";
    const invalidColor = isLight ? "#dc2626" : "#ef4444";

    const opts: uPlot.Options = {
      width: getWidth(),
      height: getHeight(),
      padding: desktop ? [18, 22, 10, 10] : [14, 16, 8, 8],
      cursor: {
        drag: { x: true, y: false },
      },
      scales: {
        x: isNarrowX
          ? {
              time: true,
              auto: false,
              min: fixedMinX,
              max: fixedMaxX,
              range: () => [fixedMinX, fixedMaxX],
            }
          : {
              time: true,
            },
        y: { auto: true },
      },
      axes: [
        {
          stroke: axisStroke,
          grid: { stroke: gridStroke, width: 1 },
          ticks: { stroke: tickStroke },
          font: axisFont,
        },
        {
          stroke: axisStroke,
          grid: { stroke: gridStroke, width: 1 },
          ticks: { stroke: tickStroke },
          size: desktop ? 92 : 68,
          font: axisFont,
          values: (_u, vals) => vals.map((v) => formatLapMs(v * 1000)),
        },
      ],
      series: [
        {
          label: "时间",
        },
        {
          label: "有效圈",
          stroke: validColor,
          width: desktop ? 2.5 : 2,
          spanGaps: true,
          points: {
            show: true,
            size: desktop ? 8 : 6,
            fill: validColor,
            stroke: pointOutline,
            width: 1.5,
          },
          value: (_u, v) => (v == null ? "—" : formatLapMs(v * 1000)),
        },
        {
          label: "无效圈 (Cut)",
          stroke: invalidColor,
          width: 0,
          points: {
            show: true,
            size: desktop ? 9 : 7,
            fill: invalidColor,
            stroke: pointOutline,
            width: 1.5,
          },
          value: (_u, v) => (v == null ? "—" : `${formatLapMs(v * 1000)} (无效)`),
        },
      ],
    };

    const plot = new uPlot(opts, [chartData.xs, chartData.validYs, chartData.invalidYs], el);

    let resizeRafId = 0;
    const observer = new ResizeObserver(() => {
      if (resizeRafId) cancelAnimationFrame(resizeRafId);
      resizeRafId = requestAnimationFrame(() => {
        resizeRafId = 0;
        if (!el) return;
        plot.setSize({ width: getWidth(), height: getHeight() });
      });
    });
    observer.observe(el);

    return () => {
      if (resizeRafId) cancelAnimationFrame(resizeRafId);
      observer.disconnect();
      plot.destroy();
    };
  }, [chartData, theme]);

  if (points.length === 0) {
    return (
      <EmptyState
        icon={TrendingUp}
        title="暂无趋势数据"
        description="当前赛道与车型组合暂未记录到圈速。"
      />
    );
  }

  return <div ref={containerRef} className="w-full overflow-hidden" />;
}

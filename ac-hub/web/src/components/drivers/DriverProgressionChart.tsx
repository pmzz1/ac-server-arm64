import { useEffect, useMemo, useRef } from "react";
import uPlot from "uplot";
import { TrendingUp } from "lucide-react";
import type { DriverProgressionPoint } from "@/api/types";
import { formatLapMs } from "@/lib/format";
import { EmptyState } from "@/components/ui/EmptyState";

interface DriverProgressionChartProps {
  points: DriverProgressionPoint[];
}

export function DriverProgressionChart({ points }: DriverProgressionChartProps) {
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

    const isDesktop = () => window.matchMedia("(min-width: 50rem)").matches;
    const scaleFactor = isDesktop() ? 1.25 : 1;
    const getWidth = () => Math.max(260, el.clientWidth || 320);
    const getHeight = () => Math.round(260 * (isDesktop() ? 1.25 : 1));

    const minTs = chartData.xs[0];
    const maxTs = chartData.xs[chartData.xs.length - 1];
    const isNarrowX = maxTs - minTs < 60;
    const fixedMinX = minTs - 1800;
    const fixedMaxX = maxTs + 1800;

    const axisFont = `${Math.round(11 * scaleFactor)}px 'JetBrains Mono', monospace`;

    const opts: uPlot.Options = {
      width: getWidth(),
      height: getHeight(),
      padding: [
        Math.round(14 * scaleFactor),
        Math.round(16 * scaleFactor),
        Math.round(8 * scaleFactor),
        Math.round(8 * scaleFactor),
      ],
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
          stroke: "#71717a",
          grid: { stroke: "rgba(255,255,255,0.05)", width: 1 },
          ticks: { stroke: "#27272a" },
          font: axisFont,
        },
        {
          stroke: "#71717a",
          grid: { stroke: "rgba(255,255,255,0.05)", width: 1 },
          ticks: { stroke: "#27272a" },
          size: Math.round(68 * scaleFactor),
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
          stroke: "#22c55e",
          width: 2 * scaleFactor,
          spanGaps: true,
          points: {
            show: true,
            size: Math.round(6 * scaleFactor),
            fill: "#22c55e",
            stroke: "#0a0a0b",
            width: 1.5,
          },
          value: (_u, v) => (v == null ? "—" : formatLapMs(v * 1000)),
        },
        {
          label: "无效圈 (Cut)",
          stroke: "#ef4444",
          width: 0,
          points: {
            show: true,
            size: Math.round(7 * scaleFactor),
            fill: "#ef4444",
            stroke: "#0a0a0b",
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
  }, [chartData]);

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

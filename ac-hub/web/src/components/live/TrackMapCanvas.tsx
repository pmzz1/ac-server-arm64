import { useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Compass, Crosshair } from "lucide-react";
import { api } from "@/api/client";
import type { LiveCar, TrackMapData } from "@/api/types";
import { getDisplayContentName } from "@/lib/contentFormat";
import { formatGear, formatLapMs } from "@/lib/format";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";

interface TrackMapCanvasProps {
  trackId: string;
  trackName: string;
  cars: LiveCar[];
  selectedCarId: number | null;
  onSelectCar: (carId: number | null) => void;
}

interface InterpolatedCar {
  x: number;
  z: number;
  targetX: number;
  targetZ: number;
  car: LiveCar;
  screenX: number;
  screenY: number;
}

const CAR_PALETTE = [
  "#e10600",
  "#38bdf8",
  "#22c55e",
  "#f59e0b",
  "#a855f7",
  "#ec4899",
  "#14b8a6",
  "#f97316",
];

function getCarColor(car: LiveCar): string {
  if (car.position === 1) return "#a855f7";
  return CAR_PALETTE[car.carId % CAR_PALETTE.length];
}

export function TrackMapCanvas({
  trackId,
  trackName,
  cars,
  selectedCarId,
  onSelectCar,
}: TrackMapCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const interpRef = useRef<Map<number, InterpolatedCar>>(new Map());
  const imageRef = useRef<HTMLImageElement | null>(null);
  const [imageReady, setImageReady] = useState(false);
  const [hoveredCar, setHoveredCar] = useState<{ car: LiveCar; x: number; y: number } | null>(null);

  const { data: mapData } = useQuery<TrackMapData>({
    queryKey: ["track-map", trackId],
    queryFn: () => api.getTrackMap(trackId),
    enabled: Boolean(trackId),
    staleTime: 60000,
  });

  // Preload track image when mode === "image"
  useEffect(() => {
    setImageReady(false);
    imageRef.current = null;
    if (mapData?.mode === "image" && mapData.imageUrl) {
      const img = new Image();
      img.crossOrigin = "anonymous";
      img.onload = () => {
        imageRef.current = img;
        setImageReady(true);
      };
      img.onerror = () => {
        imageRef.current = null;
        setImageReady(false);
      };
      img.src = mapData.imageUrl;
    }
  }, [mapData?.mode, mapData?.imageUrl]);

  // Sync latest 5Hz car targets into interpolation map
  useEffect(() => {
    const map = interpRef.current;
    const activeIds = new Set<number>();
    for (const car of cars) {
      if (!car.connected) continue;
      activeIds.add(car.carId);
      const existing = map.get(car.carId);
      if (existing) {
        const dist = Math.hypot(car.pos.x - existing.x, car.pos.z - existing.z);
        // Snap immediately if teleported (e.g., returned to pit), otherwise lerp smoothly
        if (dist > 350) {
          existing.x = car.pos.x;
          existing.z = car.pos.z;
        }
        existing.targetX = car.pos.x;
        existing.targetZ = car.pos.z;
        existing.car = car;
      } else {
        map.set(car.carId, {
          x: car.pos.x,
          z: car.pos.z,
          targetX: car.pos.x,
          targetZ: car.pos.z,
          car,
          screenX: 0,
          screenY: 0,
        });
      }
    }
    for (const id of map.keys()) {
      if (!activeIds.has(id)) map.delete(id);
    }
  }, [cars]);

  const outlineBounds = useMemo(() => {
    const pts = mapData?.outline;
    if (!pts || pts.length === 0) return null;
    let minX = Infinity;
    let maxX = -Infinity;
    let minZ = Infinity;
    let maxZ = -Infinity;
    for (const p of pts) {
      if (p.x < minX) minX = p.x;
      if (p.x > maxX) maxX = p.x;
      if (p.z < minZ) minZ = p.z;
      if (p.z > maxZ) maxZ = p.z;
    }
    return {
      minX,
      maxX,
      minZ,
      maxZ,
      spanX: Math.max(10, maxX - minX),
      spanZ: Math.max(10, maxZ - minZ),
    };
  }, [mapData?.outline]);

  // 60fps requestAnimationFrame render loop
  useEffect(() => {
    let rafId = 0;
    let lastTime = performance.now();

    const draw = (now: number) => {
      const dt = Math.min(0.1, (now - lastTime) / 1000);
      lastTime = now;

      const canvas = canvasRef.current;
      const container = containerRef.current;
      if (!canvas || !container) {
        rafId = requestAnimationFrame(draw);
        return;
      }

      const rect = container.getBoundingClientRect();
      const width = Math.max(260, Math.floor(rect.width));
      const height = Math.max(260, Math.floor(rect.height));
      const dpr = window.devicePixelRatio || 1;

      if (canvas.width !== Math.floor(width * dpr) || canvas.height !== Math.floor(height * dpr)) {
        canvas.width = Math.floor(width * dpr);
        canvas.height = Math.floor(height * dpr);
      }

      const ctx = canvas.getContext("2d");
      if (!ctx) {
        rafId = requestAnimationFrame(draw);
        return;
      }

      ctx.save();
      ctx.scale(dpr, dpr);
      const uiScale = window.matchMedia("(min-width: 50rem)").matches ? 1.25 : 1;

      // Background + subtle telemetry grid
      ctx.fillStyle = "#0b0b0e";
      ctx.fillRect(0, 0, width, height);

      ctx.strokeStyle = "rgba(255,255,255,0.03)";
      ctx.lineWidth = 1;
      const gridStep = Math.round(36 * uiScale);
      for (let gx = gridStep; gx < width; gx += gridStep) {
        ctx.beginPath();
        ctx.moveTo(gx, 0);
        ctx.lineTo(gx, height);
        ctx.stroke();
      }
      for (let gy = gridStep; gy < height; gy += gridStep) {
        ctx.beginPath();
        ctx.moveTo(0, gy);
        ctx.lineTo(width, gy);
        ctx.stroke();
      }

      let projectPoint: ((wx: number, wz: number) => { sx: number; sy: number }) | null = null;

      if (mapData?.mode === "image" && imageReady && imageRef.current && mapData.mapIni) {
        const ini = mapData.mapIni;
        const img = imageRef.current;
        const imgW = ini.width || img.naturalWidth || 1000;
        const imgH = ini.height || img.naturalHeight || 1000;
        const pad = 16;
        const scale = Math.min((width - pad * 2) / imgW, (height - pad * 2) / imgH);
        const drawW = imgW * scale;
        const drawH = imgH * scale;
        const originX = (width - drawW) / 2;
        const originY = (height - drawH) / 2;

        ctx.globalAlpha = 0.85;
        ctx.drawImage(img, originX, originY, drawW, drawH);
        ctx.globalAlpha = 1;

        const sf = ini.scaleFactor || 1;
        projectPoint = (wx: number, wz: number) => {
          const px = (wx + ini.xOffset) / sf;
          const pz = (wz + ini.zOffset) / sf;
          return {
            sx: originX + px * scale,
            sy: originY + pz * scale,
          };
        };
      } else if (mapData?.outline && mapData.outline.length > 2 && outlineBounds) {
        const pad = 34;
        const scale = Math.min(
          (width - pad * 2) / outlineBounds.spanX,
          (height - pad * 2) / outlineBounds.spanZ
        );
        const offsetX = (width - outlineBounds.spanX * scale) / 2;
        const offsetY = (height - outlineBounds.spanZ * scale) / 2;

        projectPoint = (wx: number, wz: number) => ({
          sx: offsetX + (wx - outlineBounds.minX) * scale,
          sy: offsetY + (wz - outlineBounds.minZ) * scale,
        });

        const pts = mapData.outline;
        // Outer glow / border
        ctx.beginPath();
        pts.forEach((p, idx) => {
          const { sx, sy } = projectPoint!(p.x, p.z);
          if (idx === 0) ctx.moveTo(sx, sy);
          else ctx.lineTo(sx, sy);
        });
        ctx.closePath();
        ctx.lineJoin = "round";
        ctx.lineCap = "round";
        ctx.strokeStyle = "#26262f";
        ctx.lineWidth = 11;
        ctx.stroke();

        // Tarmac core
        ctx.strokeStyle = "#3f3f4a";
        ctx.lineWidth = 6.5;
        ctx.stroke();

        // Racing centerline
        ctx.strokeStyle = "rgba(255,255,255,0.18)";
        ctx.lineWidth = 1.2;
        ctx.stroke();

        // Start/Finish line marker at s ~ 0
        const sf0 = projectPoint(pts[0].x, pts[0].z);
        const sf1 = projectPoint(pts[1].x, pts[1].z);
        const angle = Math.atan2(sf1.sy - sf0.sy, sf1.sx - sf0.sx) + Math.PI / 2;
        ctx.save();
        ctx.translate(sf0.sx, sf0.sy);
        ctx.rotate(angle);
        ctx.fillStyle = "#e10600";
        ctx.fillRect(-9, -2, 18, 4);
        ctx.restore();
      }

      // Interpolate & draw cars
      if (projectPoint) {
        const alpha = 1 - Math.exp(-dt * 12);
        const list = Array.from(interpRef.current.values()).sort((a, b) => {
          // Draw selected or leader last so they render on top
          const aScore = (a.car.carId === selectedCarId ? 2 : 0) + (a.car.position === 1 ? 1 : 0);
          const bScore = (b.car.carId === selectedCarId ? 2 : 0) + (b.car.position === 1 ? 1 : 0);
          return aScore - bScore;
        });

        for (const item of list) {
          item.x += (item.targetX - item.x) * alpha;
          item.z += (item.targetZ - item.z) * alpha;
          const { sx, sy } = projectPoint(item.x, item.z);
          item.screenX = sx;
          item.screenY = sy;

          const isSelected = item.car.carId === selectedCarId;
          const isLeader = item.car.position === 1;
          const color = getCarColor(item.car);

          if (isSelected || isLeader) {
            const pulse = (10 + Math.sin(now / 180) * 2.2) * uiScale;
            ctx.beginPath();
            ctx.arc(sx, sy, isSelected ? pulse : 9.5 * uiScale, 0, Math.PI * 2);
            ctx.strokeStyle = isSelected ? "#e10600" : "#a855f7";
            ctx.lineWidth = 2 * uiScale;
            ctx.stroke();
          }

          // Car dot
          ctx.beginPath();
          ctx.arc(sx, sy, (isSelected ? 6.5 : 5.5) * uiScale, 0, Math.PI * 2);
          ctx.fillStyle = color;
          ctx.fill();
          ctx.strokeStyle = "#0a0a0b";
          ctx.lineWidth = 1.5 * uiScale;
          ctx.stroke();

          // Short label badge next to dot
          const shortTag = `P${item.car.position || item.car.carId + 1} ${item.car.driverName.slice(0, 6)}`;
          ctx.font = `600 ${Math.round(10 * uiScale)}px 'JetBrains Mono', monospace`;
          const tw = ctx.measureText(shortTag).width;
          const bx = sx + 8 * uiScale;
          const by = sy - 7 * uiScale;
          ctx.fillStyle = isSelected ? "rgba(225,6,0,0.88)" : "rgba(19,19,22,0.86)";
          ctx.strokeStyle = isSelected ? "#ff4b45" : "#2f2f38";
          ctx.lineWidth = 1;
          ctx.beginPath();
          ctx.roundRect(bx, by, tw + 8 * uiScale, 15 * uiScale, 3 * uiScale);
          ctx.fill();
          ctx.stroke();

          ctx.fillStyle = "#f4f4f5";
          ctx.fillText(shortTag, bx + 4 * uiScale, by + 11 * uiScale);
        }
      }

      ctx.restore();
      rafId = requestAnimationFrame(draw);
    };

    rafId = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(rafId);
  }, [mapData, imageReady, outlineBounds, selectedCarId]);

  const handlePointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const rect = canvas.getBoundingClientRect();
    const px = e.clientX - rect.left;
    const py = e.clientY - rect.top;

    let closest: { car: LiveCar; dist: number; x: number; y: number } | null = null;
    for (const item of interpRef.current.values()) {
      const dist = Math.hypot(item.screenX - px, item.screenY - py);
      if (dist <= 18 && (!closest || dist < closest.dist)) {
        closest = { car: item.car, dist, x: item.screenX, y: item.screenY };
      }
    }
    setHoveredCar(closest ? { car: closest.car, x: closest.x, y: closest.y } : null);
  };

  const handleClick = (e: React.MouseEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const rect = canvas.getBoundingClientRect();
    const px = e.clientX - rect.left;
    const py = e.clientY - rect.top;

    let closestId: number | null = null;
    let minDist = 20;
    for (const item of interpRef.current.values()) {
      const dist = Math.hypot(item.screenX - px, item.screenY - py);
      if (dist < minDist) {
        minDist = dist;
        closestId = item.car.carId;
      }
    }
    onSelectCar(closestId === selectedCarId ? null : closestId);
  };

  const displayTrackName = trackId
    ? getDisplayContentName(trackName, trackId)
    : "—";

  return (
    <Card className="overflow-hidden flex flex-col">
      <CardHeader className="py-3">
        <div className="flex items-center gap-2 min-w-0">
          <Compass className="size-4 text-[#e10600] shrink-0" />
          <CardTitle>Track Map</CardTitle>
        </div>
        <div className="flex items-center gap-2 shrink-0 min-w-0">
          <span className="text-xs text-zinc-300 truncate max-w-[10rem] sm:max-w-xs">
            {displayTrackName}
          </span>
          {selectedCarId !== null && (
            <button
              type="button"
              onClick={() => onSelectCar(null)}
              className="inline-flex items-center gap-1 rounded border border-[#e10600]/40 bg-[#e10600]/15 px-2 py-0.5 text-xs text-[#ff6862] hover:bg-[#e10600]/25 cursor-pointer"
            >
              <Crosshair className="h-3 w-3" />
              取消锁定
            </button>
          )}
        </div>
      </CardHeader>
      <CardContent className="p-0">
        <div ref={containerRef} className="relative h-[18.75rem] sm:h-[21.5rem] w-full select-none">
          <canvas
            ref={canvasRef}
            onPointerMove={handlePointerMove}
            onPointerLeave={() => setHoveredCar(null)}
            onClick={handleClick}
            className="block h-full w-full cursor-crosshair"
          />
          {!((mapData?.mode === "image" && imageReady && mapData.mapIni) ||
            (mapData?.outline && mapData.outline.length > 2 && outlineBounds)) && (
            <div className="pointer-events-none absolute inset-0 flex items-center justify-center px-4">
              <EmptyState
                icon={Compass}
                title="暂无赛道地图"
                description="有有效圈完成时将自动采集赛道轮廓。"
              />
            </div>
          )}
          {hoveredCar && (
            <div
              className="pointer-events-none absolute z-10 w-56 rounded-md border border-[#32323c] bg-[#131316]/95 p-3 text-xs shadow-xl backdrop-blur-xs"
              style={{
                left: Math.min(Math.max(8, hoveredCar.x + 12), (containerRef.current?.clientWidth || 320) - 232),
                top: Math.max(8, hoveredCar.y - 40),
              }}
            >
              <div className="flex items-center justify-between gap-2 text-sm font-semibold text-white">
                <span className="truncate">
                  P{hoveredCar.car.position} {hoveredCar.car.driverName}
                </span>
                <span className="tabular-telemetry text-[#e10600]">#{hoveredCar.car.carId}</span>
              </div>
              <div className="mt-0.5 truncate text-xs text-zinc-300">{hoveredCar.car.carName}</div>
              <div className="mt-2 grid grid-cols-3 gap-1.5 border-t border-[#26262b] pt-2 text-xs">
                <div>
                  <span className="text-zinc-400 block">SPEED</span>
                  <span className="tabular-telemetry text-zinc-100">{Math.round(hoveredCar.car.speedKmh)} km/h</span>
                </div>
                <div>
                  <span className="text-zinc-400 block">GEAR</span>
                  <span className="tabular-telemetry text-zinc-100">{formatGear(hoveredCar.car.gear)}</span>
                </div>
                <div>
                  <span className="text-zinc-400 block">BEST</span>
                  <span className="tabular-telemetry text-[#22c55e]">{formatLapMs(hoveredCar.car.bestLapMs)}</span>
                </div>
              </div>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  );
}

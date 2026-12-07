import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { CloudSun, Flag, Thermometer, Timer, Users } from "lucide-react";
import { api } from "@/api/client";
import type { LiveSnapshot } from "@/api/types";
import { formatTrackName } from "@/lib/contentFormat";
import { formatDurationSec, sessionTypeLabel } from "@/lib/format";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent } from "@/components/ui/Card";
import { TrackMapCanvas } from "@/components/live/TrackMapCanvas";
import { TimingTower } from "@/components/live/TimingTower";
import { EventFeed } from "@/components/live/EventFeed";
import { CruiseBanner } from "@/components/live/CruiseBanner";

interface LivePageProps {
  liveState: LiveSnapshot | null;
  wsConnected: boolean;
  lastWsAt: number;
}

export function LivePage({ liveState, wsConnected, lastWsAt }: LivePageProps) {
  useDocumentTitle("实时");
  const [selectedCarId, setSelectedCarId] = useState<number | null>(null);

  const { data: serverInfo } = useQuery({
    queryKey: ["server-info"],
    queryFn: api.getServerInfo,
    refetchInterval: 15000,
  });

  const { data: fallbackSnapshot, dataUpdatedAt: fallbackUpdatedAt } = useQuery({
    queryKey: ["live-state"],
    queryFn: api.getLiveState,
    enabled: !wsConnected || !liveState,
    refetchInterval: wsConnected ? false : 5000,
  });

  const snapshot =
    fallbackSnapshot && fallbackUpdatedAt > lastWsAt
      ? fallbackSnapshot
      : (liveState ?? fallbackSnapshot ?? null);
  const session = snapshot?.session;
  const cars = snapshot?.cars ?? [];
  const connectedCount = cars.filter((c) => c.connected).length;

  useEffect(() => {
    if (selectedCarId !== null && !cars.some((c) => c.carId === selectedCarId && c.connected)) {
      setSelectedCarId(null);
    }
  }, [cars, selectedCarId]);

  const elapsedSec = Math.floor((session?.elapsedMs ?? 0) / 1000);
  const totalSec = session?.timeSec ?? 0;

  return (
    <div className="space-y-5">
      {/* Session Status Banner */}
      <Card
        className="border-[var(--border-subtle)]"
        style={{
          backgroundImage:
            "linear-gradient(to right, var(--banner-from), var(--banner-via), var(--banner-from))",
        }}
      >
        <CardContent className="p-4 sm:p-5">
          <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
            <div className="space-y-1.5 min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                  SESSION
                </span>
                <Badge variant="accent">
                  <Flag className="h-3 w-3" />
                  {session ? sessionTypeLabel(session.type) : "等待会话"}
                </Badge>
                {session?.id && (
                  <Link
                    to={`/sessions/${encodeURIComponent(session.id)}`}
                    className="text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:underline"
                  >
                    查看成绩单 →
                  </Link>
                )}
              </div>
              <h1 className="text-lg sm:text-xl font-bold text-[var(--text-primary)] truncate">
                {session?.serverName || "AC Hub"}
              </h1>
              <p className="text-sm text-[var(--text-secondary)] truncate leading-relaxed">
                {formatTrackName(session?.trackName, session?.trackId || "")}
              </p>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 shrink-0">
              <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5">
                <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                  <Timer className="h-3.5 w-3.5 text-[#e10600]" />
                  <span>TIME</span>
                </div>
                <div className="mt-1 tabular-telemetry text-sm font-semibold text-[var(--text-primary)]">
                  {formatDurationSec(elapsedSec)}
                  <span className="text-[var(--text-muted)]"> / </span>
                  <span className="text-[var(--text-secondary)]">
                    {totalSec > 0 ? formatDurationSec(totalSec) : session?.laps ? `${session.laps} 圈` : "∞"}
                  </span>
                </div>
              </div>

              <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5">
                <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                  <Thermometer className="h-3.5 w-3.5 text-amber-500" />
                  <span>AIR / TRACK</span>
                </div>
                <div className="mt-1 tabular-telemetry text-sm font-semibold text-[var(--text-primary)]">
                  {session ? `${session.ambientTemp}°C` : "—"}
                  <span className="text-[var(--text-muted)]"> / </span>
                  <span>{session ? `${session.roadTemp}°C` : "—"}</span>
                </div>
              </div>

              <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5">
                <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                  <CloudSun className="h-3.5 w-3.5 text-sky-500" />
                  <span>GRIP</span>
                </div>
                <div className="mt-1 tabular-telemetry text-sm font-semibold text-[var(--text-primary)] truncate">
                  {session ? `${(session.grip * 100).toFixed(0)}% · ${session.weather || "clear"}` : "—"}
                </div>
              </div>

              <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5">
                <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                  <Users className="h-3.5 w-3.5 text-[var(--sector-green)]" />
                  <span>在线车手</span>
                </div>
                <div className="mt-1 tabular-telemetry text-sm font-semibold text-[var(--text-primary)]">
                  {connectedCount}
                </div>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Parallel 24/7 Shutoko Cruise Server Banner */}
      {serverInfo?.cruise?.enabled && <CruiseBanner cruise={serverInfo.cruise} />}

      {/* Track Map + Event Feed */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="lg:col-span-8">
          <TrackMapCanvas
            trackId={session?.trackId || ""}
            trackName={session?.trackName || ""}
            cars={cars}
            selectedCarId={selectedCarId}
            onSelectCar={setSelectedCarId}
          />
        </div>
        <div className="lg:col-span-4">
          <EventFeed chat={snapshot?.chat ?? []} events={snapshot?.events ?? []} />
        </div>
      </div>

      {/* Live Timing Tower */}
      <TimingTower
        cars={cars}
        bestSectors={snapshot?.bestSectors ?? { s1Ms: null, s2Ms: null, s3Ms: null }}
        selectedCarId={selectedCarId}
        onSelectCar={setSelectedCarId}
      />
    </div>
  );
}

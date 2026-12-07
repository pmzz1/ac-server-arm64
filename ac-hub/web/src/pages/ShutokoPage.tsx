import { useState } from "react";
import { Navigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Car, Check, Copy, Download, ExternalLink, MapPin, Users } from "lucide-react";
import {
  api,
  getCarBadgeUrl,
  getCarPreviewUrl,
  getTrackOutlineUrl,
  getTrackPreviewUrl,
} from "@/api/client";
import type { CruiseCar } from "@/api/types";
import { cn } from "@/lib/cn";
import { useDocumentTitle } from "@/lib/useDocumentTitle";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CountPill } from "@/components/ui/Card";

function safeJoinHref(url?: string): string {
  const trimmed = (url ?? "").trim();
  if (/^(https:\/\/|acmanager:\/\/)/i.test(trimmed)) {
    return trimmed;
  }
  return "";
}

function safeDownloadHref(url?: string): string {
  const trimmed = (url ?? "").trim();
  if (/^https:\/\//i.test(trimmed)) {
    return trimmed;
  }
  return "";
}

function CarGalleryCard({ car }: { car: CruiseCar }) {
  const [previewErr, setPreviewErr] = useState(false);
  const [badgeErr, setBadgeErr] = useState(false);

  return (
    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden transition-colors hover:border-[var(--border-strong)]">
      <div className="relative aspect-video w-full overflow-hidden bg-[#0c0e13]">
        {!previewErr ? (
          <img
            src={getCarPreviewUrl(car.model)}
            alt={car.name}
            loading="lazy"
            onError={() => setPreviewErr(true)}
            className="h-full w-full object-cover"
          />
        ) : (
          <div className="flex h-full w-full items-center justify-center bg-[var(--bg-subtle)] text-[color:var(--text-muted)]">
            <Car className="h-8 w-8" />
          </div>
        )}
        {!badgeErr && (
          <div className="absolute left-2.5 top-2.5 flex h-8 w-8 items-center justify-center rounded-md bg-black/65 p-1 backdrop-blur-sm">
            <img
              src={getCarBadgeUrl(car.model)}
              alt=""
              loading="lazy"
              onError={() => setBadgeErr(true)}
              className="h-full w-full object-contain"
            />
          </div>
        )}
      </div>
      <div className="p-3.5 space-y-0.5">
        <div
          className="text-sm sm:text-base font-semibold text-[color:var(--text-primary)] truncate"
          title={car.name}
        >
          {car.name}
        </div>
        {car.brand && (
          <div className="text-sm text-[color:var(--text-secondary)] truncate">{car.brand}</div>
        )}
      </div>
    </div>
  );
}

export function ShutokoPage() {
  useDocumentTitle("SHUTOKO");
  const [copiedCode, setCopiedCode] = useState<string | null>(null);
  const [trackPreviewErr, setTrackPreviewErr] = useState(false);
  const [trackOutlineErr, setTrackOutlineErr] = useState(false);

  const { data: serverInfo, isLoading, isError, refetch } = useQuery({
    queryKey: ["server-info"],
    queryFn: api.getServerInfo,
    refetchInterval: 15000,
  });

  if (isLoading) {
    return (
      <div className="py-16 text-center text-base text-[color:var(--text-secondary)]">
        加载中...
      </div>
    );
  }

  if (isError && !serverInfo) {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-center">
        <p className="text-base text-[color:var(--text-secondary)]">暂时无法获取服务器状态</p>
        <button
          type="button"
          onClick={() => void refetch()}
          className="inline-flex h-9 items-center rounded-md border border-[var(--border-strong)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[color:var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer"
        >
          重试
        </button>
      </div>
    );
  }

  const cruise = serverInfo?.cruise;
  if (!cruise?.enabled) {
    return <Navigate to="/" replace />;
  }

  const joinHref = safeJoinHref(cruise.joinUrl);
  const trackId = cruise.trackId?.trim() || "shuto_revival_project_beta|shibaura_pa_traffic";
  const downloads = cruise.downloads ?? [];
  const cars = cruise.cars ?? [];

  const handleCopyCode = async (code: string) => {
    try {
      await navigator.clipboard.writeText(code);
      setCopiedCode(code);
      window.setTimeout(() => {
        setCopiedCode((cur) => (cur === code ? null : cur));
      }, 2000);
    } catch {
      setCopiedCode(null);
    }
  };

  return (
    <div className="space-y-6">
      {/* Hero Banner */}
      <Card
        className="border-[var(--border-subtle)] border-t-2 border-t-[#007a4d] overflow-hidden"
        style={{
          backgroundImage:
            "linear-gradient(to right, var(--banner-from), var(--banner-via), var(--banner-from))",
        }}
      >
        <CardContent className="p-5 sm:p-6">
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-stretch">
            <div className="lg:col-span-7 flex flex-col justify-between gap-5 min-w-0">
              <div className="space-y-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="inline-flex items-center justify-center rounded border border-emerald-300/40 bg-[#007a4d] px-2 py-0.5 text-sm font-extrabold leading-tight tracking-tight text-white tabular-telemetry shrink-0">
                    C1
                  </span>
                  <span className="inline-flex items-center justify-center rounded border border-sky-300/40 bg-[#0369a1] px-2 py-0.5 text-sm font-extrabold leading-tight tracking-tight text-white tabular-telemetry shrink-0">
                    B
                  </span>
                  <span className="inline-flex items-center gap-2 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-0.5 text-sm font-semibold text-[color:var(--text-primary)]">
                    <span
                      className={cn(
                        "h-2.5 w-2.5 rounded-full shrink-0",
                        cruise.online
                          ? "bg-[#22c55e] shadow-[0_0_8px_#22c55e]"
                          : "bg-[var(--text-muted)]"
                      )}
                    />
                    <span>{cruise.online ? "ONLINE" : "OFFLINE"}</span>
                  </span>
                  <Badge variant="outline" className="text-sm px-2.5 py-0.5">
                    24/7
                  </Badge>
                  <Badge variant="outline" className="text-sm px-2.5 py-0.5">
                    AI Traffic
                  </Badge>
                </div>

                <h1 className="text-xl sm:text-2xl font-bold tracking-tight text-[color:var(--text-primary)]">
                  {cruise.name || "Shutoko Revival Project · Shibaura PA"}
                </h1>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5">
                  <div className="flex items-center gap-1.5 text-sm font-semibold uppercase tracking-wide text-[color:var(--text-muted)]">
                    <Users className="h-4 w-4 text-[color:var(--sector-green)] shrink-0" />
                    <span>DRIVERS</span>
                  </div>
                  <div className="mt-1.5 tabular-telemetry text-base sm:text-lg font-bold text-[color:var(--text-primary)]">
                    {cruise.online
                      ? `${cruise.connectedDrivers} / ${cruise.maxClients || 16}`
                      : "OFFLINE"}
                  </div>
                </div>

                <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5">
                  <div className="flex items-center gap-1.5 text-sm font-semibold uppercase tracking-wide text-[color:var(--text-muted)]">
                    <MapPin className="h-4 w-4 text-[#e10600] shrink-0" />
                    <span>LENGTH</span>
                  </div>
                  <div className="mt-1.5 tabular-telemetry text-base sm:text-lg font-bold text-[color:var(--text-primary)]">
                    190 km
                  </div>
                </div>

                <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5">
                  <div className="flex items-center gap-1.5 text-sm font-semibold uppercase tracking-wide text-[color:var(--text-muted)]">
                    <Car className="h-4 w-4 text-sky-500 shrink-0" />
                    <span>TRAFFIC</span>
                  </div>
                  <div className="mt-1.5 text-base sm:text-lg font-bold text-[color:var(--text-primary)]">
                    2-Way AI
                  </div>
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-3">
                {joinHref ? (
                  <a
                    href={joinHref}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex h-10 items-center gap-2 rounded-md bg-[#007a4d] px-5 text-sm sm:text-base font-semibold whitespace-nowrap shrink-0 text-white shadow-sm shadow-[#007a4d]/30 transition-colors hover:bg-[#00915c]"
                  >
                    <span>进入服务器</span>
                    <ExternalLink className="h-4 w-4 shrink-0" />
                  </a>
                ) : (
                  <button
                    type="button"
                    disabled
                    className="inline-flex h-10 items-center gap-2 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-5 text-sm sm:text-base font-medium whitespace-nowrap shrink-0 text-[color:var(--text-muted)] cursor-not-allowed"
                  >
                    <span>进入服务器</span>
                  </button>
                )}
              </div>
            </div>

            <div className="lg:col-span-5 flex items-center">
              <div className="relative aspect-video w-full overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[#0b0d12]">
                {!trackPreviewErr && (
                  <img
                    src={getTrackPreviewUrl(trackId)}
                    alt="Shutoko Revival Project"
                    onError={() => setTrackPreviewErr(true)}
                    className="h-full w-full object-cover opacity-85"
                  />
                )}
                {!trackOutlineErr && (
                  <img
                    src={getTrackOutlineUrl(trackId)}
                    alt=""
                    onError={() => setTrackOutlineErr(true)}
                    className="pointer-events-none absolute inset-0 h-full w-full object-contain p-4 drop-shadow-[0_2px_10px_rgba(0,0,0,0.85)]"
                  />
                )}
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Mod Downloads */}
      {downloads.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-bold text-[color:var(--text-primary)]">Mod Downloads</h2>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {downloads.map((item) => {
              const directHref = safeDownloadHref(item.directUrl);
              const portalHref = safeDownloadHref(item.portalUrl);
              const isCopied = copiedCode === item.code;
              return (
                <Card
                  key={item.code || item.label}
                  className="border-[var(--border-subtle)] bg-[var(--bg-surface)]"
                >
                  <CardContent className="p-5 flex flex-col justify-between gap-4 h-full">
                    <div className="space-y-1.5">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <h3 className="text-base sm:text-lg font-bold text-[color:var(--text-primary)]">
                          {item.label}
                        </h3>
                        {item.code && (
                          <button
                            type="button"
                            onClick={() => handleCopyCode(item.code)}
                            className="inline-flex h-8 items-center gap-1.5 rounded-md border border-[var(--border-strong)] bg-[var(--bg-subtle)] px-3 text-sm font-semibold tabular-telemetry text-[color:var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors cursor-pointer whitespace-nowrap shrink-0"
                          >
                            <span>{item.code}</span>
                            {isCopied ? (
                              <Check className="h-3.5 w-3.5 text-[color:var(--sector-green)]" />
                            ) : (
                              <Copy className="h-3.5 w-3.5 text-[color:var(--text-muted)]" />
                            )}
                          </button>
                        )}
                      </div>
                      {item.description && (
                        <p className="text-sm text-[color:var(--text-secondary)]">
                          {item.description}
                        </p>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-2.5">
                      {directHref && (
                        <a
                          href={directHref}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex h-9 items-center gap-1.5 rounded-md bg-[var(--bg-elevated)] border border-[var(--border-strong)] px-4 text-sm font-semibold text-[color:var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors whitespace-nowrap shrink-0"
                        >
                          <Download className="h-4 w-4 text-[#e10600] shrink-0" />
                          <span>直链下载</span>
                        </a>
                      )}
                      {portalHref && (
                        <a
                          href={portalHref}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex h-9 items-center gap-1.5 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-4 text-sm font-medium text-[color:var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[color:var(--text-primary)] transition-colors whitespace-nowrap shrink-0"
                        >
                          <span>FileCode</span>
                          <ExternalLink className="h-3.5 w-3.5 shrink-0" />
                        </a>
                      )}
                    </div>
                  </CardContent>
                </Card>
              );
            })}
          </div>
        </section>
      )}

      {/* JDM Lineup Gallery */}
      {cars.length > 0 && (
        <section className="space-y-3">
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-bold text-[color:var(--text-primary)]">JDM Lineup</h2>
            <CountPill count={cars.length} />
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
            {cars.map((car) => (
              <CarGalleryCard key={car.model} car={car} />
            ))}
          </div>
        </section>
      )}
    </div>
  );
}

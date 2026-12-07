import { useState } from "react";
import {
  Check,
  ChevronDown,
  ChevronUp,
  Compass,
  Copy,
  Download,
  ExternalLink,
  FolderArchive,
  Users,
} from "lucide-react";
import type { CruiseStatus } from "@/api/types";
import { cn } from "@/lib/cn";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent } from "@/components/ui/Card";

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

export function CruiseBanner({ cruise }: { cruise: CruiseStatus }) {
  const [downloadsOpen, setDownloadsOpen] = useState(false);
  const [copiedCode, setCopiedCode] = useState<string | null>(null);

  if (!cruise.enabled) return null;

  const joinHref = safeJoinHref(cruise.joinUrl);
  const downloads = cruise.downloads ?? [];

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
    <Card className="border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
      <CardContent className="p-4 sm:p-5 space-y-4">
        <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex items-start gap-3 min-w-0">
            <div className="mt-0.5 flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-subtle)] text-[color:var(--sector-green)]">
              <Compass className="h-5 w-5" />
            </div>

            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-0.5 text-xs font-semibold text-[color:var(--text-primary)]">
                  <span
                    className={cn(
                      "h-2 w-2 rounded-full shrink-0",
                      cruise.online
                        ? "bg-[#22c55e] shadow-[0_0_8px_#22c55e]"
                        : "bg-[var(--text-muted)]"
                    )}
                  />
                  <span>{cruise.online ? "24/7 运行中" : "离线"}</span>
                </span>
                <Badge variant="outline">AI Traffic</Badge>
                {cruise.online && (
                  <span className="inline-flex items-center gap-1 text-xs font-medium text-[color:var(--text-secondary)] tabular-telemetry">
                    <Users className="h-3.5 w-3.5 text-[color:var(--sector-green)]" />
                    <span>
                      {cruise.connectedDrivers}/{cruise.maxClients || 16} 真人在线
                    </span>
                  </span>
                )}
              </div>

              <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
                <h2 className="text-base sm:text-lg font-bold text-[color:var(--text-primary)] truncate">
                  {cruise.name || "首都高 JDM 巡航服"}
                </h2>
                {cruise.trackLabel && (
                  <span className="text-xs sm:text-sm text-[color:var(--text-secondary)] truncate">
                    {cruise.trackLabel}
                  </span>
                )}
              </div>

              <p className="text-xs text-[color:var(--text-muted)] leading-relaxed">
                {cruise.online
                  ? cruise.autopilotActive
                    ? `空闲虚拟车流模拟中 · ${cruise.autopilotCars} 辆 JDM 巡航（均速 ${cruise.autopilotAvgKmh.toFixed(0)} km/h），真人进服后自动暂停释放 CPU`
                    : "独立并行端口运行，不影响常规比赛服 · 随时进服即可体验首都高公路巡航"
                  : "并行巡航服暂未响应，请稍后刷新或联系管理员"}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 shrink-0">
            {downloads.length > 0 && (
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => setDownloadsOpen((v) => !v)}
                className="h-9 px-3.5"
              >
                <FolderArchive className="h-4 w-4 shrink-0" />
                <span>车包与地图下载</span>
                {downloadsOpen ? (
                  <ChevronUp className="h-3.5 w-3.5 shrink-0" />
                ) : (
                  <ChevronDown className="h-3.5 w-3.5 shrink-0" />
                )}
              </Button>
            )}

            {joinHref ? (
              <a
                href={joinHref}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-9 items-center gap-1.5 rounded-md bg-emerald-600 px-3.5 text-xs sm:text-sm font-semibold whitespace-nowrap shrink-0 text-white shadow-sm shadow-emerald-600/25 transition-colors hover:bg-emerald-500"
              >
                <span>进入首都高</span>
                <ExternalLink className="h-3.5 w-3.5 shrink-0" />
              </a>
            ) : (
              <Button type="button" variant="secondary" size="sm" disabled className="h-9 px-3.5">
                进入首都高
              </Button>
            )}
          </div>
        </div>

        {downloadsOpen && downloads.length > 0 && (
          <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5 sm:p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-semibold text-[color:var(--text-primary)]">
                进服必备 Mod（托管于 FileCodeBox · 永久不限次提取）
              </div>
              <div className="text-xs text-[color:var(--text-muted)]">
                下载后直接将 .zip 拖入 Content Manager 窗口即可自动安装
              </div>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {downloads.map((item) => {
                const directHref = safeDownloadHref(item.directUrl);
                const portalHref = safeDownloadHref(item.portalUrl);
                const isCopied = copiedCode === item.code;
                return (
                  <div
                    key={item.code || item.label}
                    className="flex flex-col justify-between gap-3 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5"
                  >
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-sm font-semibold text-[color:var(--text-primary)]">
                          {item.label}
                        </span>
                        {item.code && (
                          <button
                            type="button"
                            onClick={() => handleCopyCode(item.code)}
                            title="点击复制 FileCodeBox 取件码"
                            className="inline-flex items-center gap-1 rounded border border-[var(--border-strong)] bg-[var(--bg-subtle)] px-2 py-0.5 text-xs font-semibold tabular-telemetry text-[color:var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors cursor-pointer whitespace-nowrap shrink-0"
                          >
                            <span>取件码 {item.code}</span>
                            {isCopied ? (
                              <Check className="h-3 w-3 text-[color:var(--sector-green)]" />
                            ) : (
                              <Copy className="h-3 w-3 text-[color:var(--text-muted)]" />
                            )}
                          </button>
                        )}
                      </div>
                      {item.description && (
                        <p className="text-xs text-[color:var(--text-secondary)] leading-relaxed">
                          {item.description}
                        </p>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      {directHref && (
                        <a
                          href={directHref}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex h-8 items-center gap-1.5 rounded-md bg-[var(--bg-elevated)] border border-[var(--border-strong)] px-3 text-xs font-semibold text-[color:var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors whitespace-nowrap shrink-0"
                        >
                          <Download className="h-3.5 w-3.5 text-[#e10600] shrink-0" />
                          <span>直链下载</span>
                        </a>
                      )}
                      {portalHref && (
                        <a
                          href={portalHref}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex h-8 items-center gap-1.5 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 text-xs font-medium text-[color:var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[color:var(--text-primary)] transition-colors whitespace-nowrap shrink-0"
                        >
                          <span>FileCode 提取页</span>
                          <ExternalLink className="h-3 w-3 shrink-0" />
                        </a>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

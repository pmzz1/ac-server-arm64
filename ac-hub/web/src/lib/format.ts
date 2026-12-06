export function formatLapMs(ms: number | null | undefined): string {
  if (ms == null || ms <= 0 || !Number.isFinite(ms)) return "—";
  const totalMs = Math.round(ms);
  const minutes = Math.floor(totalMs / 60000);
  const seconds = Math.floor((totalMs % 60000) / 1000);
  const millis = totalMs % 1000;
  if (minutes > 0) {
    return `${minutes}:${String(seconds).padStart(2, "0")}.${String(millis).padStart(3, "0")}`;
  }
  return `${seconds}.${String(millis).padStart(3, "0")}`;
}

export function formatSectorMs(ms: number | null | undefined): string {
  return formatLapMs(ms);
}

export function formatIntervalSeconds(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return "—";
  return `+${(ms / 1000).toFixed(3)}`;
}

export function formatGapMs(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms)) return "—";
  if (ms <= 0) return "领跑";
  return `+${(ms / 1000).toFixed(3)}s`;
}

export function formatDurationSec(sec: number): string {
  if (!sec || sec < 0) return "00:00";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = Math.floor(sec % 60);
  if (h > 0) {
    return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function formatTimestamp(unixSec: number | null | undefined): string {
  if (!unixSec) return "—";
  const date = new Date(unixSec * 1000);
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  const hours = String(date.getHours()).padStart(2, "0");
  const mins = String(date.getMinutes()).padStart(2, "0");
  return `${month}-${day} ${hours}:${mins}`;
}

export function formatTimeOnly(unixSec: number | null | undefined): string {
  if (!unixSec) return "—";
  const date = new Date(unixSec * 1000);
  return date.toLocaleTimeString("zh-CN", { hour12: false });
}

export function formatRelativeTime(unixSec: number | null | undefined): string {
  if (!unixSec) return "—";
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - unixSec);
  if (diff < 60) return `${diff}秒前`;
  if (diff < 3600) return `${Math.floor(diff / 60)}分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}小时前`;
  return `${Math.floor(diff / 86400)}天前`;
}

export function sessionTypeLabel(type: number): string {
  switch (type) {
    case 1:
      return "Practice 练习赛";
    case 2:
      return "Qualify 排位赛";
    case 3:
      return "Race 正赛";
    case 4:
      return "Drag 直线竞速";
    case 5:
      return "Drift 漂移";
    default:
      return "Session";
  }
}

export function sessionTypeShort(type: number): string {
  switch (type) {
    case 1:
      return "Practice";
    case 2:
      return "Qualify";
    case 3:
      return "Race";
    case 4:
      return "Drag";
    case 5:
      return "Drift";
    default:
      return "Session";
  }
}

export function formatGear(gear: number): string {
  if (gear < 0) return "R";
  if (gear === 0) return "N";
  return String(gear);
}

export function getSectorColorClass(
  valueMs: number | null | undefined,
  personalBestMs: number | null | undefined,
  overallBestMs: number | null | undefined
): string {
  if (valueMs == null || valueMs <= 0) return "text-[var(--text-muted)]";
  if (overallBestMs != null && overallBestMs > 0 && valueMs <= overallBestMs) {
    return "text-[var(--sector-purple)] font-semibold";
  }
  if (personalBestMs != null && personalBestMs > 0 && valueMs <= personalBestMs) {
    return "text-[var(--sector-green)] font-medium";
  }
  return "text-[var(--sector-yellow)]";
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

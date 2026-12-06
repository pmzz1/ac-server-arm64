import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Car, FileArchive, MapPin, Trash2, UploadCloud } from "lucide-react";
import { CHUNK_SIZE_BYTES, api } from "@/api/client";
import { formatBytes } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { Select } from "@/components/ui/FormControls";

export function ContentTab() {
  const queryClient = useQueryClient();
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [kind, setKind] = useState<"auto" | "car" | "track">("auto");
  const [dragging, setDragging] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState<{
    filename: string;
    percent: number;
    uploadedBytes: number;
    totalBytes: number;
    chunkIndex: number;
    totalChunks: number;
  } | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const { data: content, isLoading } = useQuery({
    queryKey: ["admin-content"],
    queryFn: api.getContent,
  });

  const deleteMutation = useMutation({
    mutationFn: ({ targetKind, id }: { targetKind: "car" | "track"; id: string }) =>
      api.deleteContent(targetKind, id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-content"] });
      setMsg({ ok: true, text: "已移除指定内容" });
    },
    onError: (err) => setMsg({ ok: false, text: err instanceof Error ? err.message : "删除失败" }),
  });

  const startChunkedUpload = async (file: File) => {
    if (!file.name.toLowerCase().endsWith(".zip")) {
      setMsg({ ok: false, text: "仅支持 .zip 格式的车辆或赛道包" });
      return;
    }

    setUploading(true);
    setMsg(null);
    const totalSize = file.size;

    try {
      const initRes = await api.uploadInit(file.name, totalSize, kind);
      const chunkSize = Math.min(CHUNK_SIZE_BYTES, initRes.chunkSize || CHUNK_SIZE_BYTES);
      const totalChunks = Math.max(1, Math.ceil(totalSize / chunkSize));

      setProgress({
        filename: file.name,
        percent: 0,
        uploadedBytes: 0,
        totalBytes: totalSize,
        chunkIndex: 0,
        totalChunks,
      });

      let uploadedBytes = 0;
      for (let index = 0; index < totalChunks; index++) {
        const start = index * chunkSize;
        const end = Math.min(totalSize, start + chunkSize);
        const slice = file.slice(start, end);

        await api.uploadChunk(initRes.uploadId, index, slice);
        uploadedBytes = end;
        const percent = totalSize > 0 ? Math.min(100, (uploadedBytes / totalSize) * 100) : 100;

        setProgress({
          filename: file.name,
          percent,
          uploadedBytes,
          totalBytes: totalSize,
          chunkIndex: index + 1,
          totalChunks,
        });
      }

      const completeRes = await api.uploadComplete(initRes.uploadId);
      queryClient.invalidateQueries({ queryKey: ["admin-content"] });
      setMsg({
        ok: true,
        text: `安装成功: ${completeRes.installed.join(", ")}`,
      });
    } catch (err) {
      setMsg({
        ok: false,
        text: err instanceof Error ? err.message : "分块上传失败",
      });
    } finally {
      setUploading(false);
    }
  };

  const cars = content?.cars ?? [];
  const tracks = content?.tracks ?? [];

  return (
    <div className="space-y-5">
      {/* Chunked Upload Card */}
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <UploadCloud className="size-4 text-[#e10600]" />
            <CardTitle>上传内容包</CardTitle>
          </div>
          <div className="w-40">
            <Select
              value={kind}
              disabled={uploading}
              onChange={(e) => setKind(e.target.value as "auto" | "car" | "track")}
            >
              <option value="auto">自动识别</option>
              <option value="car">车辆包</option>
              <option value="track">赛道包</option>
            </Select>
          </div>
        </CardHeader>
        <CardContent className="p-4 sm:p-5 space-y-3">
          <div
            onDragOver={(e) => {
              e.preventDefault();
              setDragging(true);
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(e) => {
              e.preventDefault();
              setDragging(false);
              const file = e.dataTransfer.files?.[0];
              if (file && !uploading) void startChunkedUpload(file);
            }}
            onClick={() => {
              if (!uploading) fileInputRef.current?.click();
            }}
            className={`flex flex-col items-center justify-center rounded-lg border-2 border-dashed p-6 text-center transition-colors cursor-pointer ${
              dragging
                ? "border-[#e10600] bg-[#e10600]/10"
                : "border-[var(--border-strong)] bg-[var(--bg-subtle)] hover:border-[var(--text-muted)]"
            }`}
          >
            <FileArchive className="size-8 text-[var(--text-muted)] mb-2" />
            <p className="text-sm font-medium text-[var(--text-primary)] leading-relaxed">
              拖拽或点击选择 `.zip` 车辆/赛道包，系统会自动按 32 MB 分片上传。
            </p>
            <input
              ref={fileInputRef}
              type="file"
              accept=".zip"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) void startChunkedUpload(f);
                e.target.value = "";
              }}
            />
          </div>

          {progress && (
            <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5 space-y-2">
              <div className="flex items-center justify-between text-sm">
                <span className="font-medium text-[var(--text-primary)] truncate">
                  {progress.filename}
                </span>
                <span className="tabular-telemetry font-bold text-[var(--sector-green)]">
                  {progress.percent.toFixed(1)}%
                </span>
              </div>
              <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--bg-elevated)]">
                <div
                  className="h-full bg-[#e10600] transition-all duration-150"
                  style={{ width: `${progress.percent}%` }}
                />
              </div>
              <div className="flex items-center justify-between text-xs tabular-telemetry text-[var(--text-secondary)]">
                <span>
                  分片 {progress.chunkIndex} / {progress.totalChunks}
                </span>
                <span>
                  {formatBytes(progress.uploadedBytes)} / {formatBytes(progress.totalBytes)}
                </span>
              </div>
            </div>
          )}

          {msg && (
            <div
              className="rounded-md border px-4 py-2.5 text-sm font-medium leading-relaxed"
              style={{
                backgroundColor: msg.ok ? "var(--alert-ok-bg)" : "var(--alert-err-bg)",
                borderColor: msg.ok ? "var(--alert-ok-border)" : "var(--alert-err-border)",
                color: msg.ok ? "var(--alert-ok-text)" : "var(--alert-err-text)",
              }}
            >
              {msg.text}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Installed Cars & Tracks */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Car className="size-4 text-[#e10600]" />
              <CardTitle>已安装车辆</CardTitle>
              <CountPill count={cars.length} />
            </div>
          </CardHeader>
          <CardContent className="p-4 sm:p-5 space-y-2.5 max-h-[23.5rem] overflow-y-auto">
            {isLoading ? (
              <div className="py-6 text-center text-sm text-[var(--text-secondary)]">加载中...</div>
            ) : cars.length === 0 ? (
              <EmptyState
                icon={Car}
                title="暂无已安装车辆"
                description="上传车辆包后将显示在这里。"
              />
            ) : (
              cars.map((c) => (
                <div
                  key={c.model}
                  className="flex items-center justify-between gap-2 rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5 text-sm"
                >
                  <div className="min-w-0">
                    <div className="font-semibold text-[var(--text-primary)] truncate">
                      {c.name || c.model}
                    </div>
                    <div className="text-xs text-[var(--text-muted)] truncate">
                      {c.model} · {c.skins.length} 个涂装
                    </div>
                  </div>
                  <Button
                    size="sm"
                    variant="danger"
                    disabled={deleteMutation.isPending}
                    onClick={() => deleteMutation.mutate({ targetKind: "car", id: c.model })}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              ))
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <MapPin className="size-4 text-[#e10600]" />
              <CardTitle>已安装赛道</CardTitle>
              <CountPill count={tracks.length} />
            </div>
          </CardHeader>
          <CardContent className="p-4 sm:p-5 space-y-2.5 max-h-[23.5rem] overflow-y-auto">
            {isLoading ? (
              <div className="py-6 text-center text-sm text-[var(--text-secondary)]">加载中...</div>
            ) : tracks.length === 0 ? (
              <EmptyState
                icon={MapPin}
                title="暂无已安装赛道"
                description="上传赛道包后将显示在这里。"
              />
            ) : (
              tracks.map((t) => (
                <div
                  key={t.id}
                  className="flex items-center justify-between gap-2 rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5 text-sm"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-[var(--text-primary)] truncate">
                        {t.name || t.id}
                      </span>
                      <Badge variant={t.hasMap ? "green" : "outline"}>
                        {t.hasMap ? "底图" : "轮廓"}
                      </Badge>
                    </div>
                    <div className="text-xs text-[var(--text-muted)] truncate">
                      {t.id} · {t.lengthM ? `${t.lengthM}m` : "未知长度"}
                    </div>
                  </div>
                  <Button
                    size="sm"
                    variant="danger"
                    disabled={deleteMutation.isPending}
                    onClick={() => deleteMutation.mutate({ targetKind: "track", id: t.id })}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              ))
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

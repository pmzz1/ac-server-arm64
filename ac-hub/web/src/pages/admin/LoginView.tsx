import { useState } from "react";
import { Lock, ShieldAlert } from "lucide-react";
import { api } from "@/api/client";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Input } from "@/components/ui/FormControls";

export function LoginView({ onSuccess }: { onSuccess: () => void }) {
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.login(username.trim(), password);
      onSuccess();
    } catch (err) {
      setError(err instanceof Error ? err.message : "登录失败");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="mx-auto max-w-md py-12">
      <Card className="border-[var(--border-strong)]">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Lock className="size-4 text-[#e10600]" />
            <CardTitle>管理员登录</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                用户名
              </label>
              <Input
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete="username"
                required
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                密码
              </label>
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete="current-password"
                placeholder="输入管理员密码"
                required
              />
            </div>

            {error && (
              <div
                className="flex items-center gap-2 rounded-md border px-3 py-2 text-sm leading-relaxed"
                style={{
                  backgroundColor: "var(--alert-err-bg)",
                  borderColor: "var(--alert-err-border)",
                  color: "var(--alert-err-text)",
                }}
              >
                <ShieldAlert className="size-4 shrink-0" />
                <span>{error}</span>
              </div>
            )}

            <Button type="submit" variant="primary" className="w-full" disabled={loading}>
              {loading ? "正在验证..." : "登录"}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}

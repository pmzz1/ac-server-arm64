import { useEffect, useState } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { connectLiveWs } from "@/api/ws";
import type { LiveCar, LiveSnapshot, LiveWsMessage } from "@/api/types";
import { formatLapMs } from "@/lib/format";
import { Navbar } from "@/components/layout/Navbar";
import { LivePage } from "@/pages/LivePage";
import { LeaderboardPage } from "@/pages/LeaderboardPage";
import { DriversPage } from "@/pages/DriversPage";
import { DriverDetailPage } from "@/pages/DriverDetailPage";
import { SessionDetailPage } from "@/pages/SessionDetailPage";
import { ShutokoPage } from "@/pages/ShutokoPage";
import { AdminLayout } from "@/pages/admin/AdminLayout";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10000,
      refetchOnWindowFocus: false,
    },
  },
});

function applyWsMessage(prev: LiveSnapshot | null, msg: LiveWsMessage): LiveSnapshot | null {
  if (msg.type === "snapshot") {
    return msg.data;
  }
  if (!prev) return prev;

  if (msg.type === "cars") {
    const byId = new Map<number, LiveCar>();
    for (const c of prev.cars) byId.set(c.carId, c);
    for (const patch of msg.data.cars) {
      const existing = byId.get(patch.carId);
      if (existing) {
        byId.set(patch.carId, { ...existing, ...patch });
      } else {
        byId.set(patch.carId, patch as LiveCar);
      }
    }
    return { ...prev, cars: Array.from(byId.values()) };
  }

  if (msg.type === "session") {
    return { ...prev, session: msg.data };
  }

  if (msg.type === "chat") {
    return {
      ...prev,
      chat: [...prev.chat.slice(-49), msg.data],
    };
  }

  if (msg.type === "connect" || msg.type === "disconnect" || msg.type === "event") {
    return {
      ...prev,
      events: [msg.data, ...prev.events].slice(0, 60),
    };
  }

  if (msg.type === "lap") {
    const lap = msg.data;
    const text = `${lap.driverName} 完成一圈 ${formatLapMs(lap.lapMs)}${lap.valid ? "" : " (无效)"}${lap.isRecord ? " [全场新纪录]" : lap.isPb ? " [PB]" : ""}`;
    return {
      ...prev,
      events: [
        { time: Math.floor(Date.now() / 1000), type: "lap", text },
        ...prev.events,
      ].slice(0, 60),
    };
  }

  return prev;
}

function AppShell() {
  const [liveState, setLiveState] = useState<LiveSnapshot | null>(null);
  const [wsConnected, setWsConnected] = useState(false);
  const [lastWsAt, setLastWsAt] = useState<number>(0);

  useEffect(() => {
    const handle = connectLiveWs(
      (msg) => {
        setLastWsAt(Date.now());
        setLiveState((prev) => applyWsMessage(prev, msg));
      },
      setWsConnected
    );
    return () => handle.close();
  }, []);

  return (
    <div className="min-h-screen bg-[var(--bg-base)] text-[var(--text-primary)] flex flex-col">
      <Navbar wsConnected={wsConnected} />
      <main className="mx-auto w-full max-w-[1980px] flex-1 px-3 py-4 sm:px-6 sm:py-5">
        <Routes>
          <Route path="/" element={<LivePage liveState={liveState} wsConnected={wsConnected} lastWsAt={lastWsAt} />} />
          <Route path="/leaderboard" element={<LeaderboardPage />} />
          <Route path="/drivers" element={<DriversPage />} />
          <Route path="/drivers/:guid" element={<DriverDetailPage />} />
          <Route path="/sessions/:id" element={<SessionDetailPage />} />
          <Route path="/shutoko" element={<ShutokoPage cruiseId="shutoko" />} />
          <Route path="/akina" element={<ShutokoPage cruiseId="akina" />} />
          <Route path="/cruise/:cruiseId" element={<ShutokoPage />} />
          <Route path="/admin/*" element={<AdminLayout />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </div>
  );
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AppShell />
      </BrowserRouter>
    </QueryClientProvider>
  );
}

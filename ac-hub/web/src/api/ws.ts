import { IS_MOCK } from "@/api/client";
import type { LiveCar, LiveWsMessage } from "@/api/types";
import { MOCK_LIVE_SNAPSHOT, sampleOutlinePosition } from "@/mocks/data";

export function buildWsUrl(path: string): string {
  const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${window.location.host}${path}`;
}

export interface LiveWsHandle {
  close: () => void;
}

export function connectLiveWs(
  onMessage: (msg: LiveWsMessage) => void,
  onStatusChange: (connected: boolean) => void
): LiveWsHandle {
  if (IS_MOCK) {
    onStatusChange(true);
    const snapshot = structuredClone(MOCK_LIVE_SNAPSHOT);
    onMessage({ type: "snapshot", data: snapshot });

    let cars: LiveCar[] = structuredClone(snapshot.cars);
    const speeds = [0.0092, 0.0091, 0.0089, 0.0074, 0.0072, 0.0069];
    let tick = 0;

    const timer = window.setInterval(() => {
      tick += 1;
      const now = Date.now();
      cars = cars.map((car, idx) => {
        const prevS = car.splinePos;
        const deltaS = speeds[idx % speeds.length] * 0.2; // 200ms = 5Hz
        let nextS = prevS + deltaS;
        let lapsCompleted = car.lapsCompleted;
        if (nextS >= 1) {
          nextS -= 1;
          lapsCompleted += 1;
        }
        const sample = sampleOutlinePosition(nextS);
        const isFormula = car.carModel.includes("ferrari_f2004");
        const baseTop = isFormula ? 332 : 274;
        const speedKmh = Math.round((baseTop * (0.45 + 0.55 * sample.speedFactor)) * 10) / 10;
        const gear = Math.max(1, Math.min(isFormula ? 7 : 6, Math.round((speedKmh / baseTop) * (isFormula ? 7 : 6))));
        const rpm = isFormula
          ? Math.round(12500 + (speedKmh / baseTop) * 6100)
          : Math.round(5200 + (speedKmh / baseTop) * 3200);
        const currentSector = nextS < 0.31 ? 1 : nextS < 0.72 ? 2 : 3;

        const miniIdx = Math.min(23, Math.floor(nextS * 24));
        const nextMini =
          nextS < prevS
            ? Array.from({ length: 24 }, (_, i) => (i === 0 ? 2 : 0))
            : (car.miniSectors?.length === 24 ? [...car.miniSectors] : Array(24).fill(0)).map((v, i) => {
                if (i > miniIdx) return 0;
                if (v !== 0) return v;
                return idx === 0 && i % 4 === 0 ? 3 : sample.speedFactor > 0.72 ? 2 : 1;
              });

        const curS1Ms =
          nextS < prevS
            ? 0
            : currentSector >= 2 && car.curS1Ms === 0
              ? (car.bestS1Ms || 28900) + (idx === 0 ? -40 : 120)
              : nextS < prevS
                ? 0
                : car.curS1Ms;
        const curS2Ms =
          nextS < prevS
            ? 0
            : currentSector >= 3 && car.curS2Ms === 0
              ? (car.bestS2Ms || 49100) + (idx === 1 ? -90 : 180)
              : nextS < prevS
                ? 0
                : car.curS2Ms;

        return {
          ...car,
          pos: { x: sample.x, y: 0, z: sample.z },
          speedKmh,
          gear,
          rpm,
          splinePos: nextS,
          lapsCompleted,
          currentSector,
          curS1Ms,
          curS2Ms,
          miniSectors: nextMini,
        };
      });

      onMessage({
        type: "cars",
        data: { t: now, cars },
      });

      if (tick % 45 === 0) {
        const driver = cars[tick % cars.length];
        onMessage({
          type: "event",
          data: {
            time: Math.floor(now / 1000),
            type: "lap",
            text: `${driver.driverName} 完成第 ${driver.lapsCompleted} 圈`,
          },
        });
      }
    }, 200); // 5Hz

    return {
      close: () => {
        window.clearInterval(timer);
        onStatusChange(false);
      },
    };
  }

  let ws: WebSocket | null = null;
  let closed = false;
  let reconnectTimer: number | undefined;

  const connect = () => {
    if (closed) return;
    ws = new WebSocket(buildWsUrl("/api/live/ws"));
    ws.onopen = () => onStatusChange(true);
    ws.onmessage = (evt) => {
      try {
        const parsed = JSON.parse(evt.data) as LiveWsMessage;
        onMessage(parsed);
      } catch {
        // Ignore malformed frame
      }
    };
    ws.onerror = () => {
      ws?.close();
    };
    ws.onclose = () => {
      onStatusChange(false);
      if (!closed) {
        reconnectTimer = window.setTimeout(connect, 2500);
      }
    };
  };

  connect();

  return {
    close: () => {
      closed = true;
      if (reconnectTimer) window.clearTimeout(reconnectTimer);
      ws?.close();
    },
  };
}

export function connectAdminLogsWs(
  onLine: (line: string) => void,
  onStatusChange: (connected: boolean) => void
): LiveWsHandle {
  if (IS_MOCK) {
    onStatusChange(true);
    const initial = [
      "[AC-HUB] Phase A observer connected to AssettoServer UDP 127.0.0.1:12000",
      "[UDP] SESSION_INFO: spa | Practice | 60m | grip=0.99",
      "[UDP] CLIENT_LOADED: carId=0 Lin_Racing (ks_ferrari_f2004)",
      "[UDP] CLIENT_LOADED: carId=1 Kimi_Apex (ks_ferrari_f2004)",
      "[STORE] Lap #1001 recorded: Lin_Racing 1:48.420 (valid=true)",
    ];
    initial.forEach(onLine);
    let idx = 0;
    const timer = window.setInterval(() => {
      idx += 1;
      const ts = new Date().toLocaleTimeString("zh-CN", { hour12: false });
      onLine(`[${ts}] [LIVE] 5Hz telemetry broadcast active (6 drivers online) #${idx}`);
    }, 3500);
    return {
      close: () => {
        window.clearInterval(timer);
        onStatusChange(false);
      },
    };
  }

  let ws: WebSocket | null = null;
  let closed = false;
  let reconnectTimer: number | undefined;

  const connect = () => {
    if (closed) return;
    ws = new WebSocket(buildWsUrl("/api/admin/logs"));
    ws.onopen = () => onStatusChange(true);
    ws.onmessage = (evt) => {
      try {
        const parsed = JSON.parse(evt.data) as { line?: string };
        if (parsed.line !== undefined) {
          onLine(parsed.line);
          return;
        }
      } catch {
        // Fallback to raw line
      }
      if (typeof evt.data === "string") onLine(evt.data);
    };
    ws.onerror = () => ws?.close();
    ws.onclose = () => {
      onStatusChange(false);
      if (!closed) {
        reconnectTimer = window.setTimeout(connect, 3000);
      }
    };
  };

  connect();

  return {
    close: () => {
      closed = true;
      if (reconnectTimer) window.clearTimeout(reconnectTimer);
      ws?.close();
    },
  };
}

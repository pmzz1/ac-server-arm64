import type {
  AdminSettings,
  CarItem,
  ContentListResponse,
  DriverDetailResponse,
  DriverSummary,
  LeaderboardEntry,
  LiveCar,
  LiveSnapshot,
  NotifierConfig,
  PresetSummary,
  ServerFullConfig,
  ServerInfo,
  ServerStatus,
  SessionDetailResponse,
  SessionSummary,
  TrackItem,
  TrackMapData,
  TrackOutlinePoint,
  TrackRecord,
} from "@/api/types";

function generateSpaStyleOutline(count = 160): TrackOutlinePoint[] {
  // Parametric closed circuit inspired by Spa-Francorchamps (x, z in meters)
  const anchors: Array<[number, number]> = [
    [0, 0],        // Start/Finish straight
    [160, 40],     // La Source approach
    [210, 85],     // La Source hairpin apex
    [165, 130],    // Exit down hill
    [40, 220],     // Eau Rouge
    [-35, 340],    // Raidillon
    [-110, 560],   // Kemmel straight mid
    [-190, 790],   // Kemmel end
    [-250, 840],   // Les Combes right
    [-190, 910],   // Les Combes left
    [-120, 960],   // Malmedy
    [-30, 870],    // Bruxelles hairpin
    [70, 810],     // Speakers corner
    [20, 690],     // Pouhon approach
    [-60, 590],    // Pouhon double apex
    [10, 470],     // Campus
    [130, 410],    // Stavelot
    [240, 360],    // Curve Paul Frere
    [270, 220],    // Blanchimont 1
    [220, 100],    // Blanchimont 2
    [110, 25],     // Bus Stop chicane entry
    [60, -15],     // Bus Stop exit
    [-60, -20],    // Back onto straight
  ];

  // Catmull-Rom spline interpolation for smooth circuit curves
  const pts: TrackOutlinePoint[] = [];
  const n = anchors.length;
  for (let i = 0; i < count; i++) {
    const tTotal = (i / count) * n;
    const seg = Math.floor(tTotal) % n;
    const t = tTotal - Math.floor(tTotal);
    const p0 = anchors[(seg - 1 + n) % n];
    const p1 = anchors[seg];
    const p2 = anchors[(seg + 1) % n];
    const p3 = anchors[(seg + 2) % n];

    const t2 = t * t;
    const t3 = t2 * t;

    const x =
      0.5 *
      (2 * p1[0] +
        (-p0[0] + p2[0]) * t +
        (2 * p0[0] - 5 * p1[0] + 4 * p2[0] - p3[0]) * t2 +
        (-p0[0] + 3 * p1[0] - 3 * p2[0] + p3[0]) * t3);
    const z =
      0.5 *
      (2 * p1[1] +
        (-p0[1] + p2[1]) * t +
        (2 * p0[1] - 5 * p1[1] + 4 * p2[1] - p3[1]) * t2 +
        (-p0[1] + 3 * p1[1] - 3 * p2[1] + p3[1]) * t3);

    pts.push({ x: Math.round(x * 10) / 10, z: Math.round(z * 10) / 10, s: i / count });
  }
  return pts;
}

export const MOCK_OUTLINE_SPA = generateSpaStyleOutline(180);

export function sampleOutlinePosition(spline: number): { x: number; z: number; speedFactor: number } {
  const s = ((spline % 1) + 1) % 1;
  const n = MOCK_OUTLINE_SPA.length;
  const idxFloat = s * n;
  const idx0 = Math.floor(idxFloat) % n;
  const idx1 = (idx0 + 1) % n;
  const frac = idxFloat - Math.floor(idxFloat);
  const p0 = MOCK_OUTLINE_SPA[idx0];
  const p1 = MOCK_OUTLINE_SPA[idx1];
  const x = p0.x + (p1.x - p0.x) * frac;
  const z = p0.z + (p1.z - p0.z) * frac;

  // Estimate curvature for realistic speed/RPM modulation
  const pPrev = MOCK_OUTLINE_SPA[(idx0 - 3 + n) % n];
  const pNext = MOCK_OUTLINE_SPA[(idx0 + 3) % n];
  const v1x = p0.x - pPrev.x;
  const v1z = p0.z - pPrev.z;
  const v2x = pNext.x - p0.x;
  const v2z = pNext.z - p0.z;
  const dot = v1x * v2x + v1z * v2z;
  const mag = Math.hypot(v1x, v1z) * Math.hypot(v2x, v2z) || 1;
  const straightness = Math.max(0.35, Math.min(1, (dot / mag + 1) / 2));
  return { x, z, speedFactor: straightness };
}

const nowSec = Math.floor(Date.now() / 1000);

export const MOCK_SERVER_INFO: ServerInfo = {
  serverName: "AC Hub Asia · Spa GT3 & F1 练习赛 [Demo]",
  siteTitle: "AC Hub Demo",
  trackId: "spa",
  trackName: "Circuit de Spa-Francorchamps",
  sessionType: 1,
  sessionName: "Practice",
  connectedDrivers: 6,
  maxClients: 24,
  joinUrl: "https://example.com/join?ip=127.0.0.1&httpPort=8081",
  managed: false,
  udpConnected: true,
  cruise: {
    id: "shutoko",
    enabled: true,
    online: true,
    navBadge: "C1",
    navLabel: "SHUTOKO",
    accent: "#007a4d",
    badges: ["C1", "B"],
    tags: ["24/7", "AI Traffic"],
    lengthLabel: "190 km",
    name: "Shutoko Revival Project · Shibaura PA",
    trackId: "shuto_revival_project_beta|shibaura_pa",
    joinUrl: "https://example.com/join/srp",
    connectedDrivers: 0,
    maxClients: 16,
    cars: [
      { model: "dtd_nissan_gts_r32", name: "Nissan Skyline R32 GTS-T", brand: "Nissan" },
      { model: "jw_toyota_ae86_gtapex_zenki_trueno_3door_initial_d_150ps", name: "Toyota AE86 Trueno Initial D", brand: "Toyota" },
      { model: "rsg_sliders_mazda_rx7_rb_adc", name: "Mazda RX-7 FD RSG Sliders", brand: "Mazda" },
      { model: "nerd_honda_nsx_17_rhd", name: "Honda NSX (NC1) RHD", brand: "Honda" },
      { model: "ks_nissan_skyline_r34", name: "Nissan Skyline GT-R R34 V-Spec", brand: "Nissan" },
      { model: "ks_toyota_supra_mkiv_tuned", name: "Toyota Supra MKIV Time Attack", brand: "Toyota" },
      { model: "ks_mazda_rx7_spirit_r", name: "Mazda RX-7 Spirit R", brand: "Mazda" },
      { model: "ks_nissan_gtr", name: "Nissan GT-R NISMO", brand: "Nissan" },
    ],
    downloads: [
      {
        label: "JDM Car Pack",
        description: "Skyline R32 · AE86 · RX-7 FD · NSX RHD · 364 MB",
        code: "SRPJDM",
        directUrl: "https://files.example.com/share/select/?code=SRPJDM",
        portalUrl: "https://files.example.com/#/?code=SRPJDM",
      },
      {
        label: "Shutoko Revival Project v0.9.1",
        description: "Shibaura PA · 1.25 GB",
        code: "SRPMAP",
        directUrl: "https://files.example.com/share/select/?code=SRPMAP",
        portalUrl: "https://files.example.com/#/?code=SRPMAP",
      },
    ],
  },
  cruises: [
    {
      id: "shutoko",
      enabled: true,
      online: true,
      navBadge: "C1",
      navLabel: "SHUTOKO",
      accent: "#007a4d",
      badges: ["C1", "B"],
      tags: ["24/7", "AI Traffic"],
      lengthLabel: "190 km",
      name: "Shutoko Revival Project · Shibaura PA",
      trackId: "shuto_revival_project_beta|shibaura_pa",
      joinUrl: "https://example.com/join/srp",
      connectedDrivers: 0,
      maxClients: 16,
      cars: [
        { model: "dtd_nissan_gts_r32", name: "Nissan Skyline R32 GTS-T", brand: "Nissan" },
        { model: "jw_toyota_ae86_gtapex_zenki_trueno_3door_initial_d_150ps", name: "Toyota AE86 Trueno Initial D", brand: "Toyota" },
        { model: "rsg_sliders_mazda_rx7_rb_adc", name: "Mazda RX-7 FD RSG Sliders", brand: "Mazda" },
        { model: "nerd_honda_nsx_17_rhd", name: "Honda NSX (NC1) RHD", brand: "Honda" },
        { model: "ks_nissan_skyline_r34", name: "Nissan Skyline GT-R R34 V-Spec", brand: "Nissan" },
        { model: "ks_toyota_supra_mkiv_tuned", name: "Toyota Supra MKIV Time Attack", brand: "Toyota" },
        { model: "ks_mazda_rx7_spirit_r", name: "Mazda RX-7 Spirit R", brand: "Mazda" },
        { model: "ks_nissan_gtr", name: "Nissan GT-R NISMO", brand: "Nissan" },
      ],
      downloads: [
        {
          label: "JDM Car Pack",
          description: "Skyline R32 · AE86 · RX-7 FD · NSX RHD · 364 MB",
          code: "SRPJDM",
          directUrl: "https://files.example.com/share/select/?code=SRPJDM",
          portalUrl: "https://files.example.com/#/?code=SRPJDM",
        },
        {
          label: "Shutoko Revival Project v0.9.1",
          description: "Shibaura PA · 1.25 GB",
          code: "SRPMAP",
          directUrl: "https://files.example.com/share/select/?code=SRPMAP",
          portalUrl: "https://files.example.com/#/?code=SRPMAP",
        },
      ],
    },
    {
      id: "akina",
      enabled: true,
      online: true,
      navBadge: "33",
      navLabel: "AKINA",
      accent: "#c2410c",
      badges: ["33"],
      tags: ["24/7", "Day / Night 1h"],
      lengthLabel: "5.0 km",
      name: "Mount Akina 2017 · Downhill Touge",
      trackId: "mount_akina_2017|layout_downhill",
      joinUrl: "https://example.com/join/akina",
      connectedDrivers: 2,
      maxClients: 16,
      cars: [
        { model: "jw_toyota_ae86_gtapex_zenki_trueno_3door_initial_d_150ps", name: "Toyota AE86 Trueno Initial D", brand: "Toyota" },
        { model: "Wuling_Hongguang_Sport", name: "Wuling Hongguang S Sport", brand: "Wuling" },
        { model: "rsg_sliders_mazda_rx7_rb_adc", name: "Mazda RX-7 FD RSG Sliders", brand: "Mazda" },
        { model: "dtd_nissan_gts_r32", name: "Nissan Skyline R32 GTS-T", brand: "Nissan" },
        { model: "nerd_honda_nsx_17_rhd", name: "Honda NSX (NC1) RHD", brand: "Honda" },
        { model: "ks_toyota_ae86_tuned", name: "Toyota AE86 Tuned", brand: "Toyota" },
        { model: "ks_toyota_ae86_drift", name: "Toyota AE86 Drift", brand: "Toyota" },
        { model: "ks_mazda_rx7_spirit_r", name: "Mazda RX-7 Spirit R", brand: "Mazda" },
      ],
      downloads: [
        {
          label: "Mount Akina 2017",
          description: "Downhill / Uphill / Drift · 128 MB",
          code: "AKINA",
          directUrl: "https://files.example.com/share/select/?code=AKINA",
          portalUrl: "https://files.example.com/#/?code=AKINA",
        },
        {
          label: "JDM Car Pack",
          description: "AE86 · RX-7 FD · Skyline R32 · NSX RHD · 364 MB",
          code: "SRPJDM",
          directUrl: "https://files.example.com/share/select/?code=SRPJDM",
          portalUrl: "https://files.example.com/#/?code=SRPJDM",
        },
        {
          label: "Wuling Hongguang S Sport",
          description: "350 HP RWD Touge Special · 68 MB",
          code: "WULING",
          directUrl: "https://files.example.com/share/select/?code=WULING",
          portalUrl: "https://files.example.com/#/?code=WULING",
        },
      ],
    },
  ],
};

export const MOCK_TRACKS: TrackItem[] = [
  { id: "spa", name: "Circuit de Spa-Francorchamps", lengthM: 7004, lapCount: 184 },
  { id: "monza", name: "Autodromo Nazionale Monza", lengthM: 5793, lapCount: 142 },
  { id: "mugello", name: "Autodromo Internazionale del Mugello", lengthM: 5245, lapCount: 96 },
  { id: "ks_red_bull_ring|layout_gp", name: "Red Bull Ring GP", lengthM: 4318, lapCount: 64 },
];

export const MOCK_CARS: CarItem[] = [
  { model: "ks_ferrari_f2004", name: "Ferrari F2004", brand: "Ferrari", lapCount: 120 },
  { model: "ks_porsche_911_gt3_r_2016", name: "Porsche 911 GT3 R", brand: "Porsche", lapCount: 198 },
  { model: "bmw_m4_gt3", name: "BMW M4 GT3", brand: "BMW", lapCount: 108 },
  { model: "ks_lamborghini_huracan_gt3", name: "Lamborghini Huracan GT3", brand: "Lamborghini", lapCount: 60 },
];

export const MOCK_MAP_SPA: TrackMapData = {
  trackId: "spa",
  mode: "outline",
  outline: MOCK_OUTLINE_SPA,
};

export const MOCK_LIVE_CARS: LiveCar[] = [
  {
    carId: 0,
    connected: true,
    driverName: "Lin Racing",
    driverGuid: "90000008000000001",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    carSkin: "00_default",
    pos: { x: 0, y: 0, z: 0 },
    vel: { x: 0, y: 0, z: 75 },
    speedKmh: 294.2,
    gear: 6,
    rpm: 17850,
    splinePos: 0.14,
    lapsCompleted: 9,
    bestLapMs: 108420,
    lastLapMs: 108420,
    lastS1Ms: 28760,
    lastS2Ms: 48890,
    lastS3Ms: 30770,
    bestS1Ms: 28760,
    bestS2Ms: 48890,
    bestS3Ms: 30770,
    gapMs: 0,
    intervalMs: 0,
    position: 1,
    positionChange: 0,
    currentSector: 1,
    curS1Ms: 0,
    curS2Ms: 0,
    lastLapCuts: 0,
    miniSectors: [
      3, 2, 3, 0, 0, 0, 0, 0,
      0, 0, 0, 0, 0, 0, 0, 0,
      0, 0, 0, 0, 0, 0, 0, 0,
    ],
  },
  {
    carId: 1,
    connected: true,
    driverName: "Nico Hulkenberg",
    driverGuid: "90000008000000002",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    carSkin: "01_red",
    pos: { x: 40, y: 0, z: 220 },
    vel: { x: 0, y: 0, z: 72 },
    speedKmh: 281.6,
    gear: 5,
    rpm: 17120,
    splinePos: 0.37,
    lapsCompleted: 8,
    bestLapMs: 108910,
    lastLapMs: 108910,
    lastS1Ms: 28820,
    lastS2Ms: 49080,
    lastS3Ms: 31010,
    bestS1Ms: 28820,
    bestS2Ms: 49080,
    bestS3Ms: 31010,
    gapMs: 490,
    intervalMs: 490,
    position: 2,
    positionChange: 3,
    currentSector: 2,
    curS1Ms: 28790,
    curS2Ms: 0,
    lastLapCuts: 0,
    miniSectors: [
      2, 3, 2, 2, 1, 2, 3, 2,
      2, 0, 0, 0, 0, 0, 0, 0,
      0, 0, 0, 0, 0, 0, 0, 0,
    ],
  },
  {
    carId: 2,
    connected: true,
    driverName: "Max Telemetry",
    driverGuid: "90000008000000003",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    carSkin: "02_scuderia",
    pos: { x: -110, y: 0, z: 560 },
    vel: { x: 0, y: 0, z: 68 },
    speedKmh: 263.4,
    gear: 5,
    rpm: 16400,
    splinePos: 0.62,
    lapsCompleted: 7,
    bestLapMs: 109540,
    lastLapMs: 110110,
    lastS1Ms: 29180,
    lastS2Ms: 49690,
    lastS3Ms: 31240,
    bestS1Ms: 29020,
    bestS2Ms: 49400,
    bestS3Ms: 31120,
    gapMs: 1120,
    intervalMs: 630,
    position: 3,
    positionChange: -2,
    currentSector: 2,
    curS1Ms: 29050,
    curS2Ms: 0,
    lastLapCuts: 0,
    miniSectors: [
      1, 2, 2, 1, 2, 1, 2, 1,
      2, 1, 2, 2, 1, 2, 0, 0,
      0, 0, 0, 0, 0, 0, 0, 0,
    ],
  },
  {
    carId: 3,
    connected: true,
    driverName: "Chen_GT3",
    driverGuid: "90000008000000004",
    carModel: "ks_porsche_911_gt3_r_2016",
    carName: "Porsche 911 GT3 R",
    carSkin: "911_manthey",
    pos: { x: 130, y: 0, z: 410 },
    vel: { x: 0, y: 0, z: 60 },
    speedKmh: 238.9,
    gear: 4,
    rpm: 8140,
    splinePos: 0.81,
    lapsCompleted: 11,
    bestLapMs: 136840,
    lastLapMs: 137210,
    lastS1Ms: 36420,
    lastS2Ms: 62110,
    lastS3Ms: 38680,
    bestS1Ms: 36210,
    bestS2Ms: 61980,
    bestS3Ms: 38650,
    gapMs: 28420,
    intervalMs: 27300,
    position: 4,
    positionChange: 1,
    currentSector: 3,
    curS1Ms: 36180,
    curS2Ms: 61910,
    lastLapCuts: 0,
    miniSectors: [
      2, 2, 1, 2, 2, 2, 1, 2,
      2, 2, 2, 1, 2, 2, 1, 2,
      2, 1, 2, 0, 0, 0, 0, 0,
    ],
  },
  {
    carId: 4,
    connected: true,
    driverName: "Sato_Works",
    driverGuid: "90000008000000005",
    carModel: "bmw_m4_gt3",
    carName: "BMW M4 GT3",
    carSkin: "07_m_sport",
    pos: { x: 240, y: 0, z: 360 },
    vel: { x: 0, y: 0, z: 58 },
    speedKmh: 224.1,
    gear: 4,
    rpm: 7650,
    splinePos: 0.49,
    lapsCompleted: 6,
    bestLapMs: 137490,
    lastLapMs: 138050,
    lastS1Ms: 36780,
    lastS2Ms: 62450,
    lastS3Ms: 38820,
    bestS1Ms: 36550,
    bestS2Ms: 62200,
    bestS3Ms: 38740,
    gapMs: 29070,
    intervalMs: 650,
    position: 5,
    positionChange: -1,
    currentSector: 2,
    curS1Ms: 36620,
    curS2Ms: 0,
    lastLapCuts: 0,
    miniSectors: [
      1, 1, 2, 1, 2, 1, 1, 2,
      1, 2, 1, 0, 0, 0, 0, 0,
      0, 0, 0, 0, 0, 0, 0, 0,
    ],
  },
  {
    carId: 5,
    connected: true,
    driverName: "Player",
    driverGuid: "90000008000000006",
    carModel: "ks_lamborghini_huracan_gt3",
    carName: "Lamborghini Huracan GT3",
    carSkin: "63_squadra",
    pos: { x: 165, y: 0, z: 130 },
    vel: { x: 0, y: 0, z: 45 },
    speedKmh: 168.5,
    gear: 3,
    rpm: 7320,
    splinePos: 0.94,
    lapsCompleted: 4,
    bestLapMs: 138920,
    lastLapMs: 137610,
    lastS1Ms: 36910,
    lastS2Ms: 61880,
    lastS3Ms: 38820,
    bestS1Ms: 36990,
    bestS2Ms: 62910,
    bestS3Ms: 39020,
    gapMs: 30500,
    intervalMs: 1430,
    position: 6,
    positionChange: 0,
    currentSector: 3,
    curS1Ms: 37110,
    curS2Ms: 63050,
    lastLapCuts: 1,
    miniSectors: [
      1, 2, 1, 1, 2, 1, 2, 1,
      1, 1, 2, 1, 1, 2, 1, 1,
      2, 1, 1, 2, 1, 1, 0, 0,
    ],
  },
];

export const MOCK_LIVE_SNAPSHOT: LiveSnapshot = {
  session: {
    id: "sess-live-spa-01",
    serverName: MOCK_SERVER_INFO.serverName,
    trackId: "spa",
    trackName: "Circuit de Spa-Francorchamps",
    name: "Practice",
    type: 1,
    timeSec: 3600,
    laps: 0,
    elapsedMs: 1140000,
    ambientTemp: 21,
    roadTemp: 28,
    weather: "3_clear",
    grip: 0.99,
  },
  cars: MOCK_LIVE_CARS.map((c) => {
    const p = sampleOutlinePosition(c.splinePos);
    return { ...c, pos: { x: p.x, y: 0, z: p.z } };
  }),
  bestSectors: {
    s1Ms: 28760,
    s2Ms: 48890,
    s3Ms: 30770,
  },
  chat: [
    { time: nowSec - 240, driverName: "Lin_Racing", message: "大家 Eau Rouge 注意抓地力，路面刚到 99%" },
    { time: nowSec - 135, driverName: "Kimi_Apex", message: "S1 刚才跑出 28.82，下圈冲一下紫段" },
    { time: nowSec - 48, driverName: "Chen_GT3", message: "GT3 组今天尾速好快" },
  ],
  events: [
    { time: nowSec - 310, type: "connect", text: "Alex_Nords 加入服务器 (Lamborghini Huracan GT3)" },
    { time: nowSec - 180, type: "lap", text: "Lin_Racing 刷出全场最快圈 1:48.420 (有效)" },
    { time: nowSec - 92, type: "collision", text: "Sato_Works 在 Les Combes 与护墙轻微擦碰 (24 km/h)" },
    { time: nowSec - 34, type: "lap", text: "Kimi_Apex 跑出 1:48.910 (+0.490s)" },
  ],
};

export const MOCK_LEADERBOARD_ENTRIES: LeaderboardEntry[] = [
  {
    rank: 1,
    lapId: 1001,
    driverGuid: "90000008000000001",
    driverName: "Lin_Racing",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    trackId: "spa",
    lapMs: 108420,
    gapMs: 0,
    s1Ms: 28760,
    s2Ms: 48890,
    s3Ms: 30770,
    sectorsEstimated: true,
    cuts: 0,
    valid: true,
    grip: 0.99,
    maxSpeedKmh: 334.6,
    recordedAt: nowSec - 180,
    source: "live",
    invalidatedByAdmin: false,
  },
  {
    rank: 2,
    lapId: 1002,
    driverGuid: "90000008000000002",
    driverName: "Kimi_Apex",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    trackId: "spa",
    lapMs: 108910,
    gapMs: 490,
    s1Ms: 28820,
    s2Ms: 49080,
    s3Ms: 31010,
    sectorsEstimated: true,
    cuts: 0,
    valid: true,
    grip: 0.99,
    maxSpeedKmh: 332.1,
    recordedAt: nowSec - 34,
    source: "live",
    invalidatedByAdmin: false,
  },
  {
    rank: 3,
    lapId: 1003,
    driverGuid: "90000008000000003",
    driverName: "Max_Telemetry",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    trackId: "spa",
    lapMs: 109540,
    gapMs: 1120,
    s1Ms: 29020,
    s2Ms: 49400,
    s3Ms: 31120,
    sectorsEstimated: false,
    cuts: 0,
    valid: true,
    grip: 0.98,
    maxSpeedKmh: 330.8,
    recordedAt: nowSec - 86400,
    source: "stracker",
    invalidatedByAdmin: false,
  },
  {
    rank: 4,
    lapId: 1004,
    driverGuid: "90000008000000004",
    driverName: "Chen_GT3",
    carModel: "ks_porsche_911_gt3_r_2016",
    carName: "Porsche 911 GT3 R",
    trackId: "spa",
    lapMs: 136840,
    gapMs: 28420,
    s1Ms: 36210,
    s2Ms: 61980,
    s3Ms: 38650,
    sectorsEstimated: true,
    cuts: 0,
    valid: true,
    grip: 0.99,
    maxSpeedKmh: 274.2,
    recordedAt: nowSec - 620,
    source: "live",
    invalidatedByAdmin: false,
  },
  {
    rank: 5,
    lapId: 1005,
    driverGuid: "90000008000000005",
    driverName: "Sato_Works",
    carModel: "bmw_m4_gt3",
    carName: "BMW M4 GT3",
    trackId: "spa",
    lapMs: 137490,
    gapMs: 29070,
    s1Ms: 36550,
    s2Ms: 62200,
    s3Ms: 38740,
    sectorsEstimated: true,
    cuts: 0,
    valid: true,
    grip: 0.98,
    maxSpeedKmh: 276.1,
    recordedAt: nowSec - 4500,
    source: "live",
    invalidatedByAdmin: false,
  },
  {
    rank: 6,
    lapId: 1006,
    driverGuid: "90000008000000006",
    driverName: "Alex_Nords",
    carModel: "ks_lamborghini_huracan_gt3",
    carName: "Lamborghini Huracan GT3",
    trackId: "spa",
    lapMs: 138920,
    gapMs: 30500,
    s1Ms: 36990,
    s2Ms: 62910,
    s3Ms: 39020,
    sectorsEstimated: false,
    cuts: 0,
    valid: true,
    grip: 0.97,
    maxSpeedKmh: 271.5,
    recordedAt: nowSec - 172800,
    source: "stracker",
    invalidatedByAdmin: false,
  },
  {
    rank: 7,
    lapId: 1007,
    driverGuid: "90000008000000001",
    driverName: "Lin_Racing",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    trackId: "spa",
    lapMs: 107980,
    gapMs: 0,
    s1Ms: 28650,
    s2Ms: 48690,
    s3Ms: 30640,
    sectorsEstimated: true,
    cuts: 1,
    valid: false,
    grip: 0.99,
    maxSpeedKmh: 335.1,
    recordedAt: nowSec - 420,
    source: "live",
    invalidatedByAdmin: false,
  },
];

export const MOCK_RECORDS: TrackRecord[] = [
  {
    trackId: "spa",
    trackName: "Circuit de Spa-Francorchamps",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    driverGuid: "90000008000000001",
    driverName: "Lin_Racing",
    lapMs: 108420,
    recordedAt: nowSec - 180,
    totalLaps: 62,
  },
  {
    trackId: "spa",
    trackName: "Circuit de Spa-Francorchamps",
    carModel: "ks_porsche_911_gt3_r_2016",
    carName: "Porsche 911 GT3 R",
    driverGuid: "90000008000000004",
    driverName: "Chen_GT3",
    lapMs: 136840,
    recordedAt: nowSec - 620,
    totalLaps: 84,
  },
  {
    trackId: "monza",
    trackName: "Autodromo Nazionale Monza",
    carModel: "ks_ferrari_f2004",
    carName: "Ferrari F2004",
    driverGuid: "90000008000000002",
    driverName: "Kimi_Apex",
    lapMs: 80145,
    recordedAt: nowSec - 98000,
    totalLaps: 51,
  },
  {
    trackId: "mugello",
    trackName: "Autodromo Internazionale del Mugello",
    carModel: "bmw_m4_gt3",
    carName: "BMW M4 GT3",
    driverGuid: "90000008000000005",
    driverName: "Sato_Works",
    lapMs: 107230,
    recordedAt: nowSec - 210000,
    totalLaps: 38,
  },
];

export const MOCK_DRIVERS: DriverSummary[] = [
  { guid: "90000008000000001", name: "Lin_Racing", totalLaps: 148, validLaps: 132, bestTrack: "spa", lastSeen: nowSec - 12 },
  { guid: "90000008000000002", name: "Kimi_Apex", totalLaps: 112, validLaps: 98, bestTrack: "spa", lastSeen: nowSec - 25 },
  { guid: "90000008000000003", name: "Max_Telemetry", totalLaps: 94, validLaps: 81, bestTrack: "monza", lastSeen: nowSec - 60 },
  { guid: "90000008000000004", name: "Chen_GT3", totalLaps: 205, validLaps: 189, bestTrack: "spa", lastSeen: nowSec - 40 },
  { guid: "90000008000000005", name: "Sato_Works", totalLaps: 76, validLaps: 67, bestTrack: "mugello", lastSeen: nowSec - 85 },
  { guid: "90000008000000006", name: "Alex_Nords", totalLaps: 52, validLaps: 41, bestTrack: "spa", lastSeen: nowSec - 150 },
];

export const MOCK_SESSIONS: SessionSummary[] = [
  {
    id: "sess-live-spa-01",
    trackId: "spa",
    trackName: "Circuit de Spa-Francorchamps",
    type: 1,
    name: "Practice",
    startedAt: nowSec - 1140,
    endedAt: null,
    lapCount: 45,
    driverCount: 6,
  },
  {
    id: "stracker:412",
    trackId: "spa",
    trackName: "Circuit de Spa-Francorchamps",
    type: 3,
    name: "GT3 Endurance Sprint",
    startedAt: nowSec - 90000,
    endedAt: nowSec - 86400,
    lapCount: 118,
    driverCount: 12,
  },
  {
    id: "stracker:409",
    trackId: "monza",
    trackName: "Autodromo Nazionale Monza",
    type: 2,
    name: "F2004 Qualify",
    startedAt: nowSec - 180000,
    endedAt: nowSec - 178200,
    lapCount: 64,
    driverCount: 9,
  },
];

export function buildMockDriverDetail(guid: string): DriverDetailResponse {
  const summary = MOCK_DRIVERS.find((d) => d.guid === guid) ?? MOCK_DRIVERS[0];
  const progression: DriverDetailResponse["progression"] = [];
  const baseMs = 111800;
  for (let i = 0; i < 18; i++) {
    const valid = i % 5 !== 2;
    const jitter = ((i * 37) % 11) * 90 - 400;
    const trend = Math.round(baseMs - i * 190 + jitter);
    progression.push({
      recordedAt: nowSec - (18 - i) * 3600,
      lapMs: valid ? trend : trend - 620,
      valid,
      trackId: "spa",
      carModel: "ks_ferrari_f2004",
    });
  }
  for (let i = 0; i < 10; i++) {
    const valid = i % 4 !== 1;
    progression.push({
      recordedAt: nowSec - (10 - i) * 5400,
      lapMs: 138500 - i * 160 + (i % 3) * 140,
      valid,
      trackId: "spa",
      carModel: "ks_porsche_911_gt3_r_2016",
    });
  }

  return {
    driver: {
      guid: summary.guid,
      name: summary.name,
      firstSeen: nowSec - 86400 * 24,
      lastSeen: summary.lastSeen,
      totalLaps: summary.totalLaps,
      validLaps: summary.validLaps,
    },
    pbs: MOCK_LEADERBOARD_ENTRIES.filter((e) => e.valid && e.driverGuid === summary.guid).length
      ? MOCK_LEADERBOARD_ENTRIES.filter((e) => e.valid && e.driverGuid === summary.guid)
      : [
          {
            ...MOCK_LEADERBOARD_ENTRIES[0],
            driverGuid: summary.guid,
            driverName: summary.name,
          },
        ],
    recentLaps: MOCK_LEADERBOARD_ENTRIES.slice(0, 6).map((e, idx) => ({
      ...e,
      lapId: 2000 + idx,
      driverGuid: summary.guid,
      driverName: summary.name,
    })),
    progression,
  };
}

export function buildMockSessionDetail(id: string): SessionDetailResponse {
  const sess = MOCK_SESSIONS.find((s) => s.id === id) ?? MOCK_SESSIONS[0];
  return {
    session: {
      ...sess,
      durationMin: 60,
      laps: sess.type === 3 ? 12 : 0,
      weather: "3_clear",
    },
    classification: [
      {
        rank: 1,
        driverGuid: "90000008000000001",
        driverName: "Lin_Racing",
        carModel: "ks_ferrari_f2004",
        carName: "Ferrari F2004",
        bestLapMs: 108420,
        totalLaps: 10,
        validLaps: 9,
        cuts: 1,
        gapMs: 0,
      },
      {
        rank: 2,
        driverGuid: "90000008000000002",
        driverName: "Kimi_Apex",
        carModel: "ks_ferrari_f2004",
        carName: "Ferrari F2004",
        bestLapMs: 108910,
        totalLaps: 8,
        validLaps: 8,
        cuts: 0,
        gapMs: 490,
      },
      {
        rank: 3,
        driverGuid: "90000008000000003",
        driverName: "Max_Telemetry",
        carModel: "ks_ferrari_f2004",
        carName: "Ferrari F2004",
        bestLapMs: 109540,
        totalLaps: 7,
        validLaps: 6,
        cuts: 2,
        gapMs: 1120,
      },
      {
        rank: 4,
        driverGuid: "90000008000000004",
        driverName: "Chen_GT3",
        carModel: "ks_porsche_911_gt3_r_2016",
        carName: "Porsche 911 GT3 R",
        bestLapMs: 136840,
        totalLaps: 11,
        validLaps: 11,
        cuts: 0,
        gapMs: 28420,
      },
    ],
    laps: MOCK_LEADERBOARD_ENTRIES,
  };
}

export const MOCK_SERVER_CONFIG: ServerFullConfig = {
  server: {
    name: "AC Hub Asia · Spa GT3 & F1 [Demo]",
    password: "",
    adminPassword: "demo-admin-password",
    maxClients: 24,
    udpPort: 9600,
    tcpPort: 9600,
    httpPort: 8081,
    track: "spa",
    configTrack: "",
    cars: ["ks_ferrari_f2004", "ks_porsche_911_gt3_r_2016", "bmw_m4_gt3"],
    sunAngle: 48,
    timeOfDayMult: 1,
    legalTyres: "M;S",
    fuelRate: 100,
    damageMultiplier: 0,
    tyreWearRate: 100,
    allowedTyresOut: 3,
    absAllowed: 1,
    tcAllowed: 1,
    stabilityAllowed: 0,
    autoclutchAllowed: 0,
    tyreBlanketsAllowed: 1,
    forceVirtualMirror: 1,
    pickupModeEnabled: 1,
    lockedEntryList: 0,
    loopMode: 1,
    welcomeMessage: "motd.txt",
    raceOverTime: 180,
    resultScreenTime: 90,
    startRule: 2,
  },
  sessions: {
    practice: { enabled: true, name: "Practice", time: 60, laps: 0, isOpen: 1, waitTime: 0 },
    qualify: { enabled: true, name: "Qualify", time: 15, laps: 0, isOpen: 1, waitTime: 0 },
    race: { enabled: true, name: "Race", time: 0, laps: 10, isOpen: 1, waitTime: 60 },
  },
  weather: [
    {
      graphics: "3_clear",
      baseTemperatureAmbient: 21,
      baseTemperatureRoad: 28,
      variationAmbient: 1,
      variationRoad: 2,
      windBaseSpeedMin: 2,
      windBaseSpeedMax: 8,
      windBaseDirection: 45,
      windVariationDirection: 15,
    },
  ],
  dynamicTrack: {
    sessionStart: 96,
    randomness: 2,
    sessionTransfer: 90,
    lapGain: 10,
  },
  entryList: [
    {
      carId: 0,
      model: "ks_ferrari_f2004",
      skin: "00_default",
      driverName: "Lin_Racing",
      team: "AC Hub Team",
      guid: "90000008000000001",
      ballast: 0,
      restrictor: 0,
      spectatorMode: 0,
      fixedSetup: "",
    },
    {
      carId: 1,
      model: "ks_porsche_911_gt3_r_2016",
      skin: "911_manthey",
      driverName: "",
      team: "",
      guid: "",
      ballast: 15,
      restrictor: 0,
      spectatorMode: 0,
      fixedSetup: "",
    },
  ],
  extraCfg: {
    minimumCspVersion: 2651,
    useSteamAuth: true,
    enableWeatherFx: true,
    enableRealTime: false,
    enableAi: false,
    enableCarReset: false,
    enableGlobalDrs: true,
    enableUnlimitedP2p: true,
    forceLights: false,
    serverDescription: "AC Hub 演示服务器配置（支持 CSP WeatherFX 与实时遥测）",
  },
};

export const MOCK_PRESETS: PresetSummary[] = [
  { id: "preset-spa-f1", name: "Spa F2004 冲刺练习", updatedAt: nowSec - 86400 },
  { id: "preset-gt3-endurance", name: "GT3 混跑排位+正赛", updatedAt: nowSec - 259200 },
];

export const MOCK_SERVER_STATUS: ServerStatus = {
  managed: false,
  running: true,
  pid: 0,
  uptimeSec: 18420,
  restarts: 0,
  lastError: "",
};

export const MOCK_CONTENT: ContentListResponse = {
  cars: [
    { model: "ks_ferrari_f2004", name: "Ferrari F2004", brand: "Ferrari", class: "F1", skins: ["00_default", "01_red", "02_scuderia"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "900 bhp", weight: "605 kg", topSpeed: "368 km/h" } },
    { model: "ks_porsche_911_gt3_r_2016", name: "Porsche 911 GT3 R 2016", brand: "Porsche", class: "GT3", skins: ["911_manthey", "00_white", "01_gulf"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "500 bhp", weight: "1220 kg", topSpeed: "285 km/h" } },
    { model: "bmw_m4_gt3", name: "BMW M4 GT3", brand: "BMW", class: "GT3", skins: ["07_m_sport", "99_rowe"], hasDataAcd: false, hasPreview: true, hasBadge: true, specs: { bhp: "590 bhp", weight: "1300 kg", topSpeed: "290 km/h" } },
    { model: "ks_lamborghini_huracan_gt3", name: "Lamborghini Huracan GT3", brand: "Lamborghini", class: "GT3", skins: ["63_squadra", "19_grasser"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "580 bhp", weight: "1239 kg", topSpeed: "288 km/h" } },
    { model: "ks_audi_r8_lms_2016", name: "Audi R8 LMS 2016", brand: "Audi", class: "GT3", skins: ["01_wrt", "02_land"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "585 bhp", weight: "1225 kg", topSpeed: "287 km/h" } },
    { model: "ks_mercedes_amg_gt3", name: "Mercedes-AMG GT3", brand: "Mercedes-Benz", class: "GT3", skins: ["00_htp", "04_black_falcon"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "550 bhp", weight: "1285 kg", topSpeed: "286 km/h" } },
    { model: "ks_mclaren_650_gt3", name: "McLaren 650S GT3", brand: "McLaren", class: "GT3", skins: ["58_garage_59", "59_papaya"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "500 bhp", weight: "1240 kg", topSpeed: "284 km/h" } },
    { model: "ks_nissan_gtr_gt3", name: "Nissan GT-R Nismo GT3", brand: "Nissan", class: "GT3", skins: ["23_nismo", "35_rj_motorsport"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "550 bhp", weight: "1300 kg", topSpeed: "285 km/h" } },
    { model: "ks_ferrari_488_gt3", name: "Ferrari 488 GT3", brand: "Ferrari", class: "GT3", skins: ["51_af_corse", "71_smp"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "550 bhp", weight: "1260 kg", topSpeed: "289 km/h" } },
    { model: "ks_porsche_911_rsr_2017", name: "Porsche 911 RSR 2017", brand: "Porsche", class: "GTE", skins: ["91_gt_team", "92_gt_team"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "510 bhp", weight: "1243 kg", topSpeed: "294 km/h" } },
    { model: "ks_ferrari_sf70h", name: "Ferrari SF70H", brand: "Ferrari", class: "F1", skins: ["05_vettel", "07_raikkonen"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "960 bhp", weight: "728 kg", topSpeed: "355 km/h" } },
    { model: "ks_lotus_98t", name: "Lotus 98T", brand: "Lotus", class: "Classic F1", skins: ["11_dumfries", "12_senna"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "900+ bhp", weight: "540 kg", topSpeed: "340 km/h" } },
    { model: "ks_mazda_787b", name: "Mazda 787B", brand: "Mazda", class: "Group C", skins: ["55_renown", "18_mazdaspeed"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "700 bhp", weight: "830 kg", topSpeed: "352 km/h" } },
    { model: "ks_porsche_962c_longtail", name: "Porsche 962C Longtail", brand: "Porsche", class: "Group C", skins: ["17_rothmans", "01_brun"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "750 bhp", weight: "850 kg", topSpeed: "365 km/h" } },
    { model: "ks_bmw_m3_e30_dtm", name: "BMW M3 E30 Group A", brand: "BMW", class: "DTM", skins: ["01_warsteiner", "03_jagermeister"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "355 bhp", weight: "980 kg", topSpeed: "265 km/h" } },
    { model: "ks_alfa_romeo_155_v6", name: "Alfa Romeo 155 Ti V6", brand: "Alfa Romeo", class: "DTM", skins: ["07_martini", "08_larini"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "420 bhp", weight: "1010 kg", topSpeed: "280 km/h" } },
    { model: "ks_mercedes_190_evo2", name: "Mercedes-Benz 190E Evo II", brand: "Mercedes-Benz", class: "DTM", skins: ["03_berlin", "10_sonax"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "373 bhp", weight: "980 kg", topSpeed: "272 km/h" } },
    { model: "ks_mazda_mx5_cup", name: "Mazda MX-5 Cup", brand: "Mazda", class: "Cup", skins: ["00_red", "01_blue", "02_green"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "162 bhp", weight: "1025 kg", topSpeed: "212 km/h" } },
    { model: "ks_toyota_gt86", name: "Toyota GT86", brand: "Toyota", class: "Street", skins: ["00_white", "01_orange"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "200 bhp", weight: "1250 kg", topSpeed: "226 km/h" } },
    { model: "ks_toyota_supra_mkiv", name: "Toyota Supra MKIV", brand: "Toyota", class: "Street", skins: ["00_black", "01_silver"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "325 bhp", weight: "1570 kg", topSpeed: "262 km/h" } },
    { model: "ks_nissan_skyline_r34", name: "Nissan Skyline GT-R V-Spec", brand: "Nissan", class: "Street", skins: ["00_bayside_blue", "01_white"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "320 bhp", weight: "1560 kg", topSpeed: "258 km/h" } },
    { model: "ks_honda_nsx_r", name: "", brand: "Honda", class: "Street", skins: ["00_championship_white"], hasDataAcd: false, hasPreview: false, hasBadge: false },
    { model: "ks_ford_gt40", name: "Ford GT40", brand: "Ford", class: "Vintage", skins: ["06_gulf", "01_shelby"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "485 bhp", weight: "998 kg", topSpeed: "330 km/h" } },
    { model: "ks_corvette_c7r", name: "Chevrolet Corvette C7.R", brand: "Chevrolet", class: "GTE", skins: ["03_yellow", "04_yellow"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "491 bhp", weight: "1245 kg", topSpeed: "295 km/h" } },
    { model: "ks_bmw_z4_gt3", name: "BMW Z4 GT3", brand: "BMW", class: "GT3", skins: ["19_schubert", "25_marc_vds"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "515 bhp", weight: "1190 kg", topSpeed: "280 km/h" } },
    { model: "ks_audi_tt_cup", name: "Audi TT Cup", brand: "Audi", class: "Cup", skins: ["00_default", "05_sport"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "310 bhp", weight: "1125 kg", topSpeed: "252 km/h" } },
    { model: "ks_porsche_911_gt3_cup_2017", name: "Porsche 911 GT3 Cup", brand: "Porsche", class: "Cup", skins: ["00_supercup"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "485 bhp", weight: "1200 kg", topSpeed: "285 km/h" } },
    { model: "ks_dallara_f312", name: "", brand: "Dallara", class: "Formula", skins: ["01_prema", "02_carlin"], hasDataAcd: false, hasPreview: true, hasBadge: true, specs: { bhp: "240 bhp", weight: "565 kg", topSpeed: "265 km/h" } },
    { model: "tatuusfa1", name: "Tatuus FA01", brand: "Tatuus", class: "Formula", skins: ["00_default", "01_italy"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "180 bhp", weight: "455 kg", topSpeed: "242 km/h" } },
    { model: "lotus_exos_125_s1", name: "Lotus Exos 125 S1", brand: "Lotus", class: "F1", skins: ["00_black_gold"], hasDataAcd: true, hasPreview: true, hasBadge: true, specs: { bhp: "650 bhp", weight: "650 kg", topSpeed: "330 km/h" } },
    { model: "rss_formula_hybrid_2024", name: "", brand: "RSS", class: "Formula", skins: ["01_carbon", "02_test"], hasDataAcd: false, hasPreview: true, hasBadge: true, specs: { bhp: "980 bhp", weight: "798 kg", topSpeed: "352 km/h" } },
    { model: "urd_radical_sr3", name: "Radical SR3 XX", brand: "URD", class: "Prototype", skins: ["01_orange"], hasDataAcd: false, hasPreview: false, hasBadge: false },
  ],
  tracks: [
    { id: "spa", track: "spa", layout: "", name: "Circuit de Spa-Francorchamps", lengthM: 7004, hasMap: false, ready: true, country: "Belgium", city: "Spa-Francorchamps", pitboxes: 24, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "monza", track: "monza", layout: "", name: "Autodromo Nazionale Monza", lengthM: 5793, hasMap: true, ready: true, country: "Italy", city: "Monza", pitboxes: 24, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "mugello", track: "mugello", layout: "", name: "Autodromo Internazionale del Mugello", lengthM: 5245, hasMap: false, ready: true, country: "Italy", city: "Scarperia", pitboxes: 24, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_silverstone|gp", track: "ks_silverstone", layout: "gp", name: "Silverstone GP", lengthM: 5891, hasMap: true, ready: true, country: "Great Britain", city: "Silverstone", pitboxes: 28, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_silverstone|international", track: "ks_silverstone", layout: "international", name: "Silverstone International", lengthM: 2979, hasMap: true, ready: true, country: "Great Britain", city: "Silverstone", pitboxes: 24, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_silverstone|national", track: "ks_silverstone", layout: "national", name: "Silverstone National", lengthM: 2639, hasMap: true, ready: true, country: "Great Britain", city: "Silverstone", pitboxes: 24, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_nurburgring|layout_gp_a", track: "ks_nurburgring", layout: "layout_gp_a", name: "Nurburgring GP (GT)", lengthM: 5148, hasMap: true, ready: true, country: "Germany", city: "Nurburg", pitboxes: 26, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_nurburgring|layout_sprint_a", track: "ks_nurburgring", layout: "layout_sprint_a", name: "Nurburgring Sprint (GT)", lengthM: 3629, hasMap: true, ready: true, country: "Germany", city: "Nurburg", pitboxes: 26, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_red_bull_ring|layout_gp", track: "ks_red_bull_ring", layout: "layout_gp", name: "Red Bull Ring GP", lengthM: 4318, hasMap: false, ready: true, country: "Austria", city: "Spielberg", pitboxes: 24, run: "clockwise", hasPreview: true, hasOutline: true },
    { id: "ks_brands_hatch|gp", track: "ks_brands_hatch", layout: "gp", name: "Brands Hatch GP", lengthM: 3908, hasMap: false, ready: false, country: "Great Britain", city: "Fawkham", pitboxes: 20, run: "clockwise", hasPreview: false, hasOutline: false },
    { id: "ks_nordschleife|nordschleife", track: "ks_nordschleife", layout: "nordschleife", name: "Nordschleife", lengthM: 20832, hasMap: false, ready: false, country: "Germany", city: "Nurburg", pitboxes: 32, run: "clockwise", hasPreview: true, hasOutline: true },
  ],
};

export const MOCK_NOTIFIERS: NotifierConfig[] = [
  {
    id: "notif-discord-1",
    kind: "discord",
    url: "https://discord.com/api/webhooks/000000000000000000/example-token",
    token: "",
    target: "#ac-lap-records",
    events: ["pb", "record", "session_end"],
    enabled: true,
  },
  {
    id: "notif-onebot-1",
    kind: "onebot",
    url: "http://127.0.0.1:3000/send_group_msg",
    token: "example-onebot-token",
    target: "100000001",
    events: ["record", "session_end"],
    enabled: true,
  },
];

export const MOCK_SETTINGS: AdminSettings = {
  "sectors:spa": [0.31, 0.72],
  "sectors:monza": [0.3333, 0.6667],
};

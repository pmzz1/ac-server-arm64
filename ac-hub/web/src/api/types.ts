export interface Vec3 {
  x: number;
  y: number;
  z: number;
}

export interface CruiseCar {
  model: string;
  name: string;
  brand: string;
}

export interface CruiseDownload {
  label: string;
  description: string;
  code: string;
  directUrl: string;
  portalUrl: string;
}

export interface CruiseStatus {
  id?: string;
  enabled: boolean;
  online: boolean;
  navBadge?: string;
  navLabel?: string;
  accent?: string;
  badges?: string[];
  tags?: string[];
  lengthLabel?: string;
  name: string;
  trackLabel?: string;
  trackId?: string;
  joinUrl: string;
  connectedDrivers: number;
  maxClients: number;
  cars?: CruiseCar[];
  downloads?: CruiseDownload[];
}

export interface ServerInfo {
  serverName: string;
  siteTitle: string;
  trackId: string;
  trackName: string;
  sessionType: number;
  sessionName: string;
  connectedDrivers: number;
  maxClients: number;
  joinUrl: string;
  managed: boolean;
  udpConnected: boolean;
  cruise?: CruiseStatus;
  cruises?: CruiseStatus[];
}

export interface LiveSession {
  id: string;
  serverName: string;
  trackId: string;
  trackName: string;
  name: string;
  type: number; // 1=Practice, 2=Qualify, 3=Race, 4=Drag, 5=Drift
  timeSec: number;
  laps: number;
  elapsedMs: number;
  ambientTemp: number;
  roadTemp: number;
  weather: string;
  grip: number;
}

export interface LiveCar {
  carId: number;
  connected: boolean;
  driverName: string;
  driverGuid: string;
  carModel: string;
  carName: string;
  carSkin: string;
  pos: Vec3;
  vel: Vec3;
  speedKmh: number;
  gear: number;
  rpm: number;
  splinePos: number;
  lapsCompleted: number;
  bestLapMs: number | null;
  lastLapMs: number | null;
  lastS1Ms: number | null;
  lastS2Ms: number | null;
  lastS3Ms: number | null;
  bestS1Ms: number | null;
  bestS2Ms: number | null;
  bestS3Ms: number | null;
  gapMs: number | null;
  intervalMs: number;
  position: number;
  positionChange: number;
  currentSector: number;
  curS1Ms: number;
  curS2Ms: number;
  lastLapCuts: number;
  miniSectors: number[];
}

export interface BestSectors {
  s1Ms: number | null;
  s2Ms: number | null;
  s3Ms: number | null;
}

export interface ChatMessage {
  time: number;
  driverName: string;
  message: string;
}

export interface LiveEvent {
  time: number;
  type: "lap" | "connect" | "disconnect" | "collision" | string;
  text: string;
}

export interface LiveSnapshot {
  session: LiveSession;
  cars: LiveCar[];
  bestSectors: BestSectors;
  chat: ChatMessage[];
  events: LiveEvent[];
}

export interface LiveLapEvent {
  carId?: number;
  lapMs: number;
  s1Ms: number | null;
  s2Ms: number | null;
  s3Ms: number | null;
  valid: boolean;
  driverName: string;
  driverGuid: string;
  carModel: string;
  isPb?: boolean;
  isRecord?: boolean;
}

export type LiveWsMessage =
  | { type: "snapshot"; data: LiveSnapshot }
  | { type: "cars"; data: { t: number; cars: Array<Partial<LiveCar> & { carId: number }> } }
  | { type: "lap"; data: LiveLapEvent }
  | { type: "session"; data: LiveSession }
  | { type: "chat"; data: ChatMessage }
  | { type: "connect" | "disconnect" | "event"; data: LiveEvent };

export interface TrackItem {
  id: string;
  name: string;
  lengthM: number;
  lapCount: number;
}

export interface CarItem {
  model: string;
  name: string;
  brand: string;
  lapCount: number;
}

export interface MapIni {
  width: number;
  height: number;
  xOffset: number;
  zOffset: number;
  scaleFactor: number;
  margin: number;
}

export interface TrackOutlinePoint {
  x: number;
  z: number;
  s: number;
}

export interface TrackMapData {
  trackId: string;
  mode: "image" | "outline" | "none";
  imageUrl?: string;
  mapIni?: MapIni;
  outline?: TrackOutlinePoint[];
}

export interface LeaderboardEntry {
  rank: number;
  lapId: number;
  driverGuid: string;
  driverName: string;
  carModel: string;
  carName: string;
  trackId: string;
  lapMs: number;
  gapMs: number;
  s1Ms: number | null;
  s2Ms: number | null;
  s3Ms: number | null;
  sectorsEstimated: boolean;
  cuts: number;
  valid: boolean;
  grip: number;
  maxSpeedKmh: number;
  recordedAt: number;
  source: "live" | "stracker" | string;
  invalidatedByAdmin: boolean;
}

export interface LeaderboardResponse {
  trackId: string;
  carModel: string;
  theoreticalBest: {
    lapMs: number | null;
    s1Ms: number | null;
    s2Ms: number | null;
    s3Ms: number | null;
  };
  entries: LeaderboardEntry[];
}

export interface TrackRecord {
  trackId: string;
  trackName: string;
  carModel: string;
  carName: string;
  driverGuid: string;
  driverName: string;
  lapMs: number;
  recordedAt: number;
  totalLaps: number;
}

export interface DriverSummary {
  guid: string;
  name: string;
  totalLaps: number;
  validLaps: number;
  bestTrack: string;
  lastSeen: number;
}

export interface DriverProgressionPoint {
  recordedAt: number;
  lapMs: number;
  valid: boolean;
  trackId: string;
  carModel: string;
}

export interface DriverDetailResponse {
  driver: {
    guid: string;
    name: string;
    firstSeen: number;
    lastSeen: number;
    totalLaps: number;
    validLaps: number;
  };
  pbs: LeaderboardEntry[];
  recentLaps: LeaderboardEntry[];
  progression: DriverProgressionPoint[];
}

export interface SessionSummary {
  id: string;
  trackId: string;
  trackName: string;
  type: number;
  name: string;
  startedAt: number;
  endedAt: number | null;
  lapCount: number;
  driverCount: number;
}

export interface SessionClassificationRow {
  rank: number;
  driverGuid: string;
  driverName: string;
  carModel: string;
  carName: string;
  bestLapMs: number | null;
  totalLaps: number;
  validLaps: number;
  cuts: number;
  gapMs: number | null;
}

export interface SessionDetailResponse {
  session: SessionSummary & {
    durationMin?: number;
    laps?: number;
    weather?: string;
  };
  classification: SessionClassificationRow[];
  laps: LeaderboardEntry[];
}

export interface AuthMeResponse {
  authenticated: boolean;
  username: string;
}

export interface ServerSessionBlock {
  enabled: boolean;
  name: string;
  time: number;
  laps: number;
  isOpen: number;
  waitTime: number;
}

export interface ServerWeatherItem {
  graphics: string;
  baseTemperatureAmbient: number;
  baseTemperatureRoad: number;
  variationAmbient: number;
  variationRoad: number;
  windBaseSpeedMin: number;
  windBaseSpeedMax: number;
  windBaseDirection: number;
  windVariationDirection: number;
}

export interface ServerEntrySlot {
  carId: number;
  model: string;
  skin: string;
  driverName: string;
  team: string;
  guid: string;
  ballast: number;
  restrictor: number;
  spectatorMode: number;
  fixedSetup: string;
}

export interface ServerFullConfig {
  server: {
    name: string;
    password: string;
    adminPassword: string;
    maxClients: number;
    udpPort: number;
    tcpPort: number;
    httpPort: number;
    track: string;
    configTrack: string;
    cars: string[];
    sunAngle: number;
    timeOfDayMult: number;
    legalTyres: string;
    fuelRate: number;
    damageMultiplier: number;
    tyreWearRate: number;
    allowedTyresOut: number;
    absAllowed: number;
    tcAllowed: number;
    stabilityAllowed: number;
    autoclutchAllowed: number;
    tyreBlanketsAllowed: number;
    forceVirtualMirror: number;
    pickupModeEnabled: number;
    lockedEntryList: number;
    loopMode: number;
    welcomeMessage: string;
    raceOverTime: number;
    resultScreenTime: number;
    startRule: number;
  };
  sessions: {
    practice: ServerSessionBlock;
    qualify: ServerSessionBlock;
    race: ServerSessionBlock;
  };
  weather: ServerWeatherItem[];
  dynamicTrack: {
    sessionStart: number;
    randomness: number;
    sessionTransfer: number;
    lapGain: number;
  };
  entryList: ServerEntrySlot[];
  extraCfg: {
    minimumCspVersion: number;
    useSteamAuth: boolean;
    enableWeatherFx: boolean;
    enableRealTime: boolean;
    enableAi: boolean;
    enableCarReset: boolean;
    enableGlobalDrs: boolean;
    enableUnlimitedP2p: boolean;
    forceLights: boolean;
    serverDescription: string;
  };
}

export interface PresetSummary {
  id: string;
  name: string;
  updatedAt: number;
}

export interface ServerStatus {
  managed: boolean;
  running: boolean;
  pid: number;
  uptimeSec: number;
  restarts: number;
  lastError: string;
}

export interface ContentCar {
  model: string;
  name: string;
  brand: string;
  skins: string[];
  hasDataAcd: boolean;
  class?: string;
  hasPreview?: boolean;
  hasBadge?: boolean;
  specs?: {
    bhp?: string;
    torque?: string;
    weight?: string;
    topSpeed?: string;
    acceleration?: string;
    pwratio?: string;
  };
}

export interface ContentTrack {
  id: string;
  track: string;
  layout: string;
  name: string;
  lengthM: number;
  hasMap: boolean;
  ready: boolean;
  country?: string;
  city?: string;
  pitboxes?: number;
  run?: string;
  hasPreview?: boolean;
  hasOutline?: boolean;
}

export interface ContentListResponse {
  cars: ContentCar[];
  tracks: ContentTrack[];
}

export interface UploadInitResponse {
  uploadId: string;
  chunkSize: number;
}

export interface UploadChunkResponse {
  receivedBytes: number;
}

export interface UploadCompleteResponse {
  kind: "car" | "track";
  installed: string[];
}

export interface NotifierConfig {
  id: string;
  kind: "discord" | "onebot" | "webhook";
  url: string;
  token: string;
  target: string;
  events: string[];
  enabled: boolean;
}

export type AdminSettings = Record<string, unknown>;

package cruise

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	maxSplineHeaderPoints = 1_000_000
	defaultMaxSplinePts   = 4096
	defaultCarCount       = 24
	defaultTargetCPU      = 25
	autopilotWindow       = 50 * time.Millisecond

	ScheduleTidal    = "tidal"
	ScheduleConstant = "constant"
	minActiveCPUPct  = 1.0
)

// NormalizeSchedule canonicalizes a cruise autopilot schedule setting.
// Empty or "tidal" maps to ScheduleTidal; "constant" maps to ScheduleConstant.
// Unknown values return (ScheduleTidal, false).
func NormalizeSchedule(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ScheduleTidal:
		return ScheduleTidal, true
	case ScheduleConstant:
		return ScheduleConstant, true
	default:
		return ScheduleTidal, false
	}
}

func splitmix64Float(state *uint64) float64 {
	*state += 0x9e3779b97f4a7c15
	z := *state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(1<<53)
}

func raisedCosinePlateau(t, center, plateauHalf, ramp float64) float64 {
	diff := math.Abs(t - center)
	if diff <= plateauHalf {
		return 1.0
	}
	if ramp <= 0 || diff >= plateauHalf+ramp {
		return 0.0
	}
	u := (diff - plateauHalf) / ramp
	return 0.5 * (1.0 + math.Cos(math.Pi*u))
}

// TidalTargetCPUPercent computes an organic, C1-continuous target host CPU percentage for the given
// local wall-clock instant. It evaluates a 3-day local calendar window (-1, 0, +1) so evening waves
// extending past midnight never produce a step discontinuity at 00:00.
func TidalTargetCPUPercent(now time.Time, baseTarget int) float64 {
	if baseTarget <= 0 {
		baseTarget = defaultTargetCPU
	}
	if baseTarget < 5 {
		baseTarget = 5
	}
	if baseTarget > 60 {
		baseTarget = 60
	}

	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	env := 0.0

	for dayOffset := -1; dayOffset <= 1; dayOffset++ {
		dayStart := todayStart.AddDate(0, 0, dayOffset)
		tHours := now.Sub(dayStart).Hours()
		y, m, d := dayStart.Date()
		state := (uint64(y)*10000 + uint64(m)*100 + uint64(d)) ^ 0x6a09e667f3bcc908
		u1 := splitmix64Float(&state)
		u2 := splitmix64Float(&state)
		u3 := splitmix64Float(&state)
		u4 := splitmix64Float(&state)
		u5 := splitmix64Float(&state)
		u6 := splitmix64Float(&state)

		wd := dayStart.Weekday()
		dayEnv := 0.0

		// 1. Midday cruise session (daily)
		c1 := 12.8 + (u1-0.5)*0.9
		p1 := 0.25 + u2*0.20
		r1 := 0.55 + u3*0.20
		a1 := 0.88 + u4*0.18
		if v := a1 * raisedCosinePlateau(tHours, c1, p1, r1); v > dayEnv {
			dayEnv = v
		}

		// 2. Afternoon session (Saturday & Sunday only)
		if wd == time.Saturday || wd == time.Sunday {
			c2 := 16.0 + (u5-0.5)*0.8
			p2 := 0.30 + (1.0-u2)*0.20
			r2 := 0.55 + u6*0.20
			a2 := 0.86 + u1*0.18
			if v := a2 * raisedCosinePlateau(tHours, c2, p2, r2); v > dayEnv {
				dayEnv = v
			}
		}

		// 3. Evening prime-time session (daily, slightly stronger on Fri/Sat/Sun)
		c3 := 21.3 + (u3-0.5)*0.9
		p3 := 0.95 + u5*0.30
		r3 := 0.75 + u6*0.25
		a3 := 1.06 + u2*0.14
		if wd == time.Friday || wd == time.Saturday || wd == time.Sunday {
			a3 += 0.06
		}
		if v := a3 * raisedCosinePlateau(tHours, c3, p3, r3); v > dayEnv {
			dayEnv = v
		}

		if dayEnv > env {
			env = dayEnv
		}
	}

	if env <= 0 {
		return 0
	}

	m := float64(now.UnixNano()) / float64(time.Minute)
	ripple := 1.0 +
		0.11*math.Sin(2.0*math.Pi*m/43.7+1.1) +
		0.07*math.Sin(2.0*math.Pi*m/17.3+2.4) +
		0.05*math.Cos(2.0*math.Pi*m/6.7+0.5)

	pct := env * float64(baseTarget) * ripple
	if pct < 0 {
		return 0
	}
	if pct > 60 {
		return 60
	}
	return pct
}

// SplinePoint is a single 3D point sampled from a Kunos Assetto Corsa fast_lane.ai file.
type SplinePoint struct {
	X    float64
	Y    float64
	Z    float64
	Dist float64
}

// LoadFastLaneSpline streams the header and 3D point table from a Kunos fast_lane.ai binary file,
// downsampling to at most maxPoints so memory usage stays well under 1 MB even for 200+ MB splines.
func LoadFastLaneSpline(path string, maxPoints int) ([]SplinePoint, float64, error) {
	if path == "" {
		return nil, 0, errors.New("empty spline path")
	}
	if maxPoints < 64 {
		maxPoints = defaultMaxSplinePts
	}
	if maxPoints > 8192 {
		maxPoints = 8192
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	r := bufio.NewReaderSize(f, 64*1024)

	var hdr [4]int32
	if err := binary.Read(r, binary.LittleEndian, &hdr); err != nil {
		return nil, 0, fmt.Errorf("read fast_lane header: %w", err)
	}
	count := int(hdr[1])
	if count < 16 || count > maxSplineHeaderPoints {
		return nil, 0, fmt.Errorf("invalid spline point count %d", count)
	}

	targetPts := count
	if count > maxPoints {
		targetPts = maxPoints
	}

	pts := make([]SplinePoint, 0, targetPts)
	var raw [20]byte
	var prev SplinePoint
	var accumDist float64
	hasPrev := false

	sampleIdx := 0
	nextTarget := 0

	for i := 0; i < count; i++ {
		if _, err := io.ReadFull(r, raw[:]); err != nil {
			return nil, 0, fmt.Errorf("read spline point %d: %w", i, err)
		}
		if i < nextTarget {
			continue
		}
		sampleIdx++
		if targetPts >= count {
			nextTarget = i + 1
		} else if sampleIdx >= targetPts {
			nextTarget = count
		} else {
			nextTarget = int(math.Round(float64(sampleIdx) * float64(count-1) / float64(targetPts-1)))
			if nextTarget <= i {
				nextTarget = i + 1
			}
		}
		x := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[0:4])))
		y := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4:8])))
		z := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[8:12])))
		d := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[12:16])))
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
			continue
		}
		if hasPrev {
			dx := x - prev.X
			dy := y - prev.Y
			dz := z - prev.Z
			seg := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if seg < 5000 {
				accumDist += seg
			}
		}
		if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 {
			d = accumDist
		}
		pt := SplinePoint{X: x, Y: y, Z: z, Dist: d}
		pts = append(pts, pt)
		prev = pt
		hasPrev = true
	}

	if len(pts) < 16 {
		return nil, 0, errors.New("too few valid spline points")
	}

	// Always normalize distances monotonically from cumulative 3D arc length so
	// arc-length lookup (sort.Search) is strictly non-decreasing even if the file's dist field resets.
	totalLen := 0.0
	pts[0].Dist = 0
	for i := 1; i < len(pts); i++ {
		dx := pts[i].X - pts[i-1].X
		dy := pts[i].Y - pts[i-1].Y
		dz := pts[i].Z - pts[i-1].Z
		seg := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if seg < 5000 {
			totalLen += seg
		}
		pts[i].Dist = totalLen
	}
	if totalLen < 500 {
		return nil, 0, errors.New("spline total length too short")
	}
	return pts, totalLen, nil
}

// SyntheticHighwaySpline builds a deterministic 30 km expressway closed loop used when no fast_lane.ai file is available.
func SyntheticHighwaySpline(numPoints int) ([]SplinePoint, float64) {
	if numPoints < 64 {
		numPoints = 512
	}
	pts := make([]SplinePoint, numPoints)
	const radiusX = 4800.0
	const radiusZ = 3400.0
	var totalLen float64
	for i := 0; i < numPoints; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(numPoints)
		x := radiusX*math.Cos(theta) + 600.0*math.Sin(3.0*theta)
		z := radiusZ*math.Sin(theta) + 450.0*math.Cos(2.0*theta)
		y := 18.0 * math.Sin(4.0*theta)
		if i > 0 {
			dx := x - pts[i-1].X
			dy := y - pts[i-1].Y
			dz := z - pts[i-1].Z
			totalLen += math.Sqrt(dx*dx + dy*dy + dz*dz)
		}
		pts[i] = SplinePoint{X: x, Y: y, Z: z, Dist: totalLen}
	}
	return pts, totalLen
}

type simCar struct {
	distM       float64 // cumulative distance along spline in meters [0, totalLen)
	speedMs     float64 // m/s
	targetMs    float64 // desired cruising speed m/s
	laneOffset  float64 // lateral lane offset in meters (-3.5..+3.5)
	massKg      float64
	dragCoeff   float64
	maxAccelMs2 float64
	gear        int
	rpm         float64
	posX        float64
	posY        float64
	posZ        float64
}

// Autopilot runs a multi-car IDM + curvature + aerodynamics highway cruise simulation
// paced cleanly to targetCPUPercent of total host CPU while idle.
type Autopilot struct {
	spline       []SplinePoint
	totalLen     float64
	closedLoop   bool
	cars         []simCar
	targetCPUPct int
	schedule     string
	nowFn        func() time.Time
	sink         float64 // prevents dead-code elimination of physics outputs
}

func NewAutopilot(spline []SplinePoint, totalLen float64, carCount int, targetCPUPercent int) *Autopilot {
	if len(spline) < 16 || totalLen < 500 {
		spline, totalLen = SyntheticHighwaySpline(512)
	}
	if carCount <= 0 {
		carCount = defaultCarCount
	}
	if carCount < 4 {
		carCount = 4
	}
	if carCount > 64 {
		carCount = 64
	}
	if targetCPUPercent <= 0 {
		targetCPUPercent = defaultTargetCPU
	}
	if targetCPUPercent < 5 {
		targetCPUPercent = 5
	}
	if targetCPUPercent > 60 {
		targetCPUPercent = 60
	}

	first, last := spline[0], spline[len(spline)-1]
	endGap := math.Sqrt(
		(last.X-first.X)*(last.X-first.X) +
			(last.Y-first.Y)*(last.Y-first.Y) +
			(last.Z-first.Z)*(last.Z-first.Z),
	)
	closedLoop := endGap < 250.0
	if closedLoop && endGap > 1e-3 {
		cloned := make([]SplinePoint, len(spline)+1)
		copy(cloned, spline)
		cloned[len(spline)] = SplinePoint{X: first.X, Y: first.Y, Z: first.Z, Dist: totalLen + endGap}
		spline = cloned
		totalLen += endGap
	}

	ap := &Autopilot{
		spline:       spline,
		totalLen:     totalLen,
		closedLoop:   closedLoop,
		cars:         make([]simCar, carCount),
		targetCPUPct: targetCPUPercent,
		schedule:     ScheduleTidal,
		nowFn:        time.Now,
	}

	for i := 0; i < carCount; i++ {
		frac := float64(i) / float64(carCount)
		// JDM cruise target speeds between 82 and 138 km/h (22.8 .. 38.3 m/s)
		targetKmh := 82.0 + float64((i*17)%57)
		lane := float64((i%3)-1) * 3.2
		distM := frac * totalLen
		x, y, z, _ := ap.sampleAtDistance(distM)
		ap.cars[i] = simCar{
			distM:       distM,
			speedMs:     (targetKmh * 0.85) / 3.6,
			targetMs:    targetKmh / 3.6,
			laneOffset:  lane,
			massKg:      1150.0 + float64((i*73)%420),
			dragCoeff:   0.29 + 0.01*float64(i%7),
			maxAccelMs2: 3.4 + 0.25*float64(i%5),
			gear:        4,
			rpm:         3800,
			posX:        x,
			posY:        y,
			posZ:        z,
		}
	}

	return ap
}

func (a *Autopilot) CarCount() int {
	return len(a.cars)
}

func (a *Autopilot) SetSchedule(schedule string) {
	norm, _ := NormalizeSchedule(schedule)
	a.schedule = norm
}

func (a *Autopilot) SetClock(fn func() time.Time) {
	if fn != nil {
		a.nowFn = fn
	}
}

func (a *Autopilot) EffectiveTargetCPU(now time.Time) float64 {
	if a.schedule == ScheduleConstant {
		return float64(a.targetCPUPct)
	}
	return TidalTargetCPUPercent(now, a.targetCPUPct)
}

func (a *Autopilot) sampleAtDistance(distM float64) (x, y, z, curvature float64) {
	n := len(a.spline)
	if a.totalLen <= 0 || n < 2 {
		return 0, 0, 0, 0
	}
	d := math.Mod(distM, a.totalLen)
	if d < 0 {
		d += a.totalLen
	}

	// Binary search the first point whose cumulative Dist >= d.
	hi := sort.Search(n, func(i int) bool {
		return a.spline[i].Dist >= d
	})
	if hi <= 0 {
		hi = 1
	} else if hi >= n {
		hi = n - 1
	}
	lo := hi - 1

	p0 := a.spline[lo]
	p1 := a.spline[hi]
	segLen := p1.Dist - p0.Dist
	frac := 0.0
	if segLen > 1e-6 {
		frac = (d - p0.Dist) / segLen
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
	}
	x = p0.X + (p1.X-p0.X)*frac
	y = p0.Y + (p1.Y-p0.Y)*frac
	z = p0.Z + (p1.Z-p0.Z)*frac

	// Estimate local road curvature using +/- 4 samples without wrapping open routes across endpoints.
	prevIdx := lo - 4
	nextIdx := lo + 4
	if a.closedLoop {
		prevIdx = (prevIdx + n) % n
		nextIdx = nextIdx % n
	} else {
		if prevIdx < 0 {
			prevIdx = 0
		}
		if nextIdx >= n {
			nextIdx = n - 1
		}
	}
	pPrev := a.spline[prevIdx]
	pNext := a.spline[nextIdx]
	v1x, v1z := p0.X-pPrev.X, p0.Z-pPrev.Z
	v2x, v2z := pNext.X-p0.X, pNext.Z-p0.Z
	mag := math.Sqrt((v1x*v1x+v1z*v1z)*(v2x*v2x+v2z*v2z)) + 1e-6
	cosTheta := (v1x*v2x + v1z*v2z) / mag
	if cosTheta > 1 {
		cosTheta = 1
	} else if cosTheta < -1 {
		cosTheta = -1
	}
	curvature = math.Acos(cosTheta)
	return x, y, z, curvature
}

// Step advances all virtual JDM cars by dt seconds along cumulative spline arc length using
// IDM car-following, corner braking, and aero drag. Returns fleet average speed in km/h.
func (a *Autopilot) Step(dt float64) float64 {
	nCars := len(a.cars)
	var sumSpeed float64

	for i := 0; i < nCars; i++ {
		c := &a.cars[i]
		x, y, z, curv := a.sampleAtDistance(c.distM)
		c.posX, c.posY, c.posZ = x, y, z

		// Corner-limited desired speed
		cornerFactor := 1.0 / (1.0 + 2.8*curv)
		vDesired := c.targetMs * math.Max(0.48, cornerFactor)

		// Longitudinal spline-distance radar scan against all other vehicles in the same lane
		minGap := 250.0
		relVel := 0.0
		for j := 0; j < nCars; j++ {
			if i == j {
				continue
			}
			o := &a.cars[j]
			if math.Abs(c.laneOffset-o.laneOffset) > 2.2 {
				continue
			}
			var dAhead float64
			if a.closedLoop {
				dAhead = math.Mod(o.distM-c.distM+a.totalLen, a.totalLen)
			} else {
				dAhead = o.distM - c.distM
			}
			if dAhead > 0.5 && dAhead < minGap {
				minGap = dAhead
				relVel = c.speedMs - o.speedMs
			}
		}

		// Intelligent Driver Model (IDM) longitudinal acceleration + aerodynamic drag
		const s0 = 6.0
		const headway = 1.35
		const bComf = 3.2
		sStar := s0 + math.Max(0.0, c.speedMs*headway+(c.speedMs*relVel)/(2.0*math.Sqrt(c.maxAccelMs2*bComf)))
		freeTerm := 1.0 - math.Pow(c.speedMs/math.Max(vDesired, 5.0), 4.0)
		intTerm := math.Pow(sStar/math.Max(minGap, 2.0), 2.0)
		aeroDecel := (0.5 * 1.225 * c.dragCoeff * 2.05 * c.speedMs * c.speedMs) / c.massKg

		accel := c.maxAccelMs2*(freeTerm-intTerm) - aeroDecel*0.18
		if accel < -8.5 {
			accel = -8.5
		} else if accel > c.maxAccelMs2 {
			accel = c.maxAccelMs2
		}

		c.speedMs += accel * dt
		if c.speedMs < 11.0 {
			c.speedMs = 11.0
		} else if c.speedMs > 52.0 {
			c.speedMs = 52.0
		}

		// 6-speed transmission gear & RPM estimate
		kmh := c.speedMs * 3.6
		gear := int(kmh/34.0) + 1
		if gear < 1 {
			gear = 1
		} else if gear > 6 {
			gear = 6
		}
		c.gear = gear
		c.rpm = 2200.0 + (kmh/float64(gear))*95.0
		if c.rpm > 7800.0 {
			c.rpm = 7800.0
		}

		nextDist := c.distM + c.speedMs*dt
		if nextDist >= a.totalLen {
			nextDist = math.Mod(nextDist, a.totalLen)
		}
		c.distM = nextDist
		sumSpeed += kmh
		a.sink += c.rpm * 1e-9
	}

	if nCars == 0 {
		return 0
	}
	return sumSpeed / float64(nCars)
}

// Run executes the duty-cycled virtual JDM cruise simulation until ctx is cancelled.
// It consumes 0% CPU whenever shouldRun() returns false (e.g. any real player is online)
// or during tidal quiet hours when the target CPU falls below minActiveCPUPct.
func (a *Autopilot) Run(ctx context.Context, shouldRun func() bool, onUpdate func(active bool, avgKmh float64)) {
	procs := runtime.GOMAXPROCS(0)
	if procs < 1 {
		procs = 1
	}

	lastReport := time.Time{}
	wasActive := false

	idleTimer := time.NewTimer(200 * time.Millisecond)
	defer idleTimer.Stop()

	for {
		if ctx.Err() != nil {
			if wasActive && onUpdate != nil {
				onUpdate(false, 0)
			}
			return
		}

		if shouldRun == nil || !shouldRun() {
			if wasActive {
				wasActive = false
				if onUpdate != nil {
					onUpdate(false, 0)
				}
			}
			idleTimer.Reset(200 * time.Millisecond)
			select {
			case <-ctx.Done():
				return
			case <-idleTimer.C:
			}
			continue
		}

		now := time.Now()
		if a.nowFn != nil {
			now = a.nowFn()
		}
		pct := a.EffectiveTargetCPU(now)
		if pct < minActiveCPUPct {
			if wasActive {
				wasActive = false
				if onUpdate != nil {
					onUpdate(false, 0)
				}
			}
			idleTimer.Reset(250 * time.Millisecond)
			select {
			case <-ctx.Done():
				return
			case <-idleTimer.C:
			}
			continue
		}

		duty := (pct / 100.0) * float64(procs)
		if duty < 0.02 {
			duty = 0.02
		}
		if duty > 0.85 {
			duty = 0.85
		}
		workDur := time.Duration(float64(autopilotWindow) * duty)

		winStart := time.Now()
		var avgKmh float64
		for time.Since(winStart) < workDur {
			for k := 0; k < 4; k++ {
				avgKmh = a.Step(0.02)
			}
			if ctx.Err() != nil {
				break
			}
		}

		if !wasActive || time.Since(lastReport) >= 500*time.Millisecond {
			wasActive = true
			lastReport = time.Now()
			if onUpdate != nil {
				onUpdate(true, math.Round(avgKmh*10)/10)
			}
		}

		remaining := autopilotWindow - time.Since(winStart)
		if remaining > 0 {
			idleTimer.Reset(remaining)
			select {
			case <-ctx.Done():
				if onUpdate != nil {
					onUpdate(false, 0)
				}
				return
			case <-idleTimer.C:
			}
		}
	}
}

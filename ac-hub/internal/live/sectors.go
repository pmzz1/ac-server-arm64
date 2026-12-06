package live

import (
	"math"
	"sort"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
)

// DefaultSectorSplits is used when no custom `sectors:<trackId>` setting is configured.
var DefaultSectorSplits = [2]float64{1.0 / 3.0, 2.0 / 3.0}

// OutlineSample represents a single position/spline sample collected during a lap.
type OutlineSample struct {
	X float64
	Z float64
	S float64
}

type lapTiming struct {
	startNs     int64
	tS1Ns       int64
	tS2Ns       int64
	maxSpeedKmh float64
	points      []OutlineSample
}

// SectorTracker estimates sector times between CAR_UPDATE frames via linear interpolation.
type SectorTracker struct {
	hasPrev  bool
	sPrev    float64
	tPrevNs  int64

	curr             lapTiming
	pending          *lapTiming
	consumedCurrLap  bool
}

func (st *SectorTracker) Reset() {
	st.hasPrev = false
	st.sPrev = 0
	st.tPrevNs = 0
	st.curr = lapTiming{}
	st.pending = nil
	st.consumedCurrLap = false
}

// OnUpdate records a CAR_UPDATE frame and interpolates line/sector crossings.
func (st *SectorTracker) OnUpdate(splinePos float64, posX, posZ, speedKmh float64, tNs int64, splits [2]float64, collectOutline bool) {
	if math.IsNaN(splinePos) || math.IsInf(splinePos, 0) {
		return
	}
	if splinePos < 0 {
		splinePos = 0
	}
	if splinePos > 1 {
		splinePos = 1
	}

	if !st.hasPrev {
		st.hasPrev = true
		st.sPrev = splinePos
		st.tPrevNs = tNs
		if speedKmh > st.curr.maxSpeedKmh {
			st.curr.maxSpeedKmh = speedKmh
		}
		if collectOutline && st.curr.startNs > 0 {
			st.curr.points = append(st.curr.points, OutlineSample{X: posX, Z: posZ, S: splinePos})
		}
		return
	}

	if tNs > st.tPrevNs {
		sPrev := st.sPrev
		tPrev := st.tPrevNs
		dt := float64(tNs - tPrev)

		// Finish line crossing: sPrev > 0.9 && sCurr < 0.1
		if sPrev > 0.9 && splinePos < 0.1 {
			denom := (1.0 - sPrev) + splinePos
			var lapStartNs int64
			if denom > 0 {
				frac := (1.0 - sPrev) / denom
				lapStartNs = tPrev + int64(math.Round(frac*dt))
			} else {
				lapStartNs = tNs
			}

			if !st.consumedCurrLap && st.curr.startNs > 0 {
				cp := st.curr
				st.pending = &cp
			}
			st.consumedCurrLap = false
			st.curr = lapTiming{
				startNs:     lapStartNs,
				maxSpeedKmh: speedKmh,
			}
			if collectOutline {
				st.curr.points = make([]OutlineSample, 0, 256)
				st.curr.points = append(st.curr.points, OutlineSample{X: posX, Z: posZ, S: splinePos})
			}
		} else {
			// Guard against teleport/reset jumps when checking forward split crossings.
			if splinePos >= sPrev && (splinePos-sPrev) < 0.5 {
				split1 := splits[0]
				split2 := splits[1]
				if st.curr.tS1Ns == 0 && sPrev < split1 && splinePos >= split1 {
					frac := (split1 - sPrev) / (splinePos - sPrev)
					st.curr.tS1Ns = tPrev + int64(math.Round(frac*dt))
				}
				if st.curr.tS2Ns == 0 && sPrev < split2 && splinePos >= split2 {
					frac := (split2 - sPrev) / (splinePos - sPrev)
					st.curr.tS2Ns = tPrev + int64(math.Round(frac*dt))
				}
			}
			if speedKmh > st.curr.maxSpeedKmh {
				st.curr.maxSpeedKmh = speedKmh
			}
			if collectOutline && st.curr.startNs > 0 {
				st.curr.points = append(st.curr.points, OutlineSample{X: posX, Z: posZ, S: splinePos})
			}
		}
	}

	st.sPrev = splinePos
	st.tPrevNs = tNs
}

// SectorResult holds the resolved sector breakdown and telemetry summary for a completed lap.
type SectorResult struct {
	S1Ms             *int
	S2Ms             *int
	S3Ms             *int
	SectorsEstimated bool
	MaxSpeedKmh      float64
	Points           []OutlineSample
}

// OnLapCompleted resolves sector splits against the official lapTimeMs.
func (st *SectorTracker) OnLapCompleted(lapTimeMs int) SectorResult {
	var timing lapTiming
	if st.pending != nil {
		timing = *st.pending
		st.pending = nil
	} else {
		timing = st.curr
		st.consumedCurrLap = true
		st.curr = lapTiming{}
	}

	res := SectorResult{
		MaxSpeedKmh: timing.maxSpeedKmh,
		Points:      timing.points,
	}

	if lapTimeMs <= 0 || timing.startNs <= 0 || timing.tS1Ns <= timing.startNs || timing.tS2Ns <= timing.tS1Ns {
		return res
	}

	s1 := int(math.Round(float64(timing.tS1Ns-timing.startNs) / 1e6))
	s2 := int(math.Round(float64(timing.tS2Ns-timing.tS1Ns) / 1e6))
	s3 := lapTimeMs - s1 - s2
	if s1 <= 0 || s2 <= 0 || s3 <= 0 {
		return res
	}

	res.S1Ms = &s1
	res.S2Ms = &s2
	res.S3Ms = &s3
	res.SectorsEstimated = true
	return res
}

// SectorForSpline returns 1, 2, or 3 based on splinePos and split thresholds.
func SectorForSpline(splinePos float64, splits [2]float64) int {
	if splinePos < splits[0] {
		return 1
	}
	if splinePos < splits[1] {
		return 2
	}
	return 3
}

// BuildTrackOutline buckets samples into 1000 splinePos bins and averages (x, z).
func BuildTrackOutline(samples []OutlineSample) []store.OutlinePoint {
	const buckets = 1000
	type acc struct {
		sumX  float64
		sumZ  float64
		sumS  float64
		count int
	}
	bins := make([]acc, buckets)
	for _, pt := range samples {
		if math.IsNaN(pt.X) || math.IsNaN(pt.Z) || math.IsNaN(pt.S) {
			continue
		}
		idx := int(pt.S * buckets)
		if idx < 0 {
			idx = 0
		}
		if idx >= buckets {
			idx = buckets - 1
		}
		bins[idx].sumX += pt.X
		bins[idx].sumZ += pt.Z
		bins[idx].sumS += pt.S
		bins[idx].count++
	}

	out := make([]store.OutlinePoint, 0, buckets)
	for i := 0; i < buckets; i++ {
		b := bins[i]
		if b.count == 0 {
			continue
		}
		n := float64(b.count)
		out = append(out, store.OutlinePoint{
			X: math.Round((b.sumX/n)*1000) / 1000,
			Z: math.Round((b.sumZ/n)*1000) / 1000,
			S: math.Round((b.sumS/n)*10000) / 10000,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].S < out[j].S
	})
	return out
}

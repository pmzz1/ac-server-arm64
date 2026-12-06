package live

import (
	"math"
	"sort"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
)

// MiniSectorCount is the fixed number of mini-sectors per lap (8 per sector).
const MiniSectorCount = 24

// DefaultSectorSplits is used when no custom `sectors:<trackId>` setting is configured.
var DefaultSectorSplits = [2]float64{1.0 / 3.0, 2.0 / 3.0}

// OutlineSample represents a single position/spline sample collected during a lap.
type OutlineSample struct {
	X float64
	Z float64
	S float64
}

// MiniSectorTiming represents a single completed mini-sector duration.
type MiniSectorTiming struct {
	Index      int
	DurationNs int64
}

// UpdateResult summarizes mini-sector transitions observed during a CAR_UPDATE step.
type UpdateResult struct {
	NewLap       bool
	PrevLapSeg23 *MiniSectorTiming
	Completed    []MiniSectorTiming
}

type lapTiming struct {
	startNs     int64
	tS1Ns       int64
	tS2Ns       int64
	miniCrossNs [MiniSectorCount - 1]int64
	miniInvalid bool
	maxSpeedKmh float64
	points      []OutlineSample
}

// SectorTracker estimates sector and mini-sector times between CAR_UPDATE frames via linear interpolation.
type SectorTracker struct {
	hasPrev bool
	sPrev   float64
	tPrevNs int64

	curr            lapTiming
	pending         *lapTiming
	consumedCurrLap bool
}

func (st *SectorTracker) Reset() {
	st.hasPrev = false
	st.sPrev = 0
	st.tPrevNs = 0
	st.curr = lapTiming{}
	st.pending = nil
	st.consumedCurrLap = false
}

// MiniSectorBoundaries returns the 23 intermediate spline boundaries dividing
// [0, s1], [s1, s2], and [s2, 1] into 8 segments each (segment 23 ends at 1.0).
func MiniSectorBoundaries(splits [2]float64) [MiniSectorCount - 1]float64 {
	var b [MiniSectorCount - 1]float64
	s1 := splits[0]
	s2 := splits[1]
	for i := 0; i < 8; i++ {
		b[i] = s1 * float64(i+1) / 8.0
	}
	for i := 0; i < 8; i++ {
		b[8+i] = s1 + (s2-s1)*float64(i+1)/8.0
	}
	for i := 0; i < 7; i++ {
		b[16+i] = s2 + (1.0-s2)*float64(i+1)/8.0
	}
	return b
}

// CurrentSectorsMs returns the current lap's completed S1 and S2 durations in milliseconds (0 if not yet reached).
func (st *SectorTracker) CurrentSectorsMs() (curS1Ms, curS2Ms int) {
	if st.curr.startNs <= 0 || st.curr.tS1Ns <= st.curr.startNs {
		return 0, 0
	}
	s1 := int(math.Round(float64(st.curr.tS1Ns-st.curr.startNs) / 1e6))
	if s1 <= 0 {
		return 0, 0
	}
	curS1Ms = s1
	if st.curr.tS2Ns > st.curr.tS1Ns {
		s2 := int(math.Round(float64(st.curr.tS2Ns-st.curr.tS1Ns) / 1e6))
		if s2 > 0 {
			curS2Ms = s2
		}
	}
	return curS1Ms, curS2Ms
}

// OnUpdate records a CAR_UPDATE frame and interpolates line, sector, and mini-sector crossings.
func (st *SectorTracker) OnUpdate(splinePos float64, posX, posZ, speedKmh float64, tNs int64, splits [2]float64, collectOutline bool) UpdateResult {
	var res UpdateResult
	if math.IsNaN(splinePos) || math.IsInf(splinePos, 0) {
		return res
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
		return res
	}

	if tNs > st.tPrevNs {
		sPrev := st.sPrev
		tPrev := st.tPrevNs
		dt := float64(tNs - tPrev)
		boundaries := MiniSectorBoundaries(splits)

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

			// Close segment 23 for the finishing lap before resetting to the new lap.
			if st.curr.startNs > 0 && !st.curr.miniInvalid && st.curr.miniCrossNs[MiniSectorCount-2] > 0 && lapStartNs > st.curr.miniCrossNs[MiniSectorCount-2] {
				dur := lapStartNs - st.curr.miniCrossNs[MiniSectorCount-2]
				res.PrevLapSeg23 = &MiniSectorTiming{
					Index:      MiniSectorCount - 1,
					DurationNs: dur,
				}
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
			res.NewLap = true

			if collectOutline {
				st.curr.points = make([]OutlineSample, 0, 256)
				st.curr.points = append(st.curr.points, OutlineSample{X: posX, Z: posZ, S: splinePos})
			}

			// If the post-line splinePos already crossed early mini-sector boundaries of the new lap, interpolate from lapStartNs.
			if splinePos > 0 && tNs > lapStartNs {
				remDt := float64(tNs - lapStartNs)
				for k := 0; k < MiniSectorCount-1; k++ {
					if boundaries[k] <= splinePos {
						frac := boundaries[k] / splinePos
						tCross := lapStartNs + int64(math.Round(frac*remDt))
						st.curr.miniCrossNs[k] = tCross
						prevT := lapStartNs
						if k > 0 {
							prevT = st.curr.miniCrossNs[k-1]
						}
						if prevT > 0 && tCross > prevT {
							res.Completed = append(res.Completed, MiniSectorTiming{
								Index:      k,
								DurationNs: tCross - prevT,
							})
						}
					}
				}
			}
		} else {
			// Anomaly protection: mid-lap backward jump (>0.02) or forward teleport (>0.5) invalidates mini-sectors for this lap.
			if splinePos < sPrev-0.02 || splinePos-sPrev > 0.5 {
				st.curr.miniInvalid = true
			}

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

				if st.curr.startNs > 0 && !st.curr.miniInvalid {
					for k := 0; k < MiniSectorCount-1; k++ {
						if st.curr.miniCrossNs[k] == 0 && sPrev < boundaries[k] && splinePos >= boundaries[k] {
							frac := (boundaries[k] - sPrev) / (splinePos - sPrev)
							tCross := tPrev + int64(math.Round(frac*dt))
							st.curr.miniCrossNs[k] = tCross
							prevT := st.curr.startNs
							if k > 0 {
								prevT = st.curr.miniCrossNs[k-1]
							}
							if prevT > 0 && tCross > prevT {
								res.Completed = append(res.Completed, MiniSectorTiming{
									Index:      k,
									DurationNs: tCross - prevT,
								})
							}
						}
					}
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
	return res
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

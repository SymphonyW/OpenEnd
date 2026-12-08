package process

import (
	"math"
	"runtime"
	"sync"
	"time"
)

var defaultCPUSampler = newProcessCPUSampler(runtime.NumCPU())

type processCPUSampler struct {
	mu          sync.Mutex
	logicalCPUs float64
	previous    map[int32]processCPUSample
}

type processCPUSample struct {
	createdAt       int64
	totalCPUSeconds float64
	sampledAt       time.Time
	percent         float64
	valid           bool
}

func newProcessCPUSampler(logicalCPUs int) *processCPUSampler {
	if logicalCPUs <= 0 {
		logicalCPUs = 1
	}

	return &processCPUSampler{
		logicalCPUs: float64(logicalCPUs),
		previous:    make(map[int32]processCPUSample),
	}
}

func (sampler *processCPUSampler) Percent(pid int32, createdAt int64, totalCPUSeconds float64, sampledAt time.Time) float64 {
	if sampler == nil || pid <= 0 || createdAt <= 0 || sampledAt.IsZero() || invalidCPUValue(totalCPUSeconds) {
		return 0
	}

	sampler.mu.Lock()
	defer sampler.mu.Unlock()

	previous, hasPrevious := sampler.previous[pid]
	sample := processCPUSample{
		createdAt:       createdAt,
		totalCPUSeconds: totalCPUSeconds,
		sampledAt:       sampledAt,
	}

	if !hasPrevious || previous.createdAt != createdAt {
		sampler.previous[pid] = sample
		return 0
	}

	elapsedSeconds := sampledAt.Sub(previous.sampledAt).Seconds()
	deltaCPUSeconds := totalCPUSeconds - previous.totalCPUSeconds
	if elapsedSeconds <= 0 {
		return previous.percent
	}
	if deltaCPUSeconds >= 0 {
		sample.percent = normalizeCPUPercent(deltaCPUSeconds/elapsedSeconds*100, sampler.logicalCPUs)
		sample.valid = true
	}
	sampler.previous[pid] = sample
	return sample.percent
}

func (sampler *processCPUSampler) Prune(seenPIDs map[int32]struct{}) {
	if sampler == nil {
		return
	}

	sampler.mu.Lock()
	defer sampler.mu.Unlock()

	for pid := range sampler.previous {
		if _, ok := seenPIDs[pid]; !ok {
			delete(sampler.previous, pid)
		}
	}
}

func normalizeCPUPercent(value float64, logicalCPUs float64) float64 {
	if invalidCPUValue(value) {
		return 0
	}
	if logicalCPUs <= 0 {
		logicalCPUs = 1
	}

	percent := value / logicalCPUs
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}

	return roundOneDecimal(percent)
}

func invalidCPUValue(value float64) bool {
	return math.IsNaN(value) || math.IsInf(value, 0)
}

// LatestCPUSample reads the same interval result used in the process list.
// A zero timestamp means there is no interval reading for this identity.
func LatestCPUSample(pid int32, createdAt int64) (percent float64, sampledAt int64) {
	return defaultCPUSampler.latest(pid, createdAt)
}

func (sampler *processCPUSampler) latest(pid int32, createdAt int64) (float64, int64) {
	sampler.mu.Lock()
	defer sampler.mu.Unlock()
	sample := sampler.previous[pid]
	if !sample.valid || sample.createdAt != createdAt {
		return 0, 0
	}
	return sample.percent, sample.sampledAt.UnixMilli()
}

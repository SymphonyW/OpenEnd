package process

import (
	"math"
	"testing"
	"time"
)

func TestProcessCPUSamplerUsesIntervalAndNormalizesByLogicalCPUCount(t *testing.T) {
	sampler := newProcessCPUSampler(4)
	sampledAt := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)

	if percent := sampler.Percent(100, 1, 10, sampledAt); percent != 0 {
		t.Fatalf("first sample should not report a synthetic spike, got %.1f", percent)
	}

	percent := sampler.Percent(100, 1, 12, sampledAt.Add(time.Second))
	if percent != 50 {
		t.Fatalf("expected 50.0%% total-system CPU, got %.1f", percent)
	}
}

func TestProcessCPUSamplerClampsToTotalSystemCapacity(t *testing.T) {
	sampler := newProcessCPUSampler(2)
	sampledAt := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)

	_ = sampler.Percent(100, 1, 10, sampledAt)
	percent := sampler.Percent(100, 1, 20, sampledAt.Add(time.Second))

	if percent != 100 {
		t.Fatalf("expected CPU percent to be capped at 100.0, got %.1f", percent)
	}
}

func TestProcessCPUSamplerPrunesExitedProcesses(t *testing.T) {
	sampler := newProcessCPUSampler(4)
	sampledAt := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)

	_ = sampler.Percent(100, 1, 10, sampledAt)
	_ = sampler.Percent(200, 1, 20, sampledAt)
	sampler.Prune(map[int32]struct{}{200: {}})

	if _, ok := sampler.previous[100]; ok {
		t.Fatalf("expected pid 100 to be pruned")
	}
	if _, ok := sampler.previous[200]; !ok {
		t.Fatalf("expected pid 200 to remain cached")
	}
}

func TestNormalizeCPUPercentRejectsInvalidValues(t *testing.T) {
	if percent := normalizeCPUPercent(math.NaN(), 4); percent != 0 {
		t.Fatalf("expected NaN to normalize to 0, got %.1f", percent)
	}
	if percent := normalizeCPUPercent(math.Inf(1), 4); percent != 0 {
		t.Fatalf("expected infinity to normalize to 0, got %.1f", percent)
	}
}

func TestLatestCPUReadingUsesTheSameProcessAndInterval(t *testing.T) {
	sampler := newProcessCPUSampler(4)
	at := time.Unix(100, 0)
	sampler.Percent(100, 1, 10, at)
	if _, timestamp := sampler.latest(100, 1); timestamp != 0 {
		t.Fatal("first observation cannot be shown as an interval measurement")
	}
	want := sampler.Percent(100, 1, 12, at.Add(time.Second))
	percent, stamp := sampler.latest(100, 1)
	if percent != want || stamp != at.Add(time.Second).UnixMilli() {
		t.Fatalf("detail reading %v at %v, list %v", percent, stamp, want)
	}
	if _, stamp := sampler.latest(100, 2); stamp != 0 {
		t.Fatal("reused PID inherited the previous process sample")
	}
	sampler.Percent(100, 1, 12, at.Add(2*time.Second))
	if percent, stamp := sampler.latest(100, 1); percent != 0 || stamp == 0 {
		t.Fatalf("idle sample should be available: %v at %v", percent, stamp)
	}
}

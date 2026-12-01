package resource

import "testing"

func TestBuildGPUInfoReportsBusiestPhysicalEngine(t *testing.T) {
	info := buildGPUInfo(
		[]gpuEngineCounter{
			{Name: "pid_10_luid_0x0_0x1_phys_0_eng_0_engtype_3D", UtilizationPercentage: 25},
			{Name: "pid_20_luid_0x0_0x1_phys_0_eng_0_engtype_3D", UtilizationPercentage: 40},
			{Name: "pid_10_luid_0x0_0x1_phys_0_eng_1_engtype_Copy", UtilizationPercentage: 55},
			{Name: "pid_10_luid_0x0_0x2_phys_0_eng_0_engtype_3D", UtilizationPercentage: 45},
		},
		[]gpuMemoryCounter{
			{DedicatedUsage: 3 * 1024 * 1024 * 1024},
		},
		[]string{"NVIDIA GeForce RTX"},
		8*1024*1024*1024,
	)

	if info.GPUPercent != 65 {
		t.Fatalf("expected the busiest engine at 65 percent, got %.1f", info.GPUPercent)
	}
}

func TestBuildGPUInfoCalculatesVRAMUsage(t *testing.T) {
	info := buildGPUInfo(
		[]gpuEngineCounter{
			{UtilizationPercentage: 12},
		},
		[]gpuMemoryCounter{
			{DedicatedUsage: 2 * 1024 * 1024 * 1024},
			{DedicatedUsage: 1024 * 1024 * 1024},
		},
		[]string{"NVIDIA GeForce RTX", "NVIDIA GeForce RTX", ""},
		8*1024*1024*1024,
	)

	if info.GPUPercent != 12.0 {
		t.Fatalf("expected rounded GPU percent 12.0, got %.1f", info.GPUPercent)
	}
	if info.TotalVRAMBytes != 8*1024*1024*1024 {
		t.Fatalf("expected total VRAM to be retained, got %d", info.TotalVRAMBytes)
	}
	if info.UsedVRAMBytes != 3*1024*1024*1024 {
		t.Fatalf("expected used VRAM to be summed, got %d", info.UsedVRAMBytes)
	}
	if info.FreeVRAMBytes != 5*1024*1024*1024 {
		t.Fatalf("expected free VRAM to be calculated, got %d", info.FreeVRAMBytes)
	}
	if len(info.Names) != 1 || info.Names[0] != "NVIDIA GeForce RTX" {
		t.Fatalf("expected duplicate GPU names to be removed, got %v", info.Names)
	}
}

func TestBuildGPUInfoPreservesFractionalUsage(t *testing.T) {
	info := buildGPUInfo([]gpuEngineCounter{
		{Name: "pid_10_luid_0x0_0x1_phys_0_eng_0_engtype_3D", UtilizationPercentage: 0.8},
		{Name: "pid_20_luid_0x0_0x1_phys_0_eng_0_engtype_3D", UtilizationPercentage: 0.6},
	}, nil, nil, 0)
	if info.GPUPercent != 1.4 {
		t.Fatalf("expected fractional counter values, got %v", info.GPUPercent)
	}
}

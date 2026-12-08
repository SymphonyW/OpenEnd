package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"sync/atomic"

	"openend/internal/config"
	processdetail "openend/internal/detail"
	"openend/internal/network"
	portscanner "openend/internal/port"
	processscanner "openend/internal/process"
	"openend/internal/project"
	"openend/internal/tray"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	gopsprocess "github.com/shirou/gopsutil/v3/process"
)

// SystemResourceInfo is the resource snapshot returned to the frontend.
type SystemResourceInfo struct {
	Metrics              map[string]ResourceStatus `json:"metrics"`
	CPUPercent           float64                   `json:"cpuPercent"`
	CPUName              string                    `json:"cpuName"`
	CPUPhysicalCores     int                       `json:"cpuPhysicalCores"`
	CPULogicalProcessors int                       `json:"cpuLogicalProcessors"`
	CPUMaxMHz            float64                   `json:"cpuMaxMHz"`
	TotalMemoryBytes     uint64                    `json:"totalMemoryBytes"`
	UsedMemoryBytes      uint64                    `json:"usedMemoryBytes"`
	FreeMemoryBytes      uint64                    `json:"freeMemoryBytes"`
	GPUPercent           float64                   `json:"gpuPercent"`
	GPUNames             []string                  `json:"gpuNames"`
	TotalVRAMBytes       uint64                    `json:"totalVRAMBytes"`
	UsedVRAMBytes        uint64                    `json:"usedVRAMBytes"`
	FreeVRAMBytes        uint64                    `json:"freeVRAMBytes"`
	ProcessCount         int                       `json:"processCount"`
	ThreadCount          int                       `json:"threadCount"`
	PortCount            int                       `json:"portCount"`
	UptimeSeconds        uint64                    `json:"uptimeSeconds"`
}

// App struct
type App struct {
	systemTray       atomic.Pointer[tray.Tray]
	exitRequested    atomic.Bool
	trayOnce         sync.Once
	networkMonitor   *network.Monitor
	ctx              context.Context
	storeMu          sync.Mutex
	store            *config.Store
	storeClosed      bool
	processList      listSnapshot[processscanner.Info]
	portList         listSnapshot[portscanner.Info]
	projectMu        sync.Mutex
	projectOverrides map[project.Identity]string
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if _, err := a.configStore(); err != nil {
		log.Printf("open OpenEnd configuration: %v", err)
	}
	a.networkMonitor = network.New()
	a.networkMonitor.Start(ctx, a.resolveNetworkProcesses)
}

// AppName returns the desktop application name through the Wails binding.
func (a *App) AppName() string {
	return "OpenEnd"
}

// GetSystemResourceInfo returns a best-effort snapshot of local system usage.
func (a *App) GetSystemResourceInfo() SystemResourceInfo {
	return collectSystemResourceInfo(defaultSystemResourceCollectors())
}

func roundOneDecimal(value float64) float64 {
	return math.Round(value*10) / 10
}

type memoryResourceInfo struct {
	TotalBytes uint64
	UsedBytes  uint64
	FreeBytes  uint64
}

type cpuResourceInfo struct {
	Name              string
	PhysicalCores     int
	LogicalProcessors int
	MaxMHz            float64
}

type systemResourceCollectors struct {
	CPUPercent   func() (float64, ResourceStatus)
	CPUInfo      func() (cpuResourceInfo, ResourceStatus)
	Memory       func() (memoryResourceInfo, ResourceStatus)
	GPU          func() (gpuResourceReading, ResourceStatus)
	ProcessCount func() (int, ResourceStatus)
	ThreadCount  func() (int, ResourceStatus)
	PortCount    func() (int, ResourceStatus)
	Uptime       func() (uint64, ResourceStatus)
}

func defaultSystemResourceCollectors() systemResourceCollectors {
	return defaultAsyncSystemResourceCollectors
}

func collectSystemResourceInfo(collectors systemResourceCollectors) SystemResourceInfo {
	var cpuPercent float64
	var cpuInfo cpuResourceInfo
	var memoryInfo memoryResourceInfo
	var gpuReading gpuResourceReading
	var processCount int
	var threadCount int
	var portCount int
	var uptimeSeconds uint64
	var cpuStatus, cpuInfoStatus, memoryStatus, gpuStatus, processStatus, threadStatus, portStatus, uptimeStatus ResourceStatus
	var waitGroup sync.WaitGroup
	waitGroup.Add(8)

	go func() {
		defer waitGroup.Done()
		if collectors.CPUPercent != nil {
			cpuPercent, cpuStatus = collectors.CPUPercent()
		}
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.CPUInfo != nil {
			cpuInfo, cpuInfoStatus = collectors.CPUInfo()
		}
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.Memory == nil {
			return
		}
		memoryInfo, memoryStatus = collectors.Memory()
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.GPU == nil {
			return
		}
		gpuReading, gpuStatus = collectors.GPU()
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.ProcessCount != nil {
			processCount, processStatus = collectors.ProcessCount()
		}
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.ThreadCount != nil {
			threadCount, threadStatus = collectors.ThreadCount()
		}
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.PortCount != nil {
			portCount, portStatus = collectors.PortCount()
		}
	}()

	go func() {
		defer waitGroup.Done()
		if collectors.Uptime != nil {
			uptimeSeconds, uptimeStatus = collectors.Uptime()
		}
	}()

	waitGroup.Wait()
	statuses := map[string]ResourceStatus{"cpu": cpuStatus, "cpuInfo": cpuInfoStatus, "memory": memoryStatus, "gpu": gpuStatus, "vram": gpuStatus, "processes": processStatus, "threads": threadStatus, "ports": portStatus, "uptime": uptimeStatus}
	if gpuStatus.State == "ready" {
		statuses["gpu"] = gpuReading.GPU
		statuses["vram"] = gpuReading.VRAM
	}
	for key, status := range statuses {
		if status.State == "" {
			statuses[key] = ResourceStatus{State: "unavailable"}
		}
	}
	gpuInfo := gpuReading.Info

	return SystemResourceInfo{
		Metrics:              statuses,
		CPUPercent:           cpuPercent,
		CPUName:              cpuInfo.Name,
		CPUPhysicalCores:     cpuInfo.PhysicalCores,
		CPULogicalProcessors: cpuInfo.LogicalProcessors,
		CPUMaxMHz:            cpuInfo.MaxMHz,
		TotalMemoryBytes:     memoryInfo.TotalBytes,
		UsedMemoryBytes:      memoryInfo.UsedBytes,
		FreeMemoryBytes:      memoryInfo.FreeBytes,
		GPUPercent:           gpuInfo.GPUPercent,
		GPUNames:             nonNilStrings(gpuInfo.Names),
		TotalVRAMBytes:       gpuInfo.TotalVRAMBytes,
		UsedVRAMBytes:        gpuInfo.UsedVRAMBytes,
		FreeVRAMBytes:        gpuInfo.FreeVRAMBytes,
		ProcessCount:         processCount,
		ThreadCount:          threadCount,
		PortCount:            portCount,
		UptimeSeconds:        uptimeSeconds,
	}
}

func collectCPUPercent() (float64, error) {
	percentages, err := cpu.Percent(0, false)
	if err != nil || len(percentages) == 0 {
		return 0, fmt.Errorf("CPU collection unavailable: %v", err)
	}

	return roundOneDecimal(percentages[0]), nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}

func collectMemoryResourceInfo() (memoryResourceInfo, error) {
	memory, err := mem.VirtualMemory()
	if err != nil {
		return memoryResourceInfo{}, err
	}

	return memoryResourceInfo{
		TotalBytes: memory.Total,
		UsedBytes:  memory.Used,
		FreeBytes:  memory.Available,
	}, nil
}

func collectProcessCount() (int, error) {
	pids, err := gopsprocess.Pids()
	if err != nil {
		return 0, err
	}

	return len(pids), nil
}

func collectPortCount() (int, error) {
	return portscanner.Count(context.Background())
}

func collectUptimeSeconds() (uint64, error) {
	uptime, err := host.Uptime()
	if err != nil {
		return 0, err
	}

	return uptime, nil
}

// GetProcessList returns the current Windows process list for the frontend.
func (a *App) GetProcessList() ([]processscanner.Info, error) {
	return a.processList.get(a.scanProcesses)
}

func (a *App) scanProcesses() ([]processscanner.Info, error) {
	ctx := a.appContext()
	rules, err := a.loadProtectionRules(ctx)
	if err != nil {
		return nil, err
	}

	processes, err := processscanner.ListWithProtector(ctx, rules)
	if err != nil {
		return nil, err
	}

	return a.assignProjects(ctx, processes)
}

// GetProcessDetail returns a single process detail view with ports and recent logs.
func (a *App) GetProcessDetail(pid int, createdAt int64) (processdetail.ProcessDetail, error) {
	ctx := a.appContext()
	rules, err := a.loadProtectionRules(ctx)
	if err != nil {
		return processdetail.ProcessDetail{}, err
	}

	if pid <= 0 || int64(pid) > math.MaxInt32 {
		return processdetail.ProcessDetail{}, fmt.Errorf("invalid process ID %d", pid)
	}
	snapshot, err := processdetail.ReadProcessSnapshot(ctx, int32(pid), createdAt, rules)
	if err != nil {
		return processdetail.ProcessDetail{}, err
	}

	ports, portsError := a.processDetailPorts()
	logs, logsError := a.processDetailLogs(ctx, pid, snapshot.ProcessName)

	return processdetail.BuildProcessDetail(snapshot, ports, logs, portsError, logsError), nil
}

// GetPortList returns the current Windows TCP/UDP port occupancy list for the frontend.
func (a *App) GetPortList() ([]portscanner.Info, error) {
	return a.portList.get(a.scanPorts)
}

func (a *App) scanPorts() ([]portscanner.Info, error) {
	ctx := a.appContext()
	rules, err := a.loadProtectionRules(ctx)
	if err != nil {
		return nil, err
	}

	ports, err := portscanner.ListWithProtector(ctx, rules)
	if err != nil {
		return nil, err
	}

	return ports, nil
}

func (a *App) processDetailPorts() ([]portscanner.Info, string) {
	ports, err := a.GetPortList()
	if err != nil {
		return nil, "Unable to load occupied ports for this process: " + err.Error()
	}

	return ports, ""
}

func (a *App) processDetailLogs(ctx context.Context, pid int, processName string) ([]config.OperationLog, string) {
	store, err := a.configStore()
	if err != nil {
		return nil, "Unable to open operation log store: " + err.Error()
	}

	logs, err := store.GetRecentOperationLogsForProcess(ctx, pid, processName, processdetail.RecentLogLimit())
	if err != nil {
		return nil, "Unable to load recent operation logs: " + err.Error()
	}

	return logs, ""
}

// KillProcessByPID ends a non-protected process by PID and returns an operation result.
func (a *App) KillProcessByPID(pid int, createdAt int64) processscanner.OperationResult {
	ctx := a.appContext()
	rules, err := a.loadProtectionRules(ctx)
	if err != nil {
		result := processscanner.OperationResult{
			Success: false,
			Message: "Unable to load process protection rules before ending process: " + err.Error(),
			PID:     pid,
		}
		return a.recordOperationLog(ctx, "kill_process_by_pid", 0, result)
	}

	result := processscanner.KillConfirmedByPIDWithProtector(ctx, pid, createdAt, rules)
	if result.Success || result.Code == "identity_changed" || result.Code == "termination_pending" {
		a.invalidateProcessAndPortLists()
	}
	return a.recordOperationLog(ctx, "kill_process_by_pid", 0, result)
}

// KillProcessByPort resolves a port owner and ends the owning process if it is allowed.
func (a *App) KillProcessByPort(port int, protocol string, expectedPID int, createdAt int64) processscanner.OperationResult {
	ctx := a.appContext()
	rules, err := a.loadProtectionRules(ctx)
	if err != nil {
		result := processscanner.OperationResult{
			Success: false,
			Message: "Unable to load process protection rules before ending port occupancy: " + err.Error(),
		}
		return a.recordOperationLog(ctx, "kill_process_by_port", port, result)
	}

	result := portscanner.KillConfirmedProcessByPortWithProtector(ctx, port, protocol, expectedPID, createdAt, rules)
	if result.Success || result.Code == "identity_changed" || result.Code == "termination_pending" {
		a.invalidateProcessAndPortLists()
	}
	return a.recordOperationLog(ctx, "kill_process_by_port", port, result)
}

// GetProtectionSettings returns the built-in and user-managed protected process names.
func (a *App) GetProtectionSettings() (config.ProtectionSettings, error) {
	store, err := a.configStore()
	if err != nil {
		return config.ProtectionSettings{}, err
	}

	return store.GetProtectionSettings(a.appContext())
}

// AddCustomProtectedProcessName adds a user-managed protected process name.
func (a *App) AddCustomProtectedProcessName(name string) (config.ProtectionSettings, error) {
	store, err := a.configStore()
	if err != nil {
		return config.ProtectionSettings{}, err
	}

	settings, err := store.AddCustomProtectedProcessName(a.appContext(), name)
	if err == nil {
		a.invalidateProcessAndPortLists()
	}
	return settings, err
}

// DeleteCustomProtectedProcessName removes a user-managed protected process name.
func (a *App) DeleteCustomProtectedProcessName(name string) (config.ProtectionSettings, error) {
	store, err := a.configStore()
	if err != nil {
		return config.ProtectionSettings{}, err
	}

	settings, err := store.DeleteCustomProtectedProcessName(a.appContext(), name)
	if err == nil {
		a.invalidateProcessAndPortLists()
	}
	return settings, err
}

// GetCleanupRules returns built-in and user-managed cleanup matching rules.
func (a *App) GetCleanupRules() ([]config.CleanupRule, error) {
	store, err := a.configStore()
	if err != nil {
		return nil, err
	}

	return store.GetCleanupRules(a.appContext())
}

// AddCleanupRule adds a user-managed cleanup matching rule.
func (a *App) AddCleanupRule(input config.CleanupRuleInput) ([]config.CleanupRule, error) {
	store, err := a.configStore()
	if err != nil {
		return nil, err
	}

	return store.AddCleanupRule(a.appContext(), input)
}

// SetCleanupRuleEnabled enables or disables a cleanup matching rule.
func (a *App) SetCleanupRuleEnabled(id string, enabled bool) ([]config.CleanupRule, error) {
	store, err := a.configStore()
	if err != nil {
		return nil, err
	}

	return store.SetCleanupRuleEnabled(a.appContext(), id, enabled)
}

// DeleteCleanupRule removes a user-managed cleanup matching rule.
func (a *App) DeleteCleanupRule(id string) ([]config.CleanupRule, error) {
	store, err := a.configStore()
	if err != nil {
		return nil, err
	}

	return store.DeleteCleanupRule(a.appContext(), id)
}

// GetOperationLogs returns persisted process operation logs ordered newest first.
func (a *App) GetOperationLogs() ([]config.OperationLog, error) {
	store, err := a.configStore()
	if err != nil {
		return nil, err
	}

	return store.GetOperationLogs(a.appContext())
}

// GetRecentOperationLogsForResource returns bounded logs related to one detail target.
func (a *App) GetRecentOperationLogsForResource(pid int, processName string, ports []int) ([]config.OperationLog, error) {
	store, err := a.configStore()
	if err != nil {
		return nil, err
	}

	return store.GetRecentOperationLogsForResource(a.appContext(), pid, processName, ports, processdetail.RecentLogLimit())
}

func (a *App) appContext() context.Context {
	if a.ctx == nil {
		return context.Background()
	}

	return a.ctx
}

func (a *App) loadProtectionRules(ctx context.Context) (config.ProtectionRules, error) {
	store, err := a.configStore()
	if err != nil {
		return config.ProtectionRules{}, err
	}

	rules, err := store.LoadProtectionRules(ctx)
	if err != nil {
		return config.ProtectionRules{}, err
	}

	return rules, nil
}

func (a *App) recordOperationLog(ctx context.Context, action string, port int, result processscanner.OperationResult) processscanner.OperationResult {
	store, err := a.configStore()
	if err != nil {
		return appendOperationLogError(result, err)
	}

	logResult := "failure"
	if result.Success {
		logResult = "success"
	} else if result.Code == "termination_pending" {
		logResult = "pending"
	}

	err = store.AddOperationLog(ctx, config.OperationLogInput{
		Action:      action,
		PID:         result.PID,
		ProcessName: result.ProcessName,
		Port:        port,
		Result:      logResult,
		Message:     result.Message,
	})
	if err != nil {
		return appendOperationLogError(result, err)
	}

	return result
}

func appendOperationLogError(result processscanner.OperationResult, err error) processscanner.OperationResult {
	if err == nil {
		return result
	}

	baseMessage := strings.TrimSpace(result.Message)
	if result.Success || result.Code == "termination_pending" {
		result.Partial = true
	}
	logMessage := fmt.Sprintf("Operation log write failed: %v", err)
	if baseMessage == "" {
		result.Message = logMessage
		return result
	}

	result.Message = baseMessage + " " + logMessage
	return result
}

func (a *App) configStore() (*config.Store, error) {
	a.storeMu.Lock()
	defer a.storeMu.Unlock()
	if a.storeClosed {
		return nil, errors.New("OpenEnd configuration store is closed")
	}
	if a.store == nil {
		store, err := config.NewDefaultStore()
		if err != nil {
			return nil, err
		}
		a.store = store
	}
	return a.store, nil
}

func (a *App) closeConfigStore() {
	a.storeMu.Lock()
	a.storeClosed = true
	store := a.store
	a.store = nil
	a.storeMu.Unlock()
	if err := store.Close(); err != nil {
		log.Printf("close OpenEnd configuration: %v", err)
	}
}

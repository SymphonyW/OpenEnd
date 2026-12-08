//go:build windows

package process

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"openend/internal/config"

	gopsprocess "github.com/shirou/gopsutil/v3/process"
	"golang.org/x/sys/windows"
)

type processMetadata struct {
	createdAt  int64
	readAt     time.Time
	path, user string
}

var processScanMu sync.Mutex
var processMetadataByPID = make(map[int32]processMetadata)

// List scans Windows processes and returns a best-effort snapshot.
func List(ctx context.Context) ([]Info, error) {
	rules, err := config.LoadDefaultProtectionRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("load process protection rules: %w", err)
	}

	return ListWithProtector(ctx, rules)
}

// ListWithProtector scans Windows processes using the supplied protection rules.
func ListWithProtector(ctx context.Context, protector Protector) ([]Info, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("scan Windows processes: %w", err)
	}
	if protector == nil {
		protector = config.DefaultProtectionRules()
	}

	processScanMu.Lock()
	defer processScanMu.Unlock()

	pids, err := gopsprocess.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("scan Windows process ids: %w", err)
	}

	processes := make([]Info, 0, len(pids))
	entries := processEntries()
	seenPIDs := make(map[int32]struct{}, len(pids))
	for _, pid := range pids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		process, err := gopsprocess.NewProcessWithContext(ctx, pid)
		if err != nil {
			continue
		}

		entry := entries[pid]
		info := Info{PID: pid, ParentPID: int32(entry.ParentProcessID), Name: windows.UTF16ToString(entry.ExeFile[:])}
		info.CreatedAt, _ = process.CreateTimeWithContext(ctx)
		seenPIDs[pid] = struct{}{}

		metadata := readProcessMetadata(ctx, process, info.CreatedAt)
		info.Path, info.User = metadata.path, metadata.user
		if info.Path != "" {
			info.Name = filepath.Base(info.Path)
			info.IconDataURL = IconDataURLForPath(info.Path)
		}
		if memory, err := process.MemoryInfoWithContext(ctx); err == nil && memory != nil {
			info.MemoryBytes = memory.RSS
		}
		if commandLine, err := process.CmdlineWithContext(ctx); err == nil {
			info.CommandLine = strings.TrimSpace(commandLine)
		}
		if directory, err := process.CwdWithContext(ctx); err == nil && strings.TrimSpace(directory) != "" {
			info.WorkingDirectory = strings.TrimSpace(directory)
		} else if err != nil {
			info.WorkingDirectoryError = err.Error()
		} else {
			info.WorkingDirectoryError = "Working directory unavailable or access denied."
		}
		if cpuTimes, err := process.TimesWithContext(ctx); err == nil && cpuTimes != nil {
			info.CPUPercent = defaultCPUSampler.Percent(pid, info.CreatedAt, cpuTimes.Total(), time.Now())
		} else {
			info.CPUPercent, _ = LatestCPUSample(pid, info.CreatedAt)
		}

		info.IsProtected = IsCurrentProcess(int(pid)) || protector.IsProtectedName(info.Name)
		processes = append(processes, info)
	}
	defaultCPUSampler.Prune(seenPIDs)
	for pid := range processMetadataByPID {
		if _, ok := seenPIDs[pid]; !ok {
			delete(processMetadataByPID, pid)
		}
	}

	sort.Slice(processes, func(i, j int) bool {
		return processes[i].PID < processes[j].PID
	})

	if len(pids) > 0 && len(processes) == 0 {
		return nil, fmt.Errorf("scan Windows processes: found %d process ids but could not read process details", len(pids))
	}

	return processes, nil
}

// Read the process tree once rather than taking a new system snapshot per PID.
func processEntries() map[int32]windows.ProcessEntry32 {
	entries := make(map[int32]windows.ProcessEntry32)
	handle, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return entries
	}
	defer windows.CloseHandle(handle)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(handle, &entry); err == nil; err = windows.Process32Next(handle, &entry) {
		entries[int32(entry.ProcessID)] = entry
	}
	return entries
}

func readProcessMetadata(ctx context.Context, process *gopsprocess.Process, createdAt int64) processMetadata {
	metadata := processMetadataByPID[process.Pid]
	if createdAt > 0 && metadata.createdAt == createdAt && time.Since(metadata.readAt) < 30*time.Second {
		return metadata
	}
	metadata = processMetadata{createdAt: createdAt, readAt: time.Now()}
	path, _ := process.ExeWithContext(ctx)
	user, _ := process.UsernameWithContext(ctx)
	metadata.path, metadata.user = strings.TrimSpace(path), strings.TrimSpace(user)
	if createdAt > 0 {
		processMetadataByPID[process.Pid] = metadata
	} else {
		delete(processMetadataByPID, process.Pid)
	}
	return metadata
}

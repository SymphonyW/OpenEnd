package process

import (
	"context"
	"os"
	"path/filepath"

	"openend/internal/config"
)

// Protector checks whether a process name should be protected from termination.
type Protector interface {
	IsProtectedName(name string) bool
}

// IsProtectedName reports whether a process name is protected by current default or custom rules.
func IsProtectedName(name string) bool {
	rules, err := config.LoadDefaultProtectionRules(context.Background())
	if err != nil {
		return config.IsDefaultProtectedProcessName(name)
	}

	return rules.IsProtectedName(name)
}

func IsCurrentProcess(pid int) bool {
	return pid == os.Getpid()
}

func selfProtected(pid int) OperationResult {
	return OperationResult{PID: pid, ProcessName: filepath.Base(os.Args[0]), Code: "self_protected", Message: "OpenEnd cannot be ended from its own process manager. Use the tray menu to quit."}
}

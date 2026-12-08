//go:build windows

package process

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	gopsprocess "github.com/shirou/gopsutil/v3/process"
	"golang.org/x/sys/windows"
	"openend/internal/config"
)

func TestConfirmedKillChecksCreationTimeAndProtection(t *testing.T) {
	ctx := context.Background()
	// Only the child started here can be terminated by this test.
	cmd := exec.Command(os.Args[0], "-test.run=^TestConfirmedKillChild$")
	cmd.Env = append(os.Environ(), "OPENEND_KILL_TEST_CHILD=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	pid := cmd.Process.Pid
	process, err := gopsprocess.NewProcess(int32(pid))
	if err != nil {
		t.Fatal(err)
	}
	createdAt, err := process.CreateTime()
	if err != nil {
		t.Fatal(err)
	}
	rules := config.DefaultProtectionRules()
	result := KillConfirmedByPIDWithProtector(ctx, pid, createdAt+1, rules)
	if result.Success || result.Code != "identity_changed" {
		t.Fatalf("reused PID should be refused: %+v", result)
	}
	result = KillConfirmedByPIDWithProtector(ctx, pid, 0, rules)
	if result.Success || result.Code != "identity_changed" {
		t.Fatalf("unknown identity should be refused: %+v", result)
	}
	protected := config.NewProtectionRules([]string{filepath.Base(os.Args[0])})
	result = KillConfirmedByPIDWithProtector(ctx, pid, createdAt, protected)
	if result.Success {
		t.Fatal("protected process was terminated")
	}
	result = KillConfirmedByPIDWithProtector(ctx, pid, createdAt, rules)
	if !result.Success {
		t.Fatalf("confirmed child: %+v", result)
	}
	denied := confirmedFailure(OperationResult{PID: pid}, windows.ERROR_ACCESS_DENIED)
	if denied.Code != "permission_denied" || denied.Success {
		t.Fatalf("permission: %+v", denied)
	}
}

func TestConfirmedKillChild(t *testing.T) {
	if os.Getenv("OPENEND_KILL_TEST_CHILD") == "1" {
		time.Sleep(30 * time.Second)
	}
}

func TestConfirmedKillRefusesCurrentProcess(t *testing.T) {
	ctx := context.Background()
	result := KillConfirmedByPIDWithProtector(ctx, os.Getpid(), 0, config.DefaultProtectionRules())
	if result.Success || result.Code != "self_protected" || result.PID != os.Getpid() {
		t.Fatalf("current process should be protected: %+v", result)
	}
}

func TestTerminationOutcomeRequiresConfirmedExit(t *testing.T) {
	result := OperationResult{PID: 123, ProcessName: "child.exe"}
	for _, tc := range []struct {
		state   uint32
		success bool
		code    string
	}{
		{windows.WAIT_OBJECT_0, true, ""},
		{uint32(windows.WAIT_TIMEOUT), false, "termination_pending"},
	} {
		outcome := terminationOutcome(result, func(_ windows.Handle, wait uint32) (uint32, error) {
			if wait == 0 {
				t.Fatal("termination wait must allow time for the process to exit")
			}
			return tc.state, nil
		}, 0)
		if outcome.Success != tc.success || outcome.Code != tc.code {
			t.Fatalf("state %d: %+v", tc.state, outcome)
		}
	}
}

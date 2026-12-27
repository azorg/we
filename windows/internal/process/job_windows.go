// File: "job_windows.go"

// Package process manages process trees for the Windows shell tool.
package process

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel       = syscall.NewLazyDLL("kernel32.dll")
	createJob    = kernel.NewProc("CreateJobObjectW")
	setJobInfo   = kernel.NewProc("SetInformationJobObject")
	threadOwner  = kernel.NewProc("GetProcessIdOfThread")
	assignJob    = kernel.NewProc("AssignProcessToJobObject")
	terminateJob = kernel.NewProc("TerminateJobObject")
	threadFirst  = kernel.NewProc("Thread32First")
	threadNext   = kernel.NewProc("Thread32Next")
	openThread   = kernel.NewProc("OpenThread")
	resumeThread = kernel.NewProc("ResumeThread")
)

// resume starts the primary thread. os/exec closes the original thread handle,
// so look it up while the process is still suspended and cannot spawn children.
func resume(pid int) error {
	const threadSuspendResume, queryLimitedInfo = 0x0002, 0x0800
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(snapshot)
	var entry struct {
		Size, Usage, ID, Owner, BasePriority, DeltaPriority, Flags uint32
	}
	var threadID uint32
	for next := threadFirst; ; next = threadNext {
		entry.Size = uint32(unsafe.Sizeof(entry))
		ok, _, err := next.Call(uintptr(snapshot), uintptr(unsafe.Pointer(&entry)))
		if ok == 0 {
			if err == syscall.ERROR_NO_MORE_FILES && threadID != 0 {
				break
			}
			return fmt.Errorf("find suspended thread: %w", err)
		}
		if int(entry.Owner) != pid {
			continue
		}
		if threadID != 0 {
			return errors.New("ambiguous suspended process threads")
		}
		threadID = entry.ID
	}
	h, _, err := openThread.Call(threadSuspendResume|queryLimitedInfo, 0, uintptr(threadID))
	if h == 0 {
		return fmt.Errorf("open suspended thread: %w", err)
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	owner, _, _ := threadOwner.Call(h)
	if owner != uintptr(pid) {
		return errors.New("suspended thread owner changed")
	}
	count, _, err := resumeThread.Call(h)
	if uint32(count) == ^uint32(0) {
		return fmt.Errorf("resume process: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("unexpected suspend count: %d", count)
	}
	return nil
}

// extendedLimits mirrors JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
type extendedLimits struct {
	processTime, jobTime                                       int64
	flags                                                      uint32
	minWorkingSet, maxWorkingSet                               uintptr
	activeProcesses                                            uint32
	affinity                                                   uintptr
	priority, scheduling                                       uint32
	ioCounters                                                 [6]uint64
	processMemory, jobMemory, peakProcessMemory, peakJobMemory uintptr
}

// Run starts a context-bound command in a private job before any shell code runs.
func Run(cmd *exec.Cmd) error {
	job, _, err := createJob.Call(0, 0)
	if job == 0 {
		return fmt.Errorf("create shell job: %w", err)
	}
	defer syscall.CloseHandle(syscall.Handle(job))
	const jobExtendedLimitInformation = 9
	const killOnJobClose = 0x2000
	limits := extendedLimits{flags: killOnJobClose}
	if ok, _, err := setJobInfo.Call(job, jobExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); ok == 0 {
		return fmt.Errorf("set shell job lifetime: %w", err)
	}
	const createSuspended = 0x00000004
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createSuspended}
	var mu sync.Mutex
	var assigned bool
	cmd.Cancel = func() error {
		mu.Lock()
		defer mu.Unlock()
		if !assigned {
			return cmd.Process.Kill()
		}
		if ok, _, err := terminateJob.Call(job, 1); ok == 0 {
			return errors.Join(err, cmd.Process.Kill())
		}
		return nil
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	mu.Lock()
	var setupErr error
	handleErr := cmd.Process.WithHandle(func(h uintptr) {
		if ok, _, err := assignJob.Call(job, h); ok == 0 {
			setupErr = fmt.Errorf("assign shell job: %w", err)
			return
		}
		assigned = true
		setupErr = resume(cmd.Process.Pid)
	})
	mu.Unlock()
	if err := errors.Join(handleErr, setupErr); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}

// EOF: "job_windows.go"

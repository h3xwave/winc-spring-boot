package main

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	createJob    = kernel32.NewProc("CreateJobObjectW")
	setJobInfo   = kernel32.NewProc("SetInformationJobObject")
	assignJob    = kernel32.NewProc("AssignProcessToJobObject")
	terminateJob = kernel32.NewProc("TerminateJobObject")
	threadFirst  = kernel32.NewProc("Thread32First")
	threadNext   = kernel32.NewProc("Thread32Next")
	openThread   = kernel32.NewProc("OpenThread")
	threadOwner  = kernel32.NewProc("GetProcessIdOfThread")
	resumeThread = kernel32.NewProc("ResumeThread")
)

func managedRun(cmd *exec.Cmd) error {
	job, _, err := createJob.Call(0, 0)
	if job == 0 {
		return fmt.Errorf("create launcher job: %w", err)
	}
	defer syscall.CloseHandle(syscall.Handle(job))
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION is 144 bytes on Win64 and 112
	// bytes on Win32. Only LimitFlags is needed; all other limits stay zero.
	const extendedLimitInfo, killOnJobClose = 9, 0x2000
	var limits struct {
		userTime   [2]int64
		limitFlags uint32
		_          [60 + 8*unsafe.Sizeof(uintptr(0))]byte
	}
	limits.limitFlags = killOnJobClose
	if ok, _, err := setJobInfo.Call(job, extendedLimitInfo, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); ok == 0 {
		return fmt.Errorf("configure launcher job: %w", err)
	}

	// A fast wrapper must not spawn anything before entering the private job.
	const createSuspended = 0x4
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createSuspended}
	ready := make(chan struct{})
	if cmd.Cancel != nil {
		cmd.Cancel = func() error {
			<-ready
			if ok, _, err := terminateJob.Call(job, 1); ok == 0 {
				_ = cmd.Process.Kill()
				return fmt.Errorf("stop launcher job: %w", err)
			}
			return nil
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = startInJob(job, uint32(cmd.Process.Pid))
	close(ready)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("start command in launcher job: %w", err)
	}
	return cmd.Wait()
}

func startInJob(job uintptr, pid uint32) error {
	const processSetQuota = 0x0100
	process, err := syscall.OpenProcess(processSetQuota|syscall.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(process)
	if ok, _, err := assignJob.Call(job, uintptr(process)); ok == 0 {
		return err
	}

	// os/exec closes the initial thread handle. Recover just that suspended
	// thread and verify its owner after opening to guard against thread ID reuse.
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(snapshot)
	var entry struct {
		size, usage, tid, owner uint32
		_                       [3]uint32
	}
	for next := threadFirst; ; next = threadNext {
		entry.size = uint32(unsafe.Sizeof(entry))
		if ok, _, err := next.Call(uintptr(snapshot), uintptr(unsafe.Pointer(&entry))); ok == 0 {
			return err
		}
		if entry.owner == pid {
			break
		}
	}
	const threadSuspendResume, threadQueryLimited = 0x0002, 0x0800
	thread, _, err := openThread.Call(threadSuspendResume|threadQueryLimited, 0, uintptr(entry.tid))
	if thread == 0 {
		return err
	}
	defer syscall.CloseHandle(syscall.Handle(thread))
	if owner, _, _ := threadOwner.Call(thread); owner != uintptr(pid) {
		return errors.New("launcher thread changed owner")
	}
	if count, _, err := resumeThread.Call(thread); uint32(count) == ^uint32(0) {
		return err
	} else if count != 1 {
		return errors.New("unexpected launcher thread suspend count")
	}
	return nil
}

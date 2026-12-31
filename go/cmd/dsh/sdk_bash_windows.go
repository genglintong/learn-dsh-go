package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"dsh-lesson/harness"
	"golang.org/x/sys/windows"
)

// The pseudo console owns the server ends. The read and write pumps use
// separate handles, just like a Unix terminal with independent goroutines.
type sdkConsolePipes struct {
	input, output *os.File
	once          sync.Once
}

func (p *sdkConsolePipes) Read(buf []byte) (int, error)      { return p.output.Read(buf) }
func (p *sdkConsolePipes) WriteString(s string) (int, error) { return p.input.WriteString(s) }
func (p *sdkConsolePipes) Close() error {
	var err error
	p.once.Do(func() { err = errors.Join(p.input.Close(), p.output.Close()) })
	return err
}

type sdkBashHost struct {
	file    *sdkConsolePipes
	process *os.Process
	result  chan string
}

func consoleEnvironment(entries []string) []uint16 {
	entries = slices.Clone(entries)
	slices.SortFunc(entries, func(a, b string) int { return strings.Compare(strings.ToUpper(a), strings.ToUpper(b)) })
	return utf16.Encode([]rune(strings.Join(entries, "\x00") + "\x00\x00"))
}

func (t *sdkBashTerminal) start(cmd *exec.Cmd) error {
	if cmd.Err != nil {
		return cmd.Err
	}
	if t.config.rows > 32767 || t.config.cols > 32767 {
		return harness.Code("invalid_config")
	}
	input, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer input.Close()
	read, output, err := os.Pipe()
	if err != nil {
		_ = write.Close()
		return err
	}
	defer output.Close()
	t.file = &sdkConsolePipes{input: write, output: read}
	var console, job windows.Handle
	running := false
	defer func() {
		if running {
			return
		}
		if job != 0 {
			_ = windows.CloseHandle(job)
		}
		_ = t.file.Close()
		if console != 0 {
			windows.ClosePseudoConsole(console)
		}
	}()
	size := windows.Coord{X: int16(t.config.cols), Y: int16(t.config.rows)}
	if err = windows.CreatePseudoConsole(size, windows.Handle(input.Fd()), windows.Handle(output.Fd()), 0, &console); err != nil {
		return err
	}
	job, err = windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	// PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE takes the opaque HPCON value
	// itself in lpValue. It is not a pointer to the handle variable.
	handle := *(*unsafe.Pointer)(unsafe.Pointer(&console))
	if err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, handle, unsafe.Sizeof(console)); err != nil {
		return err
	}
	info := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(cmd.Dir)
	if err != nil {
		return err
	}
	env := consoleEnvironment(cmd.Env)
	var process windows.ProcessInformation
	// Suspend first to ensure even an immediately spawned child belongs to this job.
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_SUSPENDED)
	if err = windows.CreateProcess(app, line, nil, nil, false, flags, &env[0], dir, &info.StartupInfo, &process); err != nil {
		return err
	}
	defer windows.CloseHandle(process.Thread)
	defer windows.CloseHandle(process.Process)
	if err = windows.AssignProcessToJobObject(job, process.Process); err != nil {
		_ = windows.TerminateProcess(process.Process, 1)
		return err
	}
	t.process, err = os.FindProcess(int(process.ProcessId))
	if err != nil {
		return err
	}
	if _, err = windows.ResumeThread(process.Thread); err != nil {
		_ = t.process.Release()
		return err
	}
	t.result = make(chan string, 1)
	running = true
	go func() {
		state, _ := t.process.Wait()
		status := "[shell exited]"
		if state != nil {
			status = fmt.Sprintf("[shell exited: code %d]", state.ExitCode())
		}
		_ = windows.CloseHandle(job)
		// Closing ConPTY can flush trailing output. The reader must still be active.
		windows.ClosePseudoConsole(console)
		t.result <- status
	}()
	return nil
}

func (t *sdkBashTerminal) wait(_ *exec.Cmd) {
	t.status = <-t.result
	close(t.exited)
}

func (t *sdkBashTerminal) inspectForeground(handle func(int)) {
	// ConPTY does not have POSIX process groups. The caller also requires
	// the OSC marker and the exact controlled prompt tail.
	select {
	case <-t.exited:
		return
	default:
		handle(t.process.Pid)
	}
}

func (t *sdkBashTerminal) interruptForeground() bool {
	return t.enqueueWrite("\x03")
}

func (t *sdkBashTerminal) closeHost() error {
	select {
	case <-t.exited:
		return nil
	default:
	}
	_ = t.process.Kill()
	timer := time.NewTimer(t.disposeGrace)
	defer timer.Stop()
	select {
	case <-t.exited:
		return nil
	case <-timer.C:
		_ = t.file.Close()
		timer.Reset(t.disposeGrace)
		select {
		case <-t.exited:
			return nil
		case <-timer.C:
			return harness.Code("terminal_cleanup_failed")
		}
	}
}

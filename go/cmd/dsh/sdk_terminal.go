//go:build unix || windows

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"dsh-lesson/harness"
	"dsh-lesson/internal/pwsh"
	xterm "github.com/gitpod-io/xterm-go"
)

const sdkBashAvailable = true
const bashResetText = "The persistent bash shell was reset; the next bash call starts from the workspace with a fresh current directory and environment."
const bashClippedText = "<response clipped><NOTE>To save on context only part of this file has been shown to you. You should retry this tool after you have searched inside the file with `grep -n` in order to find the line numbers of what you are looking for.</NOTE>"
const bashLostPrefix = "<response clipped><NOTE>The beginning of this command output was dropped by the terminal scrollback limit. The following text is the earliest retained output.</NOTE>\n"
const bashPrompt = "dsh> "
const bashPromptMarker = "133;D;"
const bashPromptCommand = `printf "\033]133;D;%s\007" "$?"; PS1='dsh> '`
const bashReadLines = 1_000
const bashReadRetryDelay = 25 * time.Millisecond

var bashQuote = strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\r", `\r`, "\n", `\n`)

type sdkBash struct {
	mu       sync.Mutex
	terminal atomic.Pointer[sdkBashTerminal]
	opening  atomic.Bool
}

type sdkBashTerminal struct {
	stopTrackingOnce sync.Once
	stopTracking     chan struct{}
	sdkBashHost
	mu           sync.Mutex
	capture      *sdkBashCapture
	transcript   bashTranscript
	scrollback   bashOutputBuffer
	readBytes    int
	lastOutput   time.Time
	config       sdkBashTerminalConfig
	exited       chan struct{}
	status       string
	writeQueue   []string
	writeWake    chan struct{}
	writeDone    chan struct{}
	writeClosed  bool
	disposeGrace time.Duration
}

func openSDKBash(cwd string, config sdkBashTerminalConfig, mode string, roots []string) (*sdkBashTerminal, error) {
	path, args, err := sdkSandboxCommand(cwd, mode, roots, config.shellPath, config.shellArgs)
	if err != nil {
		return nil, err
	}
	command := exec.Command(path, args...)
	command.Dir = cwd
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "HISTFILE", "HISTSIZE", "HISTFILESIZE", "BASH_ENV", "ENV", "TERM", "PAGER", "GIT_PAGER", "BASH_SILENCE_DEPRECATION_WARNING", "PS1", "PROMPT_COMMAND":
			continue
		}
		if !sdkPrivateEnv(name) && !(strings.Contains(entry, "://") && strings.Contains(entry, "@")) {
			command.Env = append(command.Env, entry)
		}
	}
	terminalID, err := newBashNonce()
	if err != nil {
		return nil, err
	}
	command.Env = append(command.Env, "DSH_SESSION_ID="+config.owner, "DSH_PTY_SESSION_ID="+terminalID)
	if config.power {
		command.Env = pwsh.Environment(append(command.Env, "TERM=dumb", "DSH_SHELL=1"))
	} else {
		command.Env = append(command.Env, "TERM=dumb", "PAGER=cat", "GIT_PAGER=cat", "DSH_SHELL=1", "BASH_SILENCE_DEPRECATION_WARNING=1",
			"HISTFILE=/dev/null", "HISTSIZE=0", "PS1="+bashPrompt, "PROMPT_COMMAND="+bashPromptCommand)
	}
	terminal := &sdkBashTerminal{stopTracking: make(chan struct{}), exited: make(chan struct{}), readBytes: config.readBytes, config: config,
		writeWake: make(chan struct{}, 1), writeDone: make(chan struct{}),
		disposeGrace: time.Duration(config.disposeGraceMs) * time.Millisecond,

		transcript: bashTranscript{prompt: &bashPromptEvidence{}},
		scrollback: bashOutputBuffer{byteLimit: config.bytes, lineLimit: config.lines}}
	if err := terminal.start(command); err != nil {
		return nil, err
	}
	go terminal.write()
	go terminal.read(command, config.rows, config.cols)
	return terminal, nil
}

func (terminal *sdkBashTerminal) enqueueWrite(data string) bool {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	return terminal.enqueueWriteLocked(data)
}

func (terminal *sdkBashTerminal) beginSend(data string, capture *sdkBashCapture) bool {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	terminal.capture = capture
	if capture != nil {
		capture.send = &bashOutputBuffer{byteLimit: terminal.readBytes}
	}
	terminal.lastOutput = time.Now()
	// Empty polls continue the same command, whose prompt can arrive between polls.
	if data == "" {
		return true
	}
	terminal.transcript.prompt = &bashPromptEvidence{}
	return terminal.enqueueWriteLocked(data)
}

func (terminal *sdkBashTerminal) endSend() {
	terminal.mu.Lock()
	terminal.capture = nil
	terminal.transcript.prompt = nil
	terminal.mu.Unlock()
}

func (terminal *sdkBashTerminal) enqueueWriteLocked(data string) bool {
	if terminal.writeClosed {
		return false
	}
	terminal.writeQueue = append(terminal.writeQueue, data)
	select {
	case terminal.writeWake <- struct{}{}:
	default:
	}
	return true
}

func (terminal *sdkBashTerminal) write() {
	defer close(terminal.writeDone)
	for range terminal.writeWake {
		for {
			terminal.mu.Lock()
			if len(terminal.writeQueue) == 0 {
				terminal.mu.Unlock()
				break
			}
			data := terminal.writeQueue[0]
			terminal.writeQueue[0] = ""
			terminal.writeQueue = terminal.writeQueue[1:]
			if len(terminal.writeQueue) == 0 {
				terminal.writeQueue = nil
			}
			terminal.mu.Unlock()
			if _, err := terminal.file.WriteString(data); err != nil {
				_ = terminal.file.Close()
				_ = terminal.process.Kill()
				return
			}
		}
	}
}

func (terminal *sdkBashTerminal) read(command *exec.Cmd, rows, cols int) {
	emulator := xterm.New(xterm.WithRows(rows), xterm.WithCols(cols), xterm.WithScrollback(0))
	var replies strings.Builder
	emulator.OnData(func(data string) { replies.WriteString(data) })
	buffer := make([]byte, 8192+utf8.UTFMax-1)
	carry := 0
	for {
		n, err := terminal.file.Read(buffer[carry:])
		data := buffer[:carry+n]
		end := len(data)
		if err == nil {
			for index := max(0, end-utf8.UTFMax+1); index < end; index++ {
				if !utf8.FullRune(data[index:]) {
					end = index
					break
				}
			}
		}
		if end > 0 {
			data := data[:end]
			if !utf8.Valid(data) {
				data = []byte(string(bytes.Runes(data)))
			}
			// Queue emulator replies in input order without blocking output reads
			// when the foreground process leaves its input buffer full.
			_, _ = emulator.Write(data)
			if replies.Len() != 0 {
				terminal.enqueueWrite(replies.String())
				replies.Reset()
			}
			terminal.mu.Lock()
			text, marked := terminal.transcript.push(string(data))
			if text != "" || marked {
				terminal.lastOutput = time.Now()
			}
			terminal.scrollback.append(text)
			if terminal.capture != nil {
				terminal.capture.feed(text)
			}
			terminal.mu.Unlock()
		}
		if err != nil {
			break
		}
		carry = copy(buffer, data[end:])
	}
	emulator.Dispose()
	terminal.mu.Lock()
	terminal.writeClosed = true
	terminal.writeQueue = nil
	close(terminal.writeWake)
	terminal.mu.Unlock()
	_ = terminal.file.Close()
	<-terminal.writeDone
	terminal.wait(command)
}

type bashReadiness uint8

const (
	bashStdinRead bashReadiness = iota
	bashInferredIdle
	bashExited
	bashPending
)

func (readiness bashReadiness) acceptsInput() bool {
	return readiness == bashStdinRead || readiness == bashInferredIdle
}

// Before the first prompt the Unix line discipline maps CR to LF. PSReadLine
// interprets that LF as an edit, leaving the echoed prompt function unexecuted.
// Wait for the native prompt to send the bootstrap, not as proof it ran.
func (terminal *sdkBashTerminal) waitForPowerInput(ctx context.Context, deadline time.Time) bashReadiness {
	if !terminal.config.nativePrompt() {
		return bashStdinRead
	}
	poll := time.Duration(terminal.config.pollIntervalMs) * time.Millisecond
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return bashPending
		case <-timer.C:
			return bashPending
		case <-terminal.exited:
			return bashExited
		case <-ticker.C:
			terminal.mu.Lock()
			ready := bytes.HasSuffix(terminal.scrollback.data.Bytes(), []byte("> ")) && time.Since(terminal.lastOutput) >= poll
			terminal.mu.Unlock()
			if ready && terminal.lineEditing() {
				return bashStdinRead
			}
		}
	}
}

func terminalReadiness(owned, idle, requiresPrompt bool) bashReadiness {
	if owned {
		return bashStdinRead
	}
	if idle && !requiresPrompt {
		return bashInferredIdle
	}
	return bashPending
}

func (terminal *sdkBashTerminal) waitForPrompt(ctx context.Context, since, deadline time.Time, starting bool) bashReadiness {
	poll := time.Duration(terminal.config.pollIntervalMs) * time.Millisecond
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return bashPending
		case <-terminal.exited:
			return bashExited
		case <-timer.C:
			return bashPending
		case <-ticker.C:
		}
		terminal.mu.Lock()
		evidence := *terminal.transcript.prompt
		lastOutput := terminal.lastOutput
		hasOutput := terminal.scrollback.data.Len() != 0
		terminal.mu.Unlock()
		if starting && !hasOutput {
			continue
		}
		if since.After(lastOutput) {
			lastOutput = since
		}
		quiet := time.Since(lastOutput)
		fallback := terminal.config.idleSilenceMs
		owned := false
		if evidence.marked {
			if evidence.tail == len(bashPrompt) && quiet >= poll {
				terminal.inspectForeground(func(group int) { owned = group == terminal.process.Pid })
			}
			fallback += terminal.config.handoffGraceMs
			if evidence.tail >= 0 && evidence.tail < len(bashPrompt) {
				fallback += terminal.config.promptTailGraceMs
			}
		}
		idle := quiet >= time.Duration(fallback)*time.Millisecond
		if decision := terminalReadiness(owned, idle, starting && terminal.config.power); decision != bashPending {
			return decision
		}
	}
}

func (terminal *sdkBashTerminal) sendDeadline(toolDeadline time.Time) time.Time {
	limit := time.Now().Add(time.Duration(terminal.config.timeoutMs) * time.Millisecond)
	if toolDeadline.Before(limit) {
		return toolDeadline
	}
	return limit
}

func (terminal *sdkBashTerminal) commandOutput(capture *sdkBashCapture, readiness bashReadiness) (string, bool) {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	capture.settleSend(terminal.scrollback.truncated)
	if !capture.complete && readiness != bashStdinRead {
		return "", false
	}
	latest, scrollback := bashReadScrollback(terminal.scrollback.data.Bytes(), terminal.readBytes)
	if capture.complete && strings.Contains(latest, capture.end) {
		status := fmt.Sprintf("[Command finished with exit code %d]", capture.code)
		if capture.power {
			status = pwsh.Status(capture.code)
		}
		return capture.render(scrollback, true, status), true
	}
	if readiness == bashStdinRead {
		return capture.render(scrollback, false, ""), true
	}
	return "", false
}

func (terminal *sdkBashTerminal) partialOutput(capture *sdkBashCapture, status string) string {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	capture.settleSend(terminal.scrollback.truncated)
	_, scrollback := bashReadScrollback(terminal.scrollback.data.Bytes(), terminal.readBytes)
	return capture.render(scrollback, false, status)
}

func (terminal *sdkBashTerminal) close() error {
	terminal.stopTrackingOnce.Do(func() { close(terminal.stopTracking) })
	return terminal.closeHost()
}

func (terminal *sdkBashTerminal) needsReset() bool {
	select {
	case <-terminal.exited:
		return true
	case <-terminal.stopTracking:
		return true
	default:
		return false
	}
}

func (bash *sdkBash) reset() error {
	if terminal := bash.terminal.Load(); terminal != nil {
		if err := terminal.close(); err != nil {
			return err
		}
		bash.terminal.Store(nil)
	}
	return nil
}

// The session locks policy selection while marking the launch. The command
// path can then check terminal ownership without acquiring the Bash lock.
func (bash *sdkBash) beginOpening() {
	bash.opening.Store(true)
}

func (bash *sdkBash) hasActivity() bool {
	if bash.opening.Load() {
		return true
	}
	if terminal := bash.terminal.Load(); terminal != nil {
		select {
		case <-terminal.exited:
		default:
			return true
		}
	}
	return false
}

func (bash *sdkBash) close() error {
	bash.mu.Lock()
	defer bash.mu.Unlock()
	return bash.reset()
}

func newBashNonce() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}

func (bash *sdkBash) run(ctx context.Context, config sdkBashConfig, command string, roots []string, launch func() (string, string)) harness.ToolOutput {
	bash.mu.Lock()
	defer bash.mu.Unlock()
	if ctx.Err() != nil {
		return bashAborted()
	}
	if config.terminal.unavailable || config.backendType != config.terminal.backendType {
		return harness.ToolOutput{Text: fmt.Sprintf(`Error: no PTY backend registered for "%s"`, config.backendType), Code: "NO_BACKEND", ErrorName: "TerminalError"}
	}
	reset, timeoutCode, timeoutStatus := bashResetText, "PERSISTENT_BASH_TIMEOUT", "[Command timed out or OOM]"
	if config.power {
		reset, timeoutCode, timeoutStatus = pwsh.Reset, "PERSISTENT_PWSH_TIMEOUT", ""
	}
	deadline := time.Now().Add(time.Duration(config.timeoutMs) * time.Millisecond)
	if terminal := bash.terminal.Load(); terminal != nil && terminal.needsReset() {
		if err := bash.reset(); err != nil {
			return bashCleanupFailed(false)
		}
	}
	if bash.terminal.Load() == nil {
		cwd, mode := launch()
		terminal, err := openSDKBash(cwd, config.terminal, mode, roots)
		bash.terminal.Store(terminal)
		bash.opening.Store(false)
		if err != nil {
			if rejected, ok := err.(*sdkSandboxError); ok {
				return harness.ToolOutput{Text: "Error: " + rejected.message, Code: harness.Code(rejected.code), ErrorName: rejected.name, OmitErrorReason: true}
			}
			return bashFailed()
		}
		startup := bashPending
		initialized := false
		if config.power {
			// A typed prompt function is echoed before pwsh has installed it.
			// Only the actual control sequence proves that the shell is ready.
			bootDeadline := terminal.sendDeadline(deadline)
			startup = terminal.waitForPowerInput(ctx, bootDeadline)
			if startup == bashStdinRead && terminal.beginSend(pwsh.Preamble+pwsh.PrivateHistory+pwsh.Prompt+"\r", nil) {
				startup = terminal.waitForPrompt(ctx, time.Time{}, bootDeadline, true)
				initialized = startup == bashStdinRead
			}
			terminal.endSend()
		} else {
			startup = terminal.waitForPrompt(ctx, time.Time{}, terminal.sendDeadline(deadline), true)
			if startup.acceptsInput() && ctx.Err() == nil && time.Now().Before(deadline) {
				if terminal.beginSend("stty -echo; set +H\n", nil) {
					initialized = terminal.waitForPrompt(ctx, time.Time{}, terminal.sendDeadline(deadline), false).acceptsInput()
				}
				terminal.endSend()
			}
		}
		if !initialized || ctx.Err() != nil || !time.Now().Before(deadline) {
			if err := bash.reset(); err != nil {
				return bashCleanupFailed(true)
			}
			switch {
			case ctx.Err() != nil:
				return bashAborted()
			case !time.Now().Before(deadline):
				return harness.ToolOutput{Text: fmt.Sprintf("Error: %s after %dms", timeoutCode, config.timeoutMs), IsError: true}
			case startup.acceptsInput():
				return harness.ToolOutput{Text: "Error: persistent bash shell did not accept initialization", Code: "INIT_REJECTED", ErrorName: "TerminalError"}
			case startup == bashExited:
				return harness.ToolOutput{Text: "Error: PTY shell exited during startup", Code: "STARTUP_EXITED", ErrorName: "TerminalError"}
			default:
				return harness.ToolOutput{Text: "Error: PTY shell did not reach readiness before startup timeout", Code: "STARTUP_TIMEOUT", ErrorName: "TerminalError"}
			}
		}
	}
	terminal := bash.terminal.Load()
	nonce, err := newBashNonce()
	if err != nil {
		return bashFailed()
	}
	commandCapture := &sdkBashCapture{start: "__DSH_PERSISTENT_BASH_START_" + nonce + "__", end: "__DSH_PERSISTENT_BASH_END_" + nonce + ":",
		outputLimit: config.outputChars}
	defer terminal.endSend()
	// Keep emitted delimiters out of the typed line, which the terminal can echo during startup.
	line := "printf '%s%s\\n' '__DSH_PERSISTENT_BASH_START_' '" + nonce + "__'; eval -- $'" + bashQuote.Replace(command) + "'; printf '%s%s%d\\n' '__DSH_PERSISTENT_BASH_END_' '" + nonce + ":' \"$?\"\n"
	if config.power {
		commandCapture.power = true
		commandCapture.start, commandCapture.end = pwsh.Markers(nonce)
		commandCapture.wrapper = pwsh.Wrap(command, commandCapture.start, commandCapture.end)
		line = commandCapture.wrapper + "\r"
	}
	if !terminal.beginSend(line, commandCapture) {
		if err := bash.reset(); err != nil {
			return bashCleanupFailed(false)
		}
		return bashFailed()
	}
	for ctx.Err() == nil && time.Now().Before(deadline) {
		readiness := terminal.waitForPrompt(ctx, time.Time{}, terminal.sendDeadline(deadline), false)
		if ctx.Err() != nil || !time.Now().Before(deadline) {
			break
		}
		if text, ready := terminal.commandOutput(commandCapture, readiness); ready {
			return harness.ToolOutput{Text: text}
		}
		if readiness == bashExited {
			result := terminal.partialOutput(commandCapture, terminal.status) + "\n" + reset
			if err := bash.reset(); err != nil {
				return bashCleanupFailed(false)
			}
			return harness.ToolOutput{Text: result}
		}
		// A quiet or expired send without a footer is followed by an empty send.
		retry := time.NewTimer(min(bashReadRetryDelay, time.Until(deadline)))
		select {
		case <-retry.C:
		case <-ctx.Done():
			retry.Stop()
		case <-terminal.exited:
			retry.Stop()
			continue
		}
		if ctx.Err() == nil && time.Now().Before(deadline) {
			terminal.beginSend("", commandCapture)
		}
	}
	if terminal.interruptForeground() {
		interrupted := time.Now()
		limit := interrupted.Add(time.Duration(config.terminal.timeoutMs) * time.Millisecond)
		drain := ctx
		if ctx.Err() != nil {
			drain = context.WithoutCancel(ctx)
		}
		terminal.waitForPrompt(drain, interrupted, limit, false)
	}
	if ctx.Err() != nil {
		_ = bash.reset()
		return bashAborted()
	}
	partial := terminal.partialOutput(commandCapture, timeoutStatus)
	if err := bash.reset(); err != nil {
		return bashCleanupFailed(false)
	}
	if ctx.Err() != nil {
		return bashAborted()
	}
	return harness.ToolOutput{Text: fmt.Sprintf("Your command timed out after %d seconds or experienced an OOM error. Below is partial output:\n%s\n%s",
		(config.timeoutMs+500)/1000, partial, reset)}
}

func bashAborted() harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
}

func bashFailed() harness.ToolOutput {
	return harness.ToolOutput{Text: "tool_execution_failed", Code: "tool_execution_failed"}
}

func bashCleanupFailed(startup bool) harness.ToolOutput {
	if startup {
		return harness.ToolOutput{Text: "Error: PTY backend startup and cleanup both failed", Code: "CLEANUP_FAILED", ErrorName: "TerminalBackendCleanupError"}
	}
	return harness.ToolOutput{Text: "Error: terminal cleanup failed", Code: "CLEANUP_FAILED", ErrorName: "TerminalError"}
}

type sdkBashCapture struct {
	power             bool
	wrapper           string
	start, end        string
	pending           string
	send              *bashOutputBuffer
	fallback          strings.Builder
	fallbackTruncated bool
	started, complete bool
	code              int
	outputLimit       int
}

func (capture *sdkBashCapture) feed(text string) {
	if capture.send != nil {
		capture.send.append(text)
	}
	if capture.complete {
		return
	}
	capture.pending += text
	if !capture.started {
		if at := strings.Index(capture.pending, capture.start); at >= 0 {
			capture.started = true
			capture.pending = capture.pending[at:]
		} else {
			capture.pending = capture.pending[max(0, len(capture.pending)-len(capture.start)):]
			return
		}
	}
	if capture.power {
		capture.code, capture.complete = pwsh.Footer(capture.pending, capture.end)
		capture.pending = capture.pending[max(0, len(capture.pending)-len(capture.end)-32):]
		return
	}
	if at := strings.Index(capture.pending, capture.end); at >= 0 {
		capture.pending = capture.pending[at:]
		if status, _, found := strings.Cut(capture.pending[len(capture.end):], "\n"); found {
			code, err := strconv.Atoi(status)
			if err != nil {
				return
			}
			capture.code, capture.complete = code, true
			capture.pending = ""
		}
		return
	}
	capture.pending = capture.pending[max(0, len(capture.pending)-len(capture.end)):]
}

func (capture *sdkBashCapture) settleSend(scrollbackTruncated bool) {
	if capture.send == nil {
		return
	}
	// A send without new output replaces the fallback with its empty viewport.
	if capture.send.data.Len() == 0 {
		capture.fallback.Reset()
	} else {
		capture.fallback.Write(capture.send.data.Bytes())
	}
	capture.fallbackTruncated = capture.fallbackTruncated || capture.send.truncated || scrollbackTruncated
	capture.send = nil
}

func (capture *sdkBashCapture) render(scrollback string, finished bool, status string) string {
	if finished {
		scrollback = scrollback[:strings.LastIndex(scrollback, capture.end)]
	}
	start := strings.LastIndex(scrollback, capture.start)
	incomplete := start < 0
	useFallback := incomplete && !finished
	if useFallback {
		scrollback = capture.fallback.String()
		start = strings.LastIndex(scrollback, capture.start)
		incomplete = capture.fallbackTruncated || start < 0
	}
	if start >= 0 {
		scrollback = scrollback[start+len(capture.start):]
	}
	if useFallback {
		if end := strings.LastIndex(scrollback, capture.end); end >= 0 {
			scrollback = scrollback[:end]
		}
	}
	text := strings.TrimRight(strings.TrimPrefix(scrollback, "\n"), "\n")
	if capture.power {
		if finished || useFallback {
			scrollback = strings.ReplaceAll(scrollback, capture.wrapper, "")
		}
		text = strings.TrimSuffix(strings.TrimPrefix(scrollback, "\n"), "\n")
	}
	return renderTerminalResult(text, status, capture.outputLimit, incomplete, capture.power)
}

func renderTerminalResult(text, status string, limit int, incomplete, power bool) string {
	clipped := incomplete
	prefix := ""
	if incomplete && text != "" {
		prefix = bashLostPrefix
	}
	units := 0
	for position, r := range text {
		units++
		if r > 0xffff {
			units++
		}
		if units > limit {
			text = text[:position]
			clipped = true
			break
		}
	}
	text = prefix + text
	if clipped {
		if power {
			text += pwsh.Clipped
		} else {
			text += bashClippedText
		}
	}
	if text == "" {
		return status
	}
	if status == "" {
		return text
	}
	return text + "\n" + status
}

type bashOutputBuffer struct {
	data                 bytes.Buffer
	newlines             int
	byteLimit, lineLimit int
	truncated            bool
}

func (buffer *bashOutputBuffer) append(text string) {
	buffer.data.WriteString(text)
	if buffer.lineLimit > 0 {
		buffer.newlines += strings.Count(text, "\n")
		for buffer.newlines >= buffer.lineLimit {
			buffer.data.Next(bytes.IndexByte(buffer.data.Bytes(), '\n') + 1)
			buffer.newlines--
			buffer.truncated = true
		}
	}
	retained := bashUTF8Tail(buffer.data.Bytes(), buffer.byteLimit)
	dropped := buffer.data.Next(buffer.data.Len() - len(retained))
	buffer.truncated = buffer.truncated || len(dropped) != 0
	if buffer.lineLimit > 0 {
		buffer.newlines -= bytes.Count(dropped, []byte{'\n'})
	}
}

func bashUTF8Tail(text []byte, limit int) []byte {
	start := max(0, len(text)-limit)
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}

func bashReadScrollback(data []byte, readBytes int) (latest, all string) {
	var pages []string
	for end := len(data); end > 0; {
		separator := end
		for line := 0; line < bashReadLines && separator >= 0; line++ {
			separator = bytes.LastIndexByte(data[:separator], '\n')
		}
		page := bashUTF8Tail(data[separator+1:end], readBytes)
		if len(page) == 0 {
			break
		}
		pages = append(pages, string(page))
		// A partial line at the page boundary still counts as a returned line.
		end = bytes.LastIndexByte(data[:end-len(page)], '\n')
	}
	if len(pages) != 0 {
		latest = pages[0]
	}
	slices.Reverse(pages)
	return latest, strings.Join(pages, "\n")
}

type bashEscapeState uint8

const (
	bashText bashEscapeState = iota
	bashEscape
	bashCSI
	bashOSC
	bashOSCEscape
)

type bashPromptEvidence struct {
	marked bool
	tail   int
}

// bashTranscript keeps partial control sequences, CRLF and prompt evidence across reads.
type bashTranscript struct {
	state     bashEscapeState
	carriage  bool
	oscPrefix int
	prompt    *bashPromptEvidence
}

func (transcript *bashTranscript) push(chunk string) (string, bool) {
	var text strings.Builder
	marked := false
	for index := 0; index < len(chunk); index++ {
		value := chunk[index]
		switch transcript.state {
		case bashEscape:
			switch value {
			case '[':
				transcript.state = bashCSI
			case ']':
				transcript.state = bashOSC
				transcript.oscPrefix = 0
			default:
				transcript.state = bashText
			}
		case bashCSI:
			if value >= '@' && value <= '~' {
				transcript.state = bashText
			}
		case bashOSC, bashOSCEscape:
			switch {
			case value == '\a' || (transcript.state == bashOSCEscape && value == '\\'):
				transcript.state = bashText
				if transcript.oscPrefix == len(bashPromptMarker) {
					marked = true
					if prompt := transcript.prompt; prompt != nil {
						prompt.marked, prompt.tail = true, 0
					}
				}
			case value == '\x1b':
				transcript.state = bashOSCEscape
			default:
				transcript.state = bashOSC
				if transcript.oscPrefix >= 0 && transcript.oscPrefix < len(bashPromptMarker) {
					if value == bashPromptMarker[transcript.oscPrefix] {
						transcript.oscPrefix++
					} else {
						transcript.oscPrefix = -1
					}
				}
			}
		case bashText:
			if value == '\x1b' {
				transcript.state = bashEscape
				continue
			}
			if prompt := transcript.prompt; prompt != nil && prompt.marked && prompt.tail >= 0 && value != '\a' {
				if prompt.tail < len(bashPrompt) && value == bashPrompt[prompt.tail] {
					prompt.tail++
				} else {
					prompt.tail = -1
				}
			}
			if transcript.carriage {
				text.WriteByte('\n')
				transcript.carriage = false
				if value == '\n' {
					continue
				}
			}
			if value == '\r' {
				transcript.carriage = true
			} else if value != '\a' {
				text.WriteByte(value)
			}
		}
	}
	return text.String(), marked
}

package labplasmids

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
)

// viewerBinaryName is the executable name of the external PlasmidViewer_3
// application (built from its own repository with `go build ./cmd/plasmidviewer`).
const viewerBinaryName = "plasmidviewer"

// viewerBinaryFileName is the file name to look for: Windows executables
// carry the .exe extension, and both the sibling lookup and exec.LookPath
// need it spelled out (on Windows LookPath only matches names whose
// extension is listed in PATHEXT).
func viewerBinaryFileName() string {
	if runtime.GOOS == "windows" {
		return viewerBinaryName + ".exe"
	}
	return viewerBinaryName
}

// viewerEnvVar optionally points at an explicit plasmidviewer executable.
const viewerEnvVar = "LAB_PLASMIDS_VIEWER"

// errViewerAlreadyRunning is reported when a viewer session is still open, so
// the UI can show a friendly notice instead of a second window.
var errViewerAlreadyRunning = errors.New("the DNA viewer is already open; close its window first")

// viewerProc is the waitable part of a started viewer process (*exec.Cmd).
type viewerProc interface{ Wait() error }

// dnaViewer launches the external DNA viewer as a separate process, at most
// one session at a time. The viewer path is never read from the database; it
// comes only from the LAB_PLASMIDS_VIEWER environment variable, the directory
// next to this executable, or PATH. The process is waited on in a detached
// goroutine because the viewer window may outlive the Fyne window: joining it
// during app shutdown would hang exit, and the goroutine dies with the process
// otherwise. The exit callback (which requests focus and reports a nonzero
// viewer exit) is posted through backgroundTasks, which is a no-op once
// shutdown has begun.
type dnaViewer struct {
	tasks     *backgroundTasks
	onExit    func(error)
	envLookup func(string) string
	selfExe   func() string
	lookPath  func(string) (string, error)
	start     func(args []string) (viewerProc, error)

	mu      sync.Mutex
	running bool
}

func newDNAViewer(w fyne.Window, tasks *backgroundTasks) *dnaViewer {
	return &dnaViewer{
		tasks: tasks,
		onExit: func(err error) {
			w.RequestFocus()
			if err != nil {
				errDlg(w, err)
			}
		},
		envLookup: os.Getenv,
		selfExe:   osExecutablePath,
		lookPath:  exec.LookPath,
		start:     startViewerProcess,
	}
}

func osExecutablePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}

func startViewerProcess(args []string) (viewerProc, error) {
	cmd := exec.Command(args[0], args[1:]...)
	stderr := &cappedBuffer{limit: viewerStderrLimit}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &viewerProcess{cmd: cmd, stderr: stderr}, nil
}

// viewerProcess pairs a started viewer with its captured stderr so Wait can
// report what the viewer printed when it fails.
type viewerProcess struct {
	cmd    *exec.Cmd
	stderr *cappedBuffer
}

// Wait returns nil on a clean exit, or the exit error enriched with a short
// bounded excerpt of the viewer's stderr (contents are shown to the user in
// the error dialog only; they are never logged or stored).
func (p *viewerProcess) Wait() error {
	err := p.cmd.Wait()
	if err == nil {
		return nil
	}
	excerpt := strings.TrimSpace(p.stderr.String())
	if runes := []rune(excerpt); len(runes) > viewerStderrExcerpt {
		excerpt = string(runes[:viewerStderrExcerpt]) + "…"
	}
	if excerpt == "" {
		return fmt.Errorf("DNA viewer exited: %w", err)
	}
	return fmt.Errorf("DNA viewer exited: %w; stderr: %s", err, excerpt)
}

// viewerStderrLimit bounds how much viewer stderr is kept in memory; the
// excerpt length bounds what is shown to the user.
const (
	viewerStderrLimit   = 2048
	viewerStderrExcerpt = 400
)

// cappedBuffer collects at most limit bytes; overflow is discarded so a
// chatty viewer cannot grow memory without bound. The exec package copies
// into it from a private goroutine and finishes that goroutine before Wait
// returns, so reading after Wait needs no locking.
type cappedBuffer struct {
	buf   []byte
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	room := b.limit - len(b.buf)
	if room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		b.buf = append(b.buf, p...)
	}
	// Report the full length so exec's copy loop does not see a short write.
	return n, nil
}

func (b *cappedBuffer) String() string { return string(b.buf) }

// open resolves the viewer executable and launches it with filePath. It never
// uses a shell and never consults the database for the executable or the file
// path. A failed start leaves no running session behind.
func (v *dnaViewer) open(filePath string) error {
	binary, err := resolveViewerBinary(v.envLookup(viewerEnvVar), v.selfExe(), v.lookPath)
	if err != nil {
		return err
	}
	v.mu.Lock()
	if v.running {
		v.mu.Unlock()
		return errViewerAlreadyRunning
	}
	v.running = true
	proc, err := v.start([]string{binary, "-file", filePath})
	if err != nil {
		v.running = false
		v.mu.Unlock()
		return fmt.Errorf("start DNA viewer: %w", err)
	}
	v.mu.Unlock()
	go func() {
		waitErr := proc.Wait()
		v.mu.Lock()
		v.running = false
		v.mu.Unlock()
		if v.tasks != nil {
			v.tasks.post(func() { v.onExit(waitErr) })
		}
	}()
	return nil
}

// busy reports whether a viewer session is currently running.
func (v *dnaViewer) busy() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.running
}

// resolveViewerBinary finds the viewer executable: the explicit
// LAB_PLASMIDS_VIEWER path first, then a binary next to the application
// (viewerBinaryFileName: plasmidviewer.exe on Windows), then PATH. The
// working directory is deliberately never searched: a binary planted there
// would be an executable hijacking vector. Each candidate must be an
// existing regular file this platform can execute.
func resolveViewerBinary(envValue, selfExecutable string, lookPath func(string) (string, error)) (string, error) {
	if p := strings.TrimSpace(envValue); p != "" {
		if isViewerExecutable(p) {
			return p, nil
		}
		return "", fmt.Errorf("%s points to %q, which is not an executable file", viewerEnvVar, p)
	}
	if selfExecutable != "" {
		if candidate := filepath.Join(filepath.Dir(selfExecutable), viewerBinaryFileName()); isViewerExecutable(candidate) {
			return candidate, nil
		}
	}
	if p, err := lookPath(viewerBinaryFileName()); err == nil && p != "" {
		return p, nil
	}
	return "", fmt.Errorf("DNA viewer (%s) not found: build PlasmidViewer_3 with `go build ./cmd/plasmidviewer`, put the binary next to this app or on PATH, or set %s to its full path", viewerBinaryFileName(), viewerEnvVar)
}

func isViewerExecutable(p string) bool {
	st, err := os.Stat(p)
	if err != nil {
		return false
	}
	if !st.Mode().IsRegular() {
		return false
	}
	// Windows file modes carry no execute bits: every regular file reports
	// the same permissions, so executability there is decided by the program
	// loader at process start, not by the mode. Any regular file qualifies;
	// a wrong target fails the launch with a clear error instead.
	if runtime.GOOS == "windows" {
		return true
	}
	return st.Mode().Perm()&0o111 != 0
}

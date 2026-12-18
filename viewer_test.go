package labplasmids

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	plasmids "lab-plasmids/internal/plasmids"
)

// fakeViewerScript writes a minimal executable that records its argv and
// lingers briefly, standing in for the real plasmidviewer binary.
func fakeViewerScript(t *testing.T, argvFile string, linger time.Duration) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "plasmidviewer")
	body := "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > '" + argvFile + "'\nsleep " + fmt.Sprintf("%.3f", linger.Seconds()) + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake viewer script: %v", err)
	}
	return script
}

func TestResolveViewerBinaryPrefersEnvPath(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, "custom-viewer")
	if err := os.WriteFile(envPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := resolveViewerBinary(envPath, filepath.Join(dir, "app", "lab-plasmids"), func(string) (string, error) {
		t.Fatal("PATH lookup must not run when LAB_PLASMIDS_VIEWER is set")
		return "", errors.New("not found")
	})
	if err != nil {
		t.Fatalf("resolveViewerBinary() error = %v", err)
	}
	if got != envPath {
		t.Fatalf("resolveViewerBinary() = %q, want %q", got, envPath)
	}
}

func TestResolveViewerBinaryEnvMustBeExecutable(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "viewer.txt")
	if err := os.WriteFile(plain, []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := resolveViewerBinary(plain, "", func(string) (string, error) { return "", errors.New("not found") })
	if err == nil || !strings.Contains(err.Error(), viewerEnvVar) {
		t.Fatalf("resolveViewerBinary() error = %v, want %s complaint", err, viewerEnvVar)
	}
	_, err = resolveViewerBinary("/definitely/missing/viewer", "", func(string) (string, error) { return "", errors.New("not found") })
	if err == nil {
		t.Fatal("missing env path accepted")
	}
}

func TestResolveViewerBinarySiblingBeforePATH(t *testing.T) {
	appDir := t.TempDir()
	sibling := filepath.Join(appDir, viewerBinaryName)
	if err := os.WriteFile(sibling, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := resolveViewerBinary("", filepath.Join(appDir, "lab-plasmids"), func(string) (string, error) {
		t.Fatal("PATH lookup must not run when the sibling binary exists")
		return "", errors.New("not found")
	})
	if err != nil {
		t.Fatalf("resolveViewerBinary() error = %v", err)
	}
	if got != sibling {
		t.Fatalf("resolveViewerBinary() = %q, want %q", got, sibling)
	}

	// Without the sibling, PATH is consulted.
	other := filepath.Join(t.TempDir(), "plasmidviewer")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = resolveViewerBinary("", filepath.Join(t.TempDir(), "lab-plasmids"), func(string) (string, error) {
		return other, nil
	})
	if err != nil {
		t.Fatalf("resolveViewerBinary() error = %v", err)
	}
	if got != other {
		t.Fatalf("resolveViewerBinary() = %q, want %q", got, other)
	}
}

func TestResolveViewerBinaryNotFound(t *testing.T) {
	_, err := resolveViewerBinary("", "", func(string) (string, error) { return "", errors.New("not found") })
	if err == nil || !strings.Contains(err.Error(), viewerEnvVar) {
		t.Fatalf("resolveViewerBinary() error = %v, want setup hint mentioning %s", err, viewerEnvVar)
	}
}

func TestDNAViewerOpenPassesArgvAndBlocksDuplicates(t *testing.T) {
	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	script := fakeViewerScript(t, argvFile, 300*time.Millisecond)
	target := "/tmp/some opaque.gb"

	tasks := newBackgroundTasks()
	t.Cleanup(tasks.stopUI)
	var exited int
	var exitErr error
	exitCalled := false
	v := &dnaViewer{
		tasks: tasks,
		onExit: func(err error) {
			exited++
			exitCalled = true
			exitErr = err
		},
		envLookup: func(string) string { return "" },
		selfExe:   func() string { return "" },
		lookPath:  func(string) (string, error) { return script, nil },
		start:     startViewerProcess,
	}

	if err := v.open(target); err != nil {
		t.Fatalf("open() error = %v", err)
	}
	if !v.busy() {
		t.Fatal("viewer session not marked running")
	}
	if err := v.open(target); !errors.Is(err, errViewerAlreadyRunning) {
		t.Fatalf("second open() error = %v, want errViewerAlreadyRunning", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for v.busy() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if v.busy() {
		t.Fatal("viewer session still running after fake viewer exit")
	}

	argv, err := os.ReadFile(argvFile)
	if err != nil {
		t.Fatalf("fake viewer did not record argv: %v", err)
	}
	// The viewer is launched directly as [binary, "-file", filePath] without a
	// shell; the fake script records $0 plus all arguments.
	want := script + "\n-file\n" + target + "\n"
	if string(argv) != want {
		t.Fatalf("viewer argv = %q, want %q", argv, want)
	}

	// The exit callback is queued through backgroundTasks and reaches the UI
	// only via drain; before draining it must not have run.
	if exited != 0 {
		t.Fatal("exit callback ran without UI drain")
	}
	tasks.drain()
	if exited != 1 {
		t.Fatalf("exit callback ran %d times after drain, want 1", exited)
	}
	if !exitCalled || exitErr != nil {
		t.Fatalf("clean exit reported %v (called=%v), want nil error", exitErr, exitCalled)
	}
}

func TestDNAViewerOpenReportsViewerFailure(t *testing.T) {
	// A viewer that starts but then fails must surface its exit error (and a
	// bounded stderr excerpt) through the exit callback instead of failing
	// silently.
	script := filepath.Join(t.TempDir(), "plasmidviewer")
	body := "#!/bin/sh\necho 'plasmid file parse error' >&2\nexit 3\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake viewer script: %v", err)
	}

	tasks := newBackgroundTasks()
	t.Cleanup(tasks.stopUI)
	var exited int
	var exitErr error
	v := &dnaViewer{
		tasks: tasks,
		onExit: func(err error) {
			exited++
			exitErr = err
		},
		envLookup: func(string) string { return "" },
		selfExe:   func() string { return "" },
		lookPath:  func(string) (string, error) { return script, nil },
		start:     startViewerProcess,
	}
	if err := v.open("/tmp/x.gb"); err != nil {
		t.Fatalf("open() error = %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for v.busy() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if v.busy() {
		t.Fatal("viewer session still running after failing viewer exit")
	}
	tasks.drain()
	if exited != 1 {
		t.Fatalf("exit callback ran %d times after drain, want 1", exited)
	}
	if exitErr == nil {
		t.Fatal("failing viewer exit reported nil error")
	}
	msg := exitErr.Error()
	if !strings.Contains(msg, "exit status 3") {
		t.Fatalf("exit error %q missing exit status", msg)
	}
	if !strings.Contains(msg, "plasmid file parse error") {
		t.Fatalf("exit error %q missing bounded stderr excerpt", msg)
	}
}

func TestCappedBufferBoundsMemory(t *testing.T) {
	buf := &cappedBuffer{limit: 16}
	if n, err := buf.Write([]byte("0123456789abc")); n != 13 || err != nil {
		t.Fatalf("Write() = %d, %v; want 13, nil", n, err)
	}
	// Overflow is discarded but fully reported as written, so exec's copy
	// loop does not treat it as a short write.
	if n, err := buf.Write([]byte("defghijklmnopqrstuvwxyz")); n != 23 || err != nil {
		t.Fatalf("overflow Write() = %d, %v; want 23, nil", n, err)
	}
	if got := buf.String(); got != "0123456789abcdef" {
		t.Fatalf("capped buffer = %q, want the first 16 bytes", got)
	}
}

func TestDNAViewerOpenStartFailureClearsSession(t *testing.T) {
	tasks := newBackgroundTasks()
	t.Cleanup(tasks.stopUI)
	v := &dnaViewer{
		tasks:     tasks,
		onExit:    func(error) {},
		envLookup: func(string) string { return "" },
		selfExe:   func() string { return "" },
		lookPath:  func(string) (string, error) { return "/fake/plasmidviewer", nil },
		start: func([]string) (viewerProc, error) {
			return nil, errors.New("boom")
		},
	}
	err := v.open("/tmp/x.gb")
	if err == nil || !strings.Contains(err.Error(), "start DNA viewer") {
		t.Fatalf("open() error = %v, want wrapped start failure", err)
	}
	if v.busy() {
		t.Fatal("failed start left a running session")
	}
	// A later attempt must not be rejected as a duplicate.
	v.start = func([]string) (viewerProc, error) { return fakeProc{}, nil }
	if err := v.open("/tmp/x.gb"); err != nil {
		t.Fatalf("open() after failed start error = %v", err)
	}
}

type fakeProc struct{}

func (fakeProc) Wait() error { return nil }

func TestDetailsViewViewDNAButtonFollowsManagedRef(t *testing.T) {
	// Button state changes touch the Fyne renderer, so a test app is needed.
	testApp := test.NewApp()
	t.Cleanup(testApp.Quit)
	v := newDetailsView()
	var viewed plasmids.Plasmid
	v.setViewDNAHandler(func(p plasmids.Plasmid) { viewed = p })

	v.update([]plasmids.Plasmid{{ID: 7, Name: "p7", MapFile: "attachments/" + strings.Repeat("a", 32) + ".gb"}}, 0)
	if v.viewDNAButton.Disabled() {
		t.Fatal("View DNA disabled for managed ref")
	}
	v.viewDNAButton.Tapped(nil)
	if viewed.ID != 7 {
		t.Fatalf("handler received %+v, want record 7", viewed)
	}

	v.update([]plasmids.Plasmid{{ID: 8, Name: "p8", MapFile: "/legacy/path.gb"}}, 0)
	if !v.viewDNAButton.Disabled() {
		t.Fatal("View DNA enabled for legacy ref")
	}
	viewed = plasmids.Plasmid{}
	v.viewDNAButton.Tapped(nil)
	if viewed.ID != 0 {
		t.Fatal("tapped disabled View DNA invoked handler")
	}

	v.clear()
	if !v.viewDNAButton.Disabled() {
		t.Fatal("View DNA enabled after clear")
	}
}

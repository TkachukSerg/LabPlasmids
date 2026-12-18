package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRunHelpExitsZeroWithoutStartingApp(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		t.Run(arg, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			started := false
			runApp := func(string) error {
				started = true
				return nil
			}
			code := run([]string{arg}, &stdout, &stderr, runApp)
			if code != 0 {
				t.Fatalf("run(%q) exit code = %d, want 0", arg, code)
			}
			if started {
				t.Fatalf("run(%q) started the application; help must not touch the DB or GUI", arg)
			}
			if !strings.Contains(stdout.String(), "--db") {
				t.Fatalf("run(%q) usage on stdout = %q, want mention of --db", arg, stdout.String())
			}
		})
	}
}

func TestRunWithoutFlagsUsesDefaultDBPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var got string
	calls := 0
	runApp := func(dbPath string) error {
		calls++
		got = dbPath
		return nil
	}
	code := run(nil, &stdout, &stderr, runApp)
	if code != 0 {
		t.Fatalf("run() exit code = %d, want 0", code)
	}
	if calls != 1 {
		t.Fatalf("runApp called %d times, want 1", calls)
	}
	if got != "" {
		t.Fatalf("runApp db path = %q, want empty string selecting the default", got)
	}
}

func TestRunDBOverrideIsPassedToRunApp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var got string
	runApp := func(dbPath string) error {
		got = dbPath
		return nil
	}
	code := run([]string{"--db", "/tmp/plasmids.db"}, &stdout, &stderr, runApp)
	if code != 0 {
		t.Fatalf("run(--db) exit code = %d, want 0", code)
	}
	if got != "/tmp/plasmids.db" {
		t.Fatalf("runApp db path = %q, want /tmp/plasmids.db", got)
	}
}

func TestRunUnknownFlagFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := false
	runApp := func(string) error {
		started = true
		return nil
	}
	code := run([]string{"--dbx", "/tmp/plasmids.db"}, &stdout, &stderr, runApp)
	if code == 0 {
		t.Fatal("run(--dbx) exit code = 0, want nonzero")
	}
	if started {
		t.Fatal("run(--dbx) started the application; invalid flags must fail first")
	}
	// The flag package reports unknown flags with a single dash.
	if !strings.Contains(stderr.String(), "-dbx") {
		t.Fatalf("run(--dbx) stderr = %q, want mention of the unknown flag", stderr.String())
	}
}

func TestRunMissingDBValueFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := false
	runApp := func(string) error {
		started = true
		return nil
	}
	code := run([]string{"--db"}, &stdout, &stderr, runApp)
	if code == 0 {
		t.Fatal("run(--db without value) exit code = 0, want nonzero")
	}
	if started {
		t.Fatal("run(--db without value) started the application")
	}
	if !strings.Contains(stderr.String(), "-db") {
		t.Fatalf("run(--db without value) stderr = %q, want mention of -db", stderr.String())
	}
}

func TestRunUnexpectedArgumentFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := false
	runApp := func(string) error {
		started = true
		return nil
	}
	code := run([]string{"plasmids.db"}, &stdout, &stderr, runApp)
	if code == 0 {
		t.Fatal("run(positional argument) exit code = 0, want nonzero")
	}
	if started {
		t.Fatal("run(positional argument) started the application")
	}
	if !strings.Contains(stderr.String(), "unexpected argument") {
		t.Fatalf("run(positional argument) stderr = %q, want unexpected-argument error", stderr.String())
	}
}

func TestRunAppFailureExitsNonZeroWithMessage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	wantErr := errors.New("open DB: no such file or directory")
	runApp := func(string) error {
		return wantErr
	}
	code := run([]string{"--db", "/tmp/plasmids.db"}, &stdout, &stderr, runApp)
	if code == 0 {
		t.Fatal("run() exit code = 0, want nonzero on application failure")
	}
	if !strings.Contains(stderr.String(), wantErr.Error()) {
		t.Fatalf("run() stderr = %q, want application error message", stderr.String())
	}
}

package main

import (
	"os"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseTestNames(t *testing.T) {
	got := parseTestNames("TestAlpha\nTestBeta\nBenchmarkThing\nExampleThing\nok example.com/p [no tests to run]\nTestAlpha\n")
	if len(got) != 2 || got[0] != "TestAlpha" || got[1] != "TestBeta" {
		t.Fatalf("unexpected tests: %#v", got)
	}
}

func TestParsePackages(t *testing.T) {
	got := parsePackages("example.com/a\t/work/a\t1\t0\nexample.com/b\t/work/b\t0\t0\nexample.com/a\t/work/a\t1\t0\n")
	if len(got) != 2 {
		t.Fatalf("unexpected packages: %#v", got)
	}
	if got[0].importPath != "example.com/a" || got[0].dir != filepath.Clean("/work/a") || !got[0].hasTestFiles {
		t.Fatalf("unexpected first package: %#v", got[0])
	}
}

func TestShortHash(t *testing.T) {
	if shortHash("same") != shortHash("same") || shortHash("same") == shortHash("different") {
		t.Fatal("shortHash is not stable and discriminating")
	}
}

func TestSanitize(t *testing.T) {
	if got := sanitize("example.com/a:b\\\\c"); got != "example.com_a_b_c" {
		t.Fatalf("sanitize = %q", got)
	}
	if got := sanitize("..."); got != "item" {
		t.Fatalf("empty sanitize = %q", got)
	}
}

func TestCygwinPathToWindows(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"/cygdrive/d/github", "d:\\github", true},
		{"/cygdrive/C/work/project", "C:\\work\\project", true},
		{"/cygdrive/d", "d:\\", true},
		{"/cygdrive/d/", "d:\\", true},
		{"/cygdrive/dx/path", "/cygdrive/dx/path", false},
		{"/cygdrive/1/path", "/cygdrive/1/path", false},
		{"/tmp/project", "/tmp/project", false},
	}
	for _, tt := range tests {
		got, ok := cygwinPathToWindows(tt.input)
		if got != tt.want || ok != tt.ok {
			t.Errorf("cygwinPathToWindows(%q) = (%q, %v), want (%q, %v)", tt.input, got, ok, tt.want, tt.ok)
		}
	}
}

func TestWriteTestLog(t *testing.T) {
	root := t.TempDir()
	r := &runner{logDir: filepath.Join(root, "test-logs")}
	result := commandResult{
		output: []byte("=== RUN   TestSample\nhello\n--- PASS: TestSample (0.00s)\n"),
		command: "/tmp/sample.test -test.run=^TestSample$ -test.v",
		started: time.Now(),
		duration: time.Millisecond,
	}
	if err := r.writeTestLog("example.com/sample", "TestSample", "PASS", result); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(r.logDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d log files, want 1", len(entries))
	}
	content, err := os.ReadFile(filepath.Join(r.logDir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Status: PASS", "hello", "TestSample"} {
		if !strings.Contains(string(content), want) {
			t.Errorf("log does not contain %q", want)
		}
	}
}

func TestWriteErrorLogUsesFunctionName(t *testing.T) {
	root := t.TempDir()
	r := &runner{errorDir: filepath.Join(root, "errors")}
	result := commandResult{
		output: []byte("=== RUN   TestBroken\nboom\n--- FAIL: TestBroken (0.00s)\n"),
		err: errors.New("exit status 1"),
		command: "./sample.test -test.run=^TestBroken$",
		started: time.Now(),
		duration: time.Millisecond,
	}
	if err := r.writeLog("example.com/sample", "TestBroken", result, "Test failed"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.errorDir, "TestBroken.log")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Package: example.com/sample", "Test: TestBroken", "boom", "exit status 1"} {
		if !strings.Contains(string(content), want) {
			t.Errorf("error log does not contain %q", want)
		}
	}
}

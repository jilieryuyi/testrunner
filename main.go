package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const version = "0.2.0"

var testNameRE = regexp.MustCompile("^Test[^\\s]*$")

type config struct {
	root    string
	timeout time.Duration
}

type packageInfo struct {
	importPath  string
	dir         string
	hasTestFiles bool
}

type runner struct {
	cfg       config
	logDir    string
	errorDir  string
	packages  int
	total     int
	passed    int
	failed    int
	listError int
	buildErr  int
	started   time.Time
}

type commandResult struct {
	output   []byte
	err      error
	command  string
	started  time.Time
	duration time.Duration
}

func main() {
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: testrunner [options] <go-project-directory>\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Discover and run each top-level Go TestXxx function in its own process.\n\nOptions:\n")
		flag.PrintDefaults()
	}
	timeout := flag.Duration("timeout", 10*time.Minute, "maximum duration for each test invocation (0 disables the timeout)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("testrunner", version)
		return
	}
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if *timeout < 0 {
		fmt.Fprintln(os.Stderr, "timeout must not be negative")
		os.Exit(2)
	}

	inputPath := flag.Arg(0)
	if runtime.GOOS == "windows" {
		if converted, ok := cygwinPathToWindows(inputPath); ok {
			inputPath = converted
		}
	}
	root, err := filepath.Abs(inputPath)
	if err != nil {
		fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		fatal(fmt.Errorf("cannot access project directory: %w", err))
	}
	if !info.IsDir() {
		fatal(fmt.Errorf("project path is not a directory: %s", root))
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fatal(fmt.Errorf("no go.mod found in %s (run from the Go module root)", root))
		}
		fatal(fmt.Errorf("cannot inspect go.mod: %w", err))
	}

	r := &runner{
		cfg:      config{root: root, timeout: *timeout},
		logDir:   filepath.Join(root, "test-logs"),
		errorDir: filepath.Join(root, "errors"),
		started:  time.Now(),
	}
	if err := r.run(); err != nil {
		fatal(err)
	}
	r.printSummary()
	if r.failed > 0 || r.listError > 0 || r.buildErr > 0 {
		os.Exit(1)
	}
}

func cygwinPathToWindows(path string) (string, bool) {
	const prefix = "/cygdrive/"
	if !strings.HasPrefix(path, prefix) || len(path) < len(prefix)+1 {
		return path, false
	}
	drive := path[len(prefix)]
	if drive < 'a' || drive > 'z' {
		if drive < 'A' || drive > 'Z' {
			return path, false
		}
	}
	rest := path[len(prefix)+1:]
	if rest != "" && rest[0] != '/' {
		return path, false
	}
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		return string([]byte{drive, ':'}) + "\\", true
	}
	return string([]byte{drive, ':'}) + "\\" + strings.ReplaceAll(rest, "/", "\\"), true
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "testrunner:", err)
	os.Exit(2)
}

func (r *runner) run() error {
	if err := os.MkdirAll(r.logDir, 0o755); err != nil {
		return fmt.Errorf("create test log directory: %w", err)
	}
	if err := os.MkdirAll(r.errorDir, 0o755); err != nil {
		return fmt.Errorf("create error log directory: %w", err)
	}
	fmt.Printf("Project: %s\n", r.cfg.root)

	output, result := r.command(0, "go", "list", "-e", "-f={{.ImportPath}}\t{{.Dir}}\t{{len .TestGoFiles}}\t{{len .XTestGoFiles}}", "./...")
	if result.err != nil {
		return fmt.Errorf("go list ./... failed: %w\n%s", result.err, strings.TrimSpace(string(result.output)))
	}
	for _, pkg := range parsePackages(string(output)) {
		r.packages++
		if err := r.runPackage(pkg); err != nil {
			return err
		}
	}
	return nil
}

func parsePackages(output string) []packageInfo {
	seen := make(map[string]struct{})
	var packages []packageInfo
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) != 4 || fields[0] == "" || fields[1] == "" {
			continue
		}
		if _, ok := seen[fields[0]]; ok {
			continue
		}
		seen[fields[0]] = struct{}{}
		testFiles := 0
		fmt.Sscan(fields[2], &testFiles)
		externalTestFiles := 0
		fmt.Sscan(fields[3], &externalTestFiles)
		packages = append(packages, packageInfo{
			importPath: fields[0],
			dir: filepath.Clean(fields[1]),
			hasTestFiles: testFiles+externalTestFiles > 0,
		})
	}
	return packages
}

func (r *runner) runPackage(pkg packageInfo) error {
	fmt.Printf("\n[PACKAGE] %s\n", pkg.importPath)

	if !pkg.hasTestFiles {
		return nil
	}

	tempDir, err := os.MkdirTemp("", "testrunner-build-*")
	if err != nil {
		return fmt.Errorf("create temporary build directory: %w", err)
	}
	defer os.RemoveAll(tempDir)

	binaryName := sanitize(pkg.importPath) + "_" + shortHash(pkg.importPath) + ".test"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	binaryPath := filepath.Join(tempDir, binaryName)
	_, buildResult := r.command(0, "go", "test", "-c", "-o", binaryPath, pkg.importPath)
	if buildResult.err != nil {
		r.buildErr++
		return r.writeLog(pkg.importPath, "<build>", buildResult, "Could not compile package test binary")
	}
	if _, err := os.Stat(binaryPath); err != nil {
		r.buildErr++
		return r.writeLog(pkg.importPath, "<build>", commandResult{
			output: []byte(err.Error()), err: err, command: "go test -c",
			started: time.Now(),
		}, "Test binary was not produced")
	}

	listOutput, listResult := r.commandInDir(0, pkg.dir, binaryPath, "-test.list=^Test")
	if listResult.err != nil {
		r.listError++
		return r.writeLog(pkg.importPath, "<test-list>", listResult, "Could not enumerate tests in compiled test binary")
	}
	tests := parseTestNames(string(listOutput))
	fmt.Printf("  discovered %d top-level tests\n", len(tests))
	if len(tests) == 0 {
		return nil
	}

	for _, name := range tests {
		r.total++
		fmt.Printf("  [RUN ] %s\n", name)

		args := []string{
			"-test.run=^" + regexp.QuoteMeta(name) + "$",
			"-test.v",
			"-test.parallel=1",
			"-test.timeout=" + r.cfg.timeout.String(),
		}
		outerTimeout := r.cfg.timeout
		if outerTimeout > 0 {
			outerTimeout += 5 * time.Second
		}
		_, testResult := r.commandInDir(outerTimeout, pkg.dir, binaryPath, args...)
		status := "PASS"
		if testResult.err != nil {
			status = "FAIL"
			r.failed++
			fmt.Printf("  [FAIL] %s (%s)\n", name, testResult.duration.Round(time.Millisecond))
			if err := r.writeLog(pkg.importPath, name, testResult, "Test failed"); err != nil {
				return err
			}
		} else {
			r.passed++
			fmt.Printf("  [PASS] %s (%s)\n", name, testResult.duration.Round(time.Millisecond))
		}
		if err := r.writeTestLog(pkg.importPath, name, status, testResult); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) command(timeout time.Duration, name string, args ...string) ([]byte, commandResult) {
	return r.commandInDir(timeout, r.cfg.root, name, args...)
}

func (r *runner) commandInDir(timeout time.Duration, dir, name string, args ...string) ([]byte, commandResult) {
	var ctx context.Context
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), timeout)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	started := time.Now()
	output, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("command timed out after %s: %w", timeout, ctx.Err())
	}
	commandLine := strings.Join(append([]string{name}, args...), " ")
	return output, commandResult{output: output, err: err, command: commandLine, started: started, duration: time.Since(started)}
}

func parseTestNames(output string) []string {
	seen := make(map[string]struct{})
	var tests []string
	for _, line := range strings.Split(output, "\n") {
		name := strings.TrimSpace(line)
		if !testNameRE.MatchString(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		tests = append(tests, name)
	}
	sort.Strings(tests)
	return tests
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:6])
}

func (r *runner) writeTestLog(pkg, test, status string, result commandResult) error {
	filename := sanitize(pkg) + "_" + sanitize(test) + "_" + shortHash(pkg+"\x00"+test) + ".log"
	path := filepath.Join(r.logDir, filename)

	var b strings.Builder
	fmt.Fprintf(&b, "Package: %s\nTest: %s\nStatus: %s\nStarted: %s\nDuration: %s\n\n",
		pkg, test, status, result.started.Format(time.RFC3339), result.duration)
	fmt.Fprintf(&b, "Command: %s\n\n", result.command)
	b.WriteString("========== Verbose test output (stdout + stderr) ==========\n")
	if len(result.output) == 0 {
		b.WriteString("<no output>\n")
	} else {
		b.Write(result.output)
		if !strings.HasSuffix(string(result.output), "\n") {
			b.WriteByte('\n')
		}
	}
	if result.err != nil {
		fmt.Fprintf(&b, "\n========== Process error ==========\n%s\n", result.err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write test log %s: %w", path, err)
	}
	fmt.Printf("         output: %s\n", path)
	return nil
}

func (r *runner) writeLog(pkg, test string, result commandResult, reason string) error {
	if err := os.MkdirAll(r.errorDir, 0o755); err != nil {
		return fmt.Errorf("create error log directory: %w", err)
	}
	filename := sanitize(test) + ".log"
	// Package-level failures have no test function name; keep them distinct.
	if strings.HasPrefix(test, "<") {
		filename = sanitize(pkg) + "_" + sanitize(test) + "_" + shortHash(pkg+"\x00"+test) + ".log"
	}
	path := filepath.Join(r.errorDir, filename)

	var b strings.Builder
	fmt.Fprintf(&b, "Package: %s\nTest: %s\nReason: %s\nStarted: %s\nDuration: %s\n\n",
		pkg, test, reason, result.started.Format(time.RFC3339), result.duration)
	fmt.Fprintf(&b, "Command: %s\n\n", result.command)
	b.WriteString("========== Combined output (stdout + stderr) ==========\n")
	if len(result.output) == 0 {
		b.WriteString("<no output>\n")
	} else {
		b.Write(result.output)
		if !strings.HasSuffix(string(result.output), "\n") {
			b.WriteByte('\n')
		}
	}
	if result.err != nil {
		fmt.Fprintf(&b, "\n========== Process error ==========\n%s\n", result.err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write error log %s: %w", path, err)
	}
	fmt.Printf("         error: %s\n", path)
	return nil
}

func sanitize(value string) string {
	var b strings.Builder
	for _, ch := range value {
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_' || ch == '.' {
			b.WriteRune(ch)
		} else {
			b.WriteByte('_')
		}
	}
	result := strings.Trim(b.String(), " .")
	if result == "" {
		return "item"
	}
	if len(result) > 100 {
		result = result[:100]
	}
	return result
}

func (r *runner) printSummary() {
	fmt.Println("\n========== Summary ==========")
	fmt.Printf("Packages:       %d\n", r.packages)
	fmt.Printf("Tests:          %d\n", r.total)
	fmt.Printf("Passed:         %d\n", r.passed)
	fmt.Printf("Failed:         %d\n", r.failed)
	fmt.Printf("Enumeration err:%d\n", r.listError)
	fmt.Printf("Build errors:   %d\n", r.buildErr)
	fmt.Printf("Elapsed:        %s\n", time.Since(r.started).Round(time.Millisecond))
	fmt.Printf("Test logs:      %s\n", r.logDir)
	fmt.Printf("Error logs:     %s\n", r.errorDir)
}

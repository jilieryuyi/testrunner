# testrunner

testrunner discovers each top-level Go TestXxx function and runs every test in its own operating-system process. It captures verbose stdout/stderr for every test, including successful tests, and saves one log file per test.

The runner compiles each package's test binary once, uses that binary to discover tests, then invokes it repeatedly with an exact -test.run expression. This avoids asking the Go command to rebuild/relaunch the package for every individual test while preserving per-test process isolation.

It uses only the Go standard library and does not modify the target project's source files.

## Requirements

- Go 1.22 or newer to build testrunner
- The target project must be a Go module root containing go.mod
- The go executable must be available on PATH when running testrunner

## Build

    go build -o testrunner .

On Windows:

    go build -o testrunner.exe .

## Usage

    testrunner [options] <go-project-directory>

Examples:

    testrunner.exe D:\workspace\my-go-project
    testrunner.exe -timeout 2m D:\workspace\my-go-project
    testrunner.exe -timeout 0 D:\workspace\my-go-project
    testrunner.exe -version

When running the Windows executable from Cygwin, /cygdrive/<drive>/... paths are converted to Windows paths.

## Options

| Option | Default | Description |
| --- | --- | --- |
| -timeout duration | 10m | Maximum duration for each test process. Use 0 to disable the timeout. |
| -version | — | Print version and exit. |

## Execution model

1. go list discovers packages, source directories, and whether test source files exist.
2. Each package containing test files is compiled once using go test -c.
3. The compiled test executable is invoked with -test.list=^Test to discover top-level tests.
4. The executable is then started once per discovered test with an exact -test.run=^TestName$ expression, -test.v, and -test.parallel=1.
5. Every test process is independent. A failing test does not prevent later tests from running.
6. Package initialization and TestMain run for each listing and individual test process.
7. Subtests created with t.Run remain part of their parent top-level test. Verbose output records their individual run/pass/fail events.

The test binary is built once per package and reused as an executable file; each test still starts a fresh process. Direct execution of the test binary does not use the go test successful-result cache, so every selected test actually runs.

## Output logs

Every discovered test gets a separate execution log under:

    <target-project>/
    └── test-logs/
        └── <package>_<test>_<identity-hash>.log

Each execution log includes package, test name, status, start time, duration, invocation command, and verbose combined stdout/stderr.

Failed test functions additionally get an error log at:

    <target-project>/
    └── errors/
        └── <test-function-name>.log

The error log includes package, test name, failure reason, start time, duration, invocation command, combined stdout/stderr, and process error. Re-running the same test overwrites its previous logs. Package build and test-list failures are also recorded under errors/ with package-qualified filenames because they do not correspond to a test function. Existing log files are not automatically deleted.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | All discovered tests passed, or no tests were found. |
| 1 | One or more tests failed, or package enumeration/build failed. |
| 2 | Invalid arguments or a fatal project/discovery error. |

## Notes and limitations

- Only top-level TestXxx functions are run. Benchmarks, fuzz targets, and examples are not run.
- A package that cannot be compiled cannot provide a test executable; the error is recorded and the runner continues with the next package.
- Build flags, tags, coverage, race settings, and other custom go test options are not currently exposed by the CLI.
- Each test has a fresh process, but tests within a package share the same compiled binary. Changes to source files during one runner invocation are not reflected until the next build.
- Tests that depend on shared external state may still interact through that external state, even though their processes are isolated.

# testrunner

testrunner discovers each top-level Go TestXxx function and runs every test in its own operating-system process. It captures verbose stdout/stderr for every test, including successful tests, and saves one log file per test.

The runner compiles each package's test binary once, uses that binary to discover tests, then invokes it repeatedly with an exact -test.run expression. This avoids asking the Go command to rebuild/relaunch the package for every individual test while preserving per-test process isolation.

It uses Go plus a pure-Go SQLite driver and does not modify the target project's source files.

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

## Failed-test history (SQLite)

The runner stores the latest result for each package directory and top-level test function in `test-results.sqlite` at the target module root. The database file is created automatically on the first run; the pure-Go SQLite driver is downloaded by Go during the first build if it is not already cached. The SQLite table is:

```sql
CREATE TABLE test_results (
    path TEXT NOT NULL,
    test_func TEXT NOT NULL,
    pass INTEGER NOT NULL CHECK (pass IN (0, 1)),
    err_msg TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (path, test_func)
);
```

At the beginning of each run, previously recorded failures (`pass = 0`) are scheduled before all other currently discovered tests. Every discovered test still runs. After each test finishes, its row is immediately inserted or updated: failures store `pass = 0` and the captured output/process error in `err_msg`; successes store `pass = 1` and clear `err_msg`. This means a recovered test is automatically removed from the failure-first queue on the next run, and an interrupted run retains results for tests already completed.

The database is local to the target project and is not committed by the runner itself.

## Execution model

1. go list discovers packages, source directories, and whether test source files exist.
2. For each package containing test files, go test -list=^Test . discovers top-level tests.
3. The runner invokes go test separately for every discovered test, using an exact -run expression, -v, -count=1, and -parallel=1.
4. Every test invocation is independent. A failing test does not prevent later tests from running.
5. The runner does not explicitly build or retain a test binary. The Go tool performs its normal build as part of each go test invocation.
6. Package initialization and TestMain run for the listing invocation and each individual test invocation.
7. Subtests created with t.Run remain part of their parent top-level test. Verbose output records their individual run/pass/fail events.

The -count=1 option disables successful-result caching, ensuring every selected test actually runs.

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

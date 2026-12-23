# testrunner

`testrunner` is a Go command-line tool that discovers and executes each top-level `TestXxx` function in a Go module **in a separate process, one at a time**. Failed test output is saved under the target project's `errors/` directory.

It uses only the Go standard library and invokes the Go toolchain (`go list` and `go test`). It does not modify the target project's source files.

## Requirements

- Go 1.22 or newer to build `testrunner`
- The target project must be a Go module root containing `go.mod`
- The `go` executable must be available on `PATH` when running `testrunner`

## Build

Build a Windows executable:

```powershell
go build -o testrunner.exe .
```

Build for other platforms with the usual Go build command, for example:

```bash
go build -o testrunner .
```

## Usage

```text
testrunner [options] <go-project-directory>
```

### Windows (PowerShell or cmd.exe)

```powershell
.\testrunner.exe D:\workspace\my-go-project
```

### Windows (Cygwin)

When running the Windows executable from a Cygwin shell, Unix-style `/cygdrive/<drive>/...` paths are supported and converted to Windows paths before the project directory is opened.

For example:

```bash
./testrunner.exe /cygdrive/d/github/my-go-project
```

The path above is interpreted as:

```text
D:\github\my-go-project
```

This conversion applies to the Windows build. Other path formats are passed through unchanged.

### Run from source

You can also run the tool without building a separate executable:

```powershell
go run . D:\workspace\my-go-project
```

## Options

| Option | Default | Description |
| --- | --- | --- |
| `-timeout duration` | `10m` | Maximum duration for each test invocation. Use `0` to disable the timeout. |
| `-version` | — | Print the version and exit. |

Examples:

```powershell
# Set a two-minute timeout for each test
.\testrunner.exe -timeout 2m D:\workspace\my-go-project

# Disable the per-test timeout
.\testrunner.exe -timeout 0 D:\workspace\my-go-project

# Print the version
.\testrunner.exe -version
```

## Execution behavior

1. `go list -e -f={{.ImportPath}} ./...` discovers packages in the target module.
2. For each package, `go test -list=^Test` discovers top-level test functions.
3. Each discovered test is invoked in its own `go test` process using an exact `-run` pattern, `-count=1`, and `-parallel=1`.
4. Packages and tests run sequentially. A failed test does not prevent later tests from running.
5. Subtests created with `t.Run` run as part of their parent top-level test; they are not separately enumerated.
6. Package initialization and `TestMain` run again for each test process.

`-count=1` disables successful test-result caching. `-parallel=1` limits tests using `t.Parallel` to one concurrent test within each process.

## Failure logs

Only failed test invocations and test-enumeration errors produce log files:

```text
<target-project>/
└── errors/
    └── <package>_<test>_<identity-hash>.log
```

The filename includes the package and test names. A short SHA-256 suffix prevents collisions when different package/test identities produce the same sanitized filename. Each log contains the package, test name, failure reason, command, start time, duration, combined stdout/stderr, and process error.

Existing logs are not deleted. If the same test fails again, its corresponding log is overwritten with the latest failure.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | All discovered tests passed (also returned when the project has no tests). |
| `1` | One or more tests failed, or a package's tests could not be enumerated. |
| `2` | Invalid arguments or a fatal project/discovery error. |

## Notes and limitations

- Only top-level `TestXxx` functions are run. Benchmarks, fuzz targets, and examples are not run.
- A package that cannot be compiled cannot provide an executable test list. Its enumeration error is written to `errors/`, and the runner continues with the next package.
- The package is built for each selected test. This provides process isolation but can be slower than running all tests in one `go test` invocation.
- Tests that depend on shared external state may behave differently when run in separate processes. Package initialization and `TestMain` execute once per invocation.

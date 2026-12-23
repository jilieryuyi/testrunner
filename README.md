# testrunner

`testrunner` is a small Go command-line tool that discovers and executes every top-level `TestXxx` function in a Go module **one at a time**. Failed test output is written beneath the target project in `errors/`.

It uses only the Go standard library and invokes the Go toolchain (`go list` and `go test`). It does not modify the target project's source files.

## Requirements

- Go 1.22 or newer
- The target directory must be the root of a Go module (it must contain `go.mod`)
- The `go` executable must be available on `PATH`

## Build

From this repository:

```powershell
go build -o testrunner.exe .
```

## Run

```powershell
.\testrunner.exe D:\workspace\my-go-project
```

Cygwin paths are also accepted when running the Windows executable from a Cygwin shell. For example, `/cygdrive/d/github/my-go-project` is converted to `D:\\github\\my-go-project` before the project directory is resolved.

Or run without building a separate executable:

```powershell
go run . D:\workspace\my-go-project
```

Set a per-test timeout (default: 10 minutes):

```powershell
.\testrunner.exe -timeout 2m D:\workspace\my-go-project
```

Disable the timeout:

```powershell
.\testrunner.exe -timeout 0 D:\workspace\my-go-project
```

## Execution behavior

1. `go list -e -f={{.ImportPath}} ./...` discovers packages in the target module while retaining packages with package-level errors so their failures can be logged separately.
2. For each package, `go test -list=^Test` discovers top-level test functions.
3. Each discovered test is invoked in its own `go test` process with `-run`, `-count=1`, and `-parallel=1`.
4. Packages and tests are processed sequentially. A failure does not prevent later tests from running.
5. A test's subtests (`t.Run`) run as part of their parent top-level test; subtests are not separately enumerated.
6. Package setup, package initialization, and `TestMain` are consequently repeated for each test process.

`-count=1` disables successful test-result caching. `-parallel=1` limits tests using `t.Parallel` to one concurrent test within each process.

## Failure logs

Only failed test invocations and test-enumeration errors produce log files:

```text
<target-project>/
  errors/
    github.com_example_pkg_TestCreate_<identity-hash>.log
```

The package and test name are included in the filename. A short SHA-256 suffix prevents collisions when different package/test identities sanitize to the same Windows-safe filename. Each log contains the package, test, command context, duration, combined stdout/stderr, and process error.

Existing logs are not deleted. If the same test fails again, its corresponding log is overwritten with the latest failure.

## Exit codes

- `0`: all discovered tests passed (including projects with no tests)
- `1`: one or more tests failed, or a package's tests could not be enumerated
- `2`: invalid arguments or a fatal project/discovery error

## Notes and limitations

- This tool runs top-level `TestXxx` functions. It does not separately run benchmarks, fuzz targets, or examples.
- A package that does not compile cannot provide an executable test list; its enumeration error is recorded in `errors/` and processing continues with the next package.
- `go test` builds the package for each selected test. This is intentional isolation, but can be slower than a single package-wide test run.
- Tests that depend on shared external state may behave differently when run in separate processes. `TestMain` and package initialization execute once per invocation.

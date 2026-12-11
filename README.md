# easyfs

A file system for Go programs running in the browser, plus a writable in-memory `fs.FS` for Go.

- **`js/easyfs.js`** gives Go programs compiled to WebAssembly (`GOOS=js GOARCH=wasm`) a working file system in the browser. `os.WriteFile`, `os.ReadDir`, `filepath.WalkDir` and the rest of the `os` package just work, with an unmodified Go.
- **The Go package** `github.com/gocoderio/easyfs` is a writable in-memory `fs.FS`, for any Go program.

## In the browser

Go compiled for the browser sends every file operation to `globalThis.fs`, which it expects to behave like Node.js's `fs` module. Browsers don't have one, so `wasm_exec.js` installs a stub that fails with "not implemented". easyfs.js replaces it with a file system kept in memory.

Add one script tag to the page that runs your Go program:

```html
<script src="easyfs.js"></script>
<script src="wasm_exec.js"></script>
<script>
  easyfs.writeFile("/home/input.txt", "hello");  // optional: give the program files

  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("main.wasm"), go.importObject)
    .then(({ instance }) => go.run(instance))
    .then(() => console.log(easyfs.readTextFile("/home/output.txt")));  // read what it wrote
</script>
```

Your Go code needs no changes:

```go
data, _ := os.ReadFile("/home/input.txt")
os.WriteFile("/home/output.txt", bytes.ToUpper(data), 0o644)
```

easyfs.js has no dependencies. Load it any time before `go.run`, before or after `wasm_exec.js`.

### Using the files from the page

| | |
|---|---|
| `easyfs.writeFile(path, data)` | Create or replace a file, and any missing parent directories. `data` is a string, `Uint8Array` or `ArrayBuffer` |
| `easyfs.readFile(path)` | A file's contents as a `Uint8Array` |
| `easyfs.readTextFile(path)` | A file's contents as a string |
| `easyfs.readdir(path)` | The sorted names in a directory |
| `easyfs.mkdir(path)` | Create a directory and any missing parents |
| `easyfs.remove(path)` | Delete a file, or a directory and everything in it |
| `easyfs.exists(path)` | Whether a file or directory exists |
| `easyfs.stat(path)` | `{ isDirectory, size, mode, modified }` |
| `easyfs.onOutput = (text, fd) => ...` | Receive what the program prints to standard output (`fd` 1) and standard error (`fd` 2). When not set, it goes to the browser console |

Relative paths are relative to the program's working directory, which starts at `/`. Errors thrown by these functions have a `code` such as `"ENOENT"`, like Node's.

### What works

Everything in the `os`, `io/fs` and `path/filepath` packages that works on files and directories: creating, reading, writing, appending, seeking, `ReadAt`/`WriteAt`, truncating, renaming (including whole directories), removing, `ReadDir`, `WalkDir`, `os.DirFS`, temporary files in `/tmp`, `Chdir`/`Getwd`, permissions and modification times. Errors match the usual checks, such as `errors.Is(err, fs.ErrNotExist)`.

Limits:

- Files are kept in memory, so they are lost when the page reloads.
- There are no symbolic or hard links.
- Permissions are stored and reported but not enforced.

### Example

`js/example` is a page whose Go program reads a file from the page, writes files and lists them:

```bash
js/example/build.sh
cd js && python3 -m http.server 8080   # then open http://localhost:8080/example/
```

## In Go

```go
import (
	"io/fs"

	"github.com/gocoderio/easyfs"
)

fsys := easyfs.MapFS{}
fsys.WriteFile("notes/today.txt", []byte("hello"), 0o644)
data, _ := fs.ReadFile(fsys, "notes/today.txt")
```

`MapFS` started as Go's read-only [`testing/fstest.MapFS`](https://pkg.go.dev/testing/fstest#MapFS) and adds `WriteFile`, `Create`, `Mkdir`, `Remove`, `Rename` and `Copy`. Because it is an `fs.FS`, it works with `fs.ReadFile`, `fs.WalkDir`, `fs.Glob` and `http.FS`.

It is designed for small in-memory file systems. Reading a directory scans every file, so it can slow down with many files. Use it from one goroutine at a time (in the browser, Go runs on one thread so there is no problem).

## Testing

```bash
go test ./...          # the Go package
node js/test/run.mjs   # easyfs.js, with your installed Go and Node.js
```

`js/test/run.mjs` builds `js/test/main.go` for WebAssembly and runs it with only easyfs.js as its file system, then tests the page functions.

## License

[Apache 2.0](LICENSE). `mapfs.go` started as Go's `testing/fstest/mapfs.go`, which is under [Go's BSD license](LICENSE-GO).

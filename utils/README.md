# utils-go

Generic Go utility packages.

* `archive` Writes, extracts, and rebases tar archives, plain or compressed with Gzip or Zstandard.
* `buildinfo` Describes a binary from values set at link time.
* `codec` Encodes and decodes Go values as JSON or YAML through struct tags.
* `crex` Structured errors, sentinel wrapping, and a buffering `slog` handler.
* `file` Atomic writes, permission modes, directory helpers, terminal checks, and file locking.
* `httpx` HTTP request decoding, responses, multipart bodies, and graceful serving.
* `iox` Small readers and writers: a reader with a close function, a writer that splits lines, and a writer that records whether anything was written.
* `mediatype` Media types with structured syntax suffixes.
* `peer` Tells which process, by its cgroup, is at the other end of a Unix socket connection.
* `process` Runs external commands and builds their environments.
* `retry` Repeats an operation until it succeeds or time runs out.
* `watch` Watches file system paths for changes.

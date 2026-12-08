# Essays

Essays is a native Go and MyGo desktop notebook. The app starts in `cmd/essays` and stores notes in SQLite through `internal/essays`. It reuses ArcMD's `internal/editor` and `internal/document` packages.

- Keep `CGO_ENABLED=0` builds working on macOS and Windows.
- Use a disposable `ESSAYS_DEV_DATA_DIR` for development. Installed builds share the previous Essays profile format.
- Run `gofmt`, `go vet ./...`, and `go test ./...` before submitting changes.
- Keep existing ArcMD and third-party license notices with redistributed packages.

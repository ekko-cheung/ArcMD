# Essays

Essays is a native Markdown notebook for macOS and Windows. This Go and MyGo port uses the editor from [ArcMD](https://github.com/Ciao1019/ArcMD), with a single editable Markdown view. Notes live in SQLite with optional Cloudflare D1 sync.

## Build and run

Install Go 1.27.3 or later, then run the app using a disposable profile directory.

```sh
ESSAYS_DEV_DATA_DIR="$(mktemp -d)" CGO_ENABLED=0 go run ./cmd/essays
CGO_ENABLED=0 go test ./...
```

On Windows set `ESSAYS_DEV_DATA_DIR` to a temporary directory before running the command.

The installed app opens the existing `essays.db` and `settings.json` at `%APPDATA%\com.essays.app` on Windows or `~/Library/Application Support/com.essays.app` on macOS. To verify the migration while developing, fully quit the Rust app before creating a profile copy and point `ESSAYS_DEV_DATA_DIR` at that copy.

## Build review packages

The package workflow builds macOS DMGs and the Windows x64 Inno Setup installer. It publishes review artifacts to the workflow run. The application still checks the [Essays releases](https://github.com/ekko-cheung/essays/releases) for updates.

The [ArcMD MIT license](LICENSE) and [third-party notices](third_party) accompany the editor and its assets.

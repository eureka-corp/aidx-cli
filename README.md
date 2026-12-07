# aidx

> Track your AI coding tool usage from the terminal.

`aidx` reads your **Claude Code** and **Codex** usage locally, computes cost and
token totals, and syncs them to your [aidx](https://aidx.erk.im) profile — where you
get a contribution graph, streaks, levels, and a leaderboard. Nothing leaves your
machine until you run `aidx push`.

```
  aidx · @you · Lv 7 · 🔥 12d · 4.2M tokens

  LAST 7 DAYS                                    $38.41 this week
  Mon  ▄▄▄▄▄▄▄▄                                          $6.12
  Tue  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄                                    $9.88
  ...
```

---

## Install

### One-liner (macOS / Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/eureka-corp/aidx-cli/main/install.sh | bash
```

This downloads the right binary for your OS/arch into `~/.local/bin`. Override the
location with `AIDX_INSTALL_DIR`, or pin a version with `AIDX_VERSION=v0.1.0`.

### Manual download

Grab the archive for your platform from the
[Releases](https://github.com/eureka-corp/aidx-cli/releases) page, extract it, and put
the `aidx` binary on your `PATH`:

| Platform | Asset |
| --- | --- |
| macOS (Apple Silicon) | `aidx_<version>_darwin_arm64.tar.gz` |
| macOS (Intel) | `aidx_<version>_darwin_amd64.tar.gz` |
| Linux (x86_64) | `aidx_<version>_linux_amd64.tar.gz` |
| Linux (ARM64) | `aidx_<version>_linux_arm64.tar.gz` |
| Windows (x86_64) | `aidx_<version>_windows_amd64.zip` |
| Windows (ARM64) | `aidx_<version>_windows_arm64.zip` |

Every release ships a `checksums.txt` for verification.

### From source

Requires [Go 1.25+](https://go.dev/dl/).

```bash
git clone https://github.com/eureka-corp/aidx-cli.git
cd aidx-cli
make install        # builds and copies to ~/.local/bin
```

### Updating

```bash
aidx update         # self-updates to the latest GitHub release
```

---

## Quick start

```bash
aidx login          # authenticate via your browser
aidx push           # sync today's usage
aidx status         # see your stats, weekly chart, and leaderboard rank
aidx --auto         # (optional) sync automatically every day
```

---

## Commands

### `aidx login`
Opens your browser and authenticates via a short device code. On success it stores a
token in `~/.aidx/config.yaml` along with an anonymous device id/name used to label
this machine.

### `aidx push [all]`
Collects usage from Claude Code and Codex, merges it per day, and submits it.

| Flag | Default | Description |
| --- | --- | --- |
| `--days <n>` | `1` | Sync the last *n* days (max 365). |
| `--date <YYYY-MM-DD>` | — | Sync a single specific day. |
| `--all` | `false` | Sync everything available (last 365 days). `aidx push all` is an alias. |
| `--dry-run` | `false` | Show what would be submitted without sending anything. |

```bash
aidx push                 # today
aidx push --days 7        # last week
aidx push all             # everything
aidx push --dry-run       # preview only
```

### `aidx status`
Shows your profile header (username, level, streak, total tokens), a 7-day cost bar
chart, a per-model cost breakdown, and your neighbours on the weekly leaderboard.

### `aidx --auto` / `aidx --no-auto`
Installs (or removes) a daily auto-push using the OS scheduler — **launchd** on
macOS, **cron** on Linux.

| Command | Description |
| --- | --- |
| `aidx --auto` | Enable daily auto-push (default 21:00). |
| `aidx --auto --time 08:30` | Enable at a specific time (`HH:MM`). |
| `aidx --no-auto` | Disable auto-push. |
| `aidx auto` | Show whether auto-push is enabled. |
| `aidx auto logs` | Tail the auto-push log. |

### `aidx update`
Replaces the running binary with the latest GitHub release (verified against
`checksums.txt`). No-op on development builds.

### `aidx version`
Prints version, commit, and build time.

### Global flags
- `--debug` — verbose logging to stderr.

---

## Where it reads your data

`aidx` never asks for API keys. It reads the logs your tools already write:

- **Claude Code** — session JSONL logs under `~/.claude/projects/` (subagent, skill,
  and plugin sessions are skipped). Token counts are priced per model.
- **Codex** — the local SQLite state DB (`~/.codex/state_*.sqlite`), falling back to
  session JSONL files under `~/.codex/`.

Model pricing is bundled and refreshed (cached ~24h) from public pricing data, so
costs stay accurate as new models ship.

---

## Configuration

Config lives in `~/.aidx/config.yaml` (or `$XDG_CONFIG_HOME/aidx/config.yaml`).

| Env var | Purpose |
| --- | --- |
| `AIDX_API_URL` | Override the backend API (default `https://aidx.erk.im`). |
| `AIDX_INSTALL_DIR` | Install location used by `install.sh` (default `~/.local/bin`). |
| `AIDX_VERSION` | Pin a version for `install.sh` (default `latest`). |
| `DO_NOT_TRACK=1` | Disable anonymous telemetry. |
| `AIDX_TELEMETRY_DISABLED=1` | Disable anonymous telemetry. |

### Telemetry
Anonymous, **opt-in** usage telemetry (which command ran, success/failure, version,
OS) helps prioritise fixes. It is off on dev builds and honours `DO_NOT_TRACK=1`.

---

## Dependencies

**Runtime:** none. `aidx` ships as a single statically-linked binary (CGO disabled,
pure-Go SQLite driver) — no Python, Node, or shared libraries required.

**To build from source:** Go 1.25+. All Go module dependencies are vendored through
`go.mod`/`go.sum` and fetched automatically. Notable ones:

- [`spf13/cobra`](https://github.com/spf13/cobra) + [`spf13/viper`](https://github.com/spf13/viper) — CLI framework & config
- [`rs/zerolog`](https://github.com/rs/zerolog) — logging
- [`logrusorgru/aurora`](https://github.com/logrusorgru/aurora) — terminal colors
- [`modernc.org/sqlite`](https://gitlab.com/cznic/sqlite) — pure-Go SQLite (reads Codex DB)
- [`creativeprojects/go-selfupdate`](https://github.com/creativeprojects/go-selfupdate) — `aidx update`
- [`posthog/posthog-go`](https://github.com/posthog/posthog-go) — opt-in telemetry

**Optional build tooling** (invoked via `go run`, nothing to install globally):
[GoReleaser](https://goreleaser.com) and [golangci-lint](https://golangci-lint.run).

---

## Development

```bash
make build              # build ./aidx with version ldflags
make install            # build + copy to ~/.local/bin
make test               # go test ./... with coverage
make lint               # golangci-lint
make lint-fix           # golangci-lint --fix
make release-snapshot   # local GoReleaser dry run (no publish)
```

Run a dev build without installing:

```bash
go run . status
```

---

## Releasing

Releases are fully automated by GoReleaser via GitHub Actions. To cut a release,
push a semver tag:

```bash
git tag v0.1.0
git push origin v0.1.0
```

The [`Release`](.github/workflows/release.yml) workflow builds binaries for
macOS, Linux, and Windows (amd64 + arm64), generates checksums and a changelog from
conventional-commit messages, and publishes a GitHub Release with `install.sh`
attached. The [`CI`](.github/workflows/ci.yml) workflow builds, tests, and lints
every push and PR.

---

## License

TBD.

# Rex Board

[简体中文](README.zh-CN.md) · [User guide](docs/guide.md) · [HTTP API](docs/api.md) · [Roadmap](ROADMAP.md)

Rex Board is a SQLite-backed task board inside Rex. Group tasks by project, track subtasks and blockers, and jump between cards and linked Codex, Agy, Pi or OpenCode sessions. The board follows your Rex theme.

## Quick start

On the Rex Server host, install Go 1.27.4 or later, a C compiler for SQLite, and `curl`. The Lua block has been tested with Rex Server `1.1.0-preview.3` (API 65). Run the following commands from the repository root.

### 1. Start the service

```bash
go run ./cmd/rex-boardd
```

Keep it running. The defaults are `127.0.0.1:4318` and `data/rex-board.sqlite`. Use `-addr` and `-db` to change them.

### 2. Install the Rex block

In another terminal, copy the plugin into your Rex configuration directory.

```bash
config_file="${REX_CONFIG:-${XDG_CONFIG_HOME:-$HOME/.config}/rex/init.lua}"
config_dir="$(dirname "$config_file")"
mkdir -p "$config_dir/rex-board"
cp plugin/rex-board.lua "$config_dir/"
cp plugin/rex-board/*.lua "$config_dir/rex-board/"
```

Add these lines once to the `init.lua` file named by `$config_file`.

```lua
rex.plugin { name = "rex-board", module = "rex-board" }
require("rex-board.shortcuts").register()
```

### 3. Open the board

Run this in the Rex session where you want the new tab.

```bash
rex config check
rex config reload
rex do -e 'return rex.session.new_window{
  window_label = "Rex Board",
  layout = rex.layout.block{ flavor = "com.fzdwx.rex-board.board" }
}'
```

Press **N** to create a task, **Enter** to see details, **P** to filter projects, and **J** to jump to a linked session. **H** opens all actions and **L** switches languages.

## Connect an agent

On the agent host, run `go install ./cmd/rex-board` from the repository root. With the installed binary on your `PATH`, run `rex-board context` inside a Codex, Agy, Pi or OpenCode session to register its terminal. Set `REX_BOARD_URL` if the service runs elsewhere.

See the [user guide](docs/guide.md) for the agent CLI, session sidebar, Mac clipboard, attachments, and upgrades.

## License

[MITNC-1.0 · MIT + NO CLAUDE](LICENSE). This source-available license permits commercial use and excludes Anthropic and the other parties defined in Section 2.

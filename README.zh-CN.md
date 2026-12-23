# Rex Board

[English](README.md) · [使用指南](docs/guide.zh-CN.md) · [HTTP API](docs/api.zh-CN.md) · [路线图](ROADMAP.zh-CN.md)

Rex Board 是运行在 Rex 里的 SQLite 任务看板。你可以按项目筛选任务，跟踪子任务和阻塞关系，在卡片与关联的 Codex、Agy、Pi 或 OpenCode 会话之间跳转。界面自动跟随 Rex 主题。

## 快速开始

在运行 Rex Server 的机器上准备 Go 1.27.4 或更高版本、编译 SQLite 所需的 C 编译器和 `curl`。Lua 插件已在 Rex Server `1.1.0-preview.3`（API 65）验证。以下命令均在仓库根目录执行。

### 1. 启动服务

```bash
go run ./cmd/rex-boardd
```

保持服务运行。默认监听 `127.0.0.1:4318`，数据库位于 `data/rex-board.sqlite`。可用 `-addr` 和 `-db` 修改。

### 2. 安装 Rex 插件

在另一个终端把插件复制到 Rex 配置目录。

```bash
config_file="${REX_CONFIG:-${XDG_CONFIG_HOME:-$HOME/.config}/rex/init.lua}"
config_dir="$(dirname "$config_file")"
mkdir -p "$config_dir/rex-board"
cp plugin/rex-board.lua "$config_dir/"
cp plugin/rex-board/*.lua "$config_dir/rex-board/"
```

在 `$config_file` 指向的 `init.lua` 中添加以下两行，只需注册一次。

```lua
rex.plugin { name = "rex-board", module = "rex-board" }
require("rex-board.shortcuts").register()
```

### 3. 打开看板

在目标 Rex 会话中检查并重载配置，打开新的看板标签页。

```bash
rex config check
rex config reload
rex do -e 'return rex.session.new_window{
  window_label = "Rex Board",
  layout = rex.layout.block{ flavor = "com.fzdwx.rex-board.board" }
}'
```

按 **N** 新建任务，**Enter** 查看详情，**P** 筛选项目，**J** 跳转到关联会话。按 **H** 打开操作菜单，**L** 切换语言。

## 接入 Agent

在运行 Agent 的机器上，从仓库根目录执行 `go install ./cmd/rex-board`，将安装目录加入 `PATH`。在 Codex、Agy、Pi 或 OpenCode 会话中运行 `rex-board context` 登记当前终端。连接远程看板时，用 `REX_BOARD_URL` 指定服务地址。

Agent 命令、会话侧栏、Mac 剪贴板、附件和升级步骤见[使用指南](docs/guide.zh-CN.md)。

## 许可证

[MITNC-1.0 · MIT + NO CLAUDE](LICENSE)。该源码可用许可允许商业使用，授权范围排除 Anthropic 及第 2 条列出的其他主体。

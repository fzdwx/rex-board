# Rex Board

Rex 看板系统的独立服务，从零开始实现。

项目目标是为 Rex Block Plugin 提供一个以 SQLite 为中心的数据服务，逐步支持看板、任务、评论、依赖、附件和实时同步。

任务执行记录保留三层关联。一个任务可以有多次 `task_run`，每次执行绑定一个具体的 `agent_runtime` 和一个 `runtime_session`。这样可以从看板任务追溯到实际使用的 agent、执行环境、provider session，以及后续恢复执行所需的 provider session ID。

当前支持两种 runtime provider。

- `codex` 使用 Codex CLI 的 `exec` 和 `resume` 工作流
- `agy` 使用 Google Antigravity CLI 的 headless prompt 和 conversation resume 工作流

## 看板

Rex Board 用 Rex 的 `rex.block_type` 和 `rex.tui` 在标签页里绘制看板。宽屏并排显示四栏，小分屏可切换当前列。点击卡片或按 Enter 查看完整描述、每次执行使用的 runtime、会话 ID、指令、结果和错误。

Agent 建卡后按任务进度进入「待办」「进行中」「待验收」「已完成」。验收通过由用户决定。兼容早期仅有执行记录的任务，这类卡片沿用最新一次 Run 归列。看板每 5 秒读取一次服务端数据，断开连接时显示上一次成功同步的数据。

| 操作 | 快捷键 |
| --- | --- |
| 选择列 | ← / → 或 Tab / Shift+Tab |
| 选择任务 | ↑ / ↓，也可用鼠标滚轮 |
| 新建任务 | N，Tab 切换标题和描述，Enter 保存 |
| 搜索标题、描述、任务 ID、Agent 或会话 ID | / 或 Ctrl+F，Enter 保留筛选，Esc 取消或清除 |
| 查看任务详情 | Enter，↑ / ↓ 滚动，Y 复制任务 ID，Esc 返回 |
| 待确认草稿 | D 打开，↑ ↓ 选择，Enter 建卡，X 放弃 |
| 验收通过 | 在待验收任务详情里按 A |
| 刷新数据 | R |
| 切换浅色和深色主题 | T |

## 运行

```bash
go run ./cmd/rex-boardd
```

默认监听 `127.0.0.1:4318`，SQLite 文件默认写入 `data/rex-board.sqlite`。可以使用 `-addr` 和 `-db` 修改地址与数据库路径。

```bash
curl http://127.0.0.1:4318/healthz
```

## 安装 Lua Block

在运行 Rex Server 的机器上安装。已在 Rex Server `1.1.0-preview.2`（API 64）验证，需要服务端能执行 `curl`。从仓库根目录复制入口和模块到 `init.lua` 所在目录。

```bash
config_file="${REX_CONFIG:-${XDG_CONFIG_HOME:-$HOME/.config}/rex/init.lua}"
config_dir="$(dirname "$config_file")"
mkdir -p "$config_dir/rex-board"
cp plugin/rex-board.lua "$config_dir/"
cp plugin/rex-board/*.lua "$config_dir/rex-board/"
```

在 `init.lua` 加入下面的配置。从旧 Go 插件迁移时，替换同名的 `command` 注册段。两个版本使用相同的 creator 和 flavor，只启用一个实现。

```lua
rex.plugin {
  name = "rex-board",
  module = "rex-board"
}
```

检查配置并热加载。已有的 Rex Board 标签页会就地恢复，保留 `api_url`。Lua 版本还会记住当前列、选中的任务和主题。

```bash
rex config check
rex config reload
rex block types --json
```

首次使用时，在目标会话中打开一个独立标签页。

```bash
rex do -e 'return rex.session.new_window{
  window_label = "Rex Board UI",
  layout = rex.layout.block{ flavor = "com.fzdwx.rex-board.board" }
}'
```

如需在当前窗口分屏，或连接另一个服务，可用 `rex block new`。

```bash
rex block new com.fzdwx.rex-board.board '{"api_url":"http://127.0.0.1:4318"}' --json
```

使用 `rex block ls --json` 查到 Block ID 后可以检查插件版本、后端地址和任务快照。`board` 与 `snapshot` 均返回 `GET /api/board` 的完整数据。

```bash
rex block call -b BLOCK_ID ping '{}'
rex block call -b BLOCK_ID status '{}'
rex block call -b BLOCK_ID snapshot '{}'
rex capture -b BLOCK_ID --trim
```

## Agent 按需读写看板

在运行 Agent 的机器安装命令行和配套 Skill，确保命令在 PATH 中。服务端和插件需同时更新。

```bash
go build -o ~/.local/bin/rex-board ./cmd/rex-board
mkdir -p ~/.agents/skills
cp -R skills/rex-board ~/.agents/skills/
```

Agent 自行决定何时调用 CLI 或 HTTP API。看板保存并展示收到的任务、草稿、进度和结果。CLI 默认访问本机 4318 端口，可用 `REX_BOARD_URL` 指定服务。

| 操作 | CLI |
| --- | --- |
| 查询会话与任务 | `rex-board context`、`rex-board list` |
| 直接创建任务 | `rex-board create fix-search "修复搜索" "验证中文关键字匹配"` |
| 仅提交草稿 | `rex-board draft search-idea "增加拼音搜索"` |
| 确认或放弃草稿 | `rex-board confirm DRAFT_ID`、`rex-board discard DRAFT_ID` |
| 更新已有卡片 | `rex-board progress TASK_ID "已定位问题"` |
| 提交结果供验收 | `rex-board review TASK_ID "已修复，回归测试通过"` |

`create` 和 `draft` 调用 `POST /api/tracking/intake`，传入 `session_id`、`request_id`、`title` 和可选的 `description`。提交草稿时额外传入 `"draft": true`。同一会话内的请求键唯一，重试返回原记录。兼容命令 `track` 优先返回当前 Run 的任务，独立使用时等价于 `create`。

Agent 也可以直接用已有任务 ID 提交进度或结果。服务通过 `POST /api/tasks/{taskID}/updates` 接收 `session_id`、`state`（`in_progress` 或 `review`）和 `message`，按提交的会话记录历史。验收通过后任务进入已完成。

命令读取 `CODEX_THREAD_ID` 或 `ANTIGRAVITY_CONVERSATION_ID`，也可显式指定 `--provider codex --thread THREAD_ID`。默认按主机和 Provider 注册本地 Runtime，`--runtime ID` 可指定已有 Runtime。一个会话可以处理多张任务卡，同一需求重试时复用请求键、标题和描述。执行 `rex-board --help` 查看全部命令。

## Agent 接入

其他 agent 通过 `rex-boardd` 的 HTTP API 使用看板，不需要直接访问 SQLite，也不需要调用 Rex Block Plugin。默认服务地址是 `http://127.0.0.1:4318`。

先注册 agent 可以使用的 runtime。`id` 建议由调用方稳定生成，这样同一个 runtime 重启后会更新原记录。

```bash
curl -X POST http://127.0.0.1:4318/api/runtimes \
  -H 'Content-Type: application/json' \
  -d '{
    "id": "runtime:codex:mac-mini",
    "provider": "codex",
    "name": "Codex on Mac mini",
    "executable": "codex",
    "version": "1.0.0",
    "workspace": "/Users/me/workspace",
    "host": "mac-mini",
    "capabilities": {
      "resume": true,
      "json_events": true
    }
  }'
```

注册 Agy runtime 时使用相同接口，把 `provider` 改成 `agy`，并把 `executable` 改成 `agy`。

创建任务并启动一次执行。

```bash
task_id=$(curl -s -X POST http://127.0.0.1:4318/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "title": "实现用户登录",
    "description": "完成登录接口、会话保存和测试"
  }' | jq -r .id)

curl -X POST "http://127.0.0.1:4318/api/tasks/$task_id/runs" \
  -H 'Content-Type: application/json' \
  -d '{
    "runtime_id": "runtime:codex:mac-mini",
    "prompt": "实现用户登录功能，并运行相关测试"
  }'
```

服务会根据 runtime provider 启动对应 CLI。Codex 使用 `codex exec --json`，Agy 使用 `agy -p PROMPT --output-format json`。命令输出会逐条保存为 run event，看板会自动显示任务、执行状态、runtime 和 session。

查询执行状态和事件时使用 run 返回的 `id`。

```bash
curl http://127.0.0.1:4318/api/runs/RUN_ID
curl http://127.0.0.1:4318/api/runs/RUN_ID/events
```

一次执行结束后，服务会从 JSONL 输出中提取 provider session ID，并创建或更新 runtime session。查询某个 runtime 的 session。

```bash
curl 'http://127.0.0.1:4318/api/sessions?runtime_id=runtime:codex:mac-mini'
```

这里有两个 session ID。`session_id` 是 Rex Board SQLite 中的内部 ID，后续恢复执行时传给 `POST /api/tasks/{taskID}/runs`。`provider_session_id` 是 Codex thread ID 或 Agy conversation ID，由服务内部传给对应 CLI。

复用已有的 Rex Board session。

```bash
curl -X POST "http://127.0.0.1:4318/api/tasks/$task_id/runs" \
  -H 'Content-Type: application/json' \
  -d '{
    "runtime_id": "runtime:codex:mac-mini",
    "session_id": "SESSION_ID",
    "prompt": "继续处理登录测试失败的问题"
  }'
```

恢复时 Codex 使用 `codex exec resume PROVIDER_SESSION_ID --json`，Agy 使用 `agy --conversation PROVIDER_SESSION_ID -p PROMPT --output-format json`。

看板完整数据可以通过一个接口读取。

```bash
curl http://127.0.0.1:4318/api/board
```

任务执行状态包括 `queued`、`running`、`success`、`failed` 和 `canceled`。取消仍在运行的任务。

```bash
curl -X POST http://127.0.0.1:4318/api/runs/RUN_ID/cancel
```

`rex-boardd` 默认只监听 `127.0.0.1`。如果 agent 在另一台机器，需要让服务监听可达地址，例如 `go run ./cmd/rex-boardd -addr 0.0.0.0:4318`，并在网络入口增加访问控制。当前服务没有内置认证层。

执行请求会在 `rex-boardd` 所在机器启动 runtime 的 CLI，并使用 runtime 记录的 `workspace`。`host` 字段用于标记 runtime 所属机器，当前不会自动通过 SSH 或 Rex 把执行转发到远端机器。要让另一台机器上的 agent 实际执行任务，需要在那台机器运行 `rex-boardd`，或者让它把执行结果通过 HTTP API 写入当前看板。

## 旧版 Go 插件

使用只支持外部进程 Block 的 Rex 版本时，可构建原来的只读终端看板。

```bash
go build -o bin/rex-board-plugin ./cmd/rex-board-plugin
```

在 Rex 的 `init.lua` 中注册插件。`command` 使用绝对路径。

```lua
rex.plugin {
  name = "rex-board",
  command = {
    "/absolute/path/to/rex-board/bin/rex-board-plugin"
  }
}
```

## 验证

Lua 集成测试使用独立的 Rex socket、临时 SQLite 和 HTTP 服务，验证中文输入、任务创建、按最新执行归列、搜索和窗口缩放。

```bash
go test ./...
go test -tags rex_integration ./internal/rexplugin -run TestLuaBoard -count=1
```

## 目录结构

```text
cmd/rex-boardd/   服务入口
plugin/           Rex Lua 看板入口和模块
data/             本地 SQLite 数据文件目录
```

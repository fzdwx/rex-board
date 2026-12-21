# Rex Board

Rex 看板系统的独立服务，从零开始实现。

项目目标是为 Rex Block Plugin 提供一个以 SQLite 为中心的数据服务，逐步支持看板、任务、评论、依赖、附件和实时同步。

任务执行记录保留三层关联。一个任务可以有多次 `task_run`，每次执行绑定一个具体的 `agent_runtime` 和一个 `runtime_session`。这样可以从看板任务追溯到实际使用的 agent、执行环境、provider session，以及后续恢复执行所需的 provider session ID。

当前支持两种 runtime provider。

- `codex` 使用 Codex CLI 的 `exec` 和 `resume` 工作流
- `agy` 使用 Google Antigravity CLI 的 headless prompt 和 conversation resume 工作流

## 当前状态

仓库目前包含一个 Go HTTP 服务、SQLite schema、runtime/session 数据模型、Codex/Agy command adapter 和可被 Rex 直接加载的 Block Plugin。

Block Plugin 的 creator 是 `com.fzdwx.rex-board`，flavor 是 `com.fzdwx.rex-board.board`。它实现了 Rex 的 JSONL 插件控制协议，支持 block 创建、恢复、事件 ack、heartbeat、调用、快照和关闭。Block 的 `snapshot`、`board` 方法会读取 `rex-boardd` 的 `/api/board`，返回任务、运行记录、agent runtime 和 runtime session。

当前 flavor 同时提供控制面和 Rex terminal UI。Rex 打开 block 的 terminal stream 后，插件通过 Rex plugin data endpoint 持续发送看板终端画面。画面包含任务状态、关联的 runtime 和 provider session。

插件会把 block options 写入 Rex 提供的 snapshot 目录，并在 block restore 时读取。这样 block 重启后仍能使用原来的 `api_url` 配置。

## 运行

```bash
go run ./cmd/rex-boardd
```

默认监听 `127.0.0.1:4318`，SQLite 文件默认写入 `data/rex-board.sqlite`。可以使用 `-addr` 和 `-db` 修改地址与数据库路径。

```bash
curl http://127.0.0.1:4318/healthz
```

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

构建 Rex 插件。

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

重启 Rex server 后，可以检查 creator 并创建 block。

```bash
rex block types --json
rex block new com.fzdwx.rex-board.board --json
rex block call -b BLOCK_ID snapshot '{}'
rex capture -b BLOCK_ID --trim --unwrap
```

## 目录结构

```text
cmd/rex-boardd/   服务入口
data/             本地 SQLite 数据文件目录
```

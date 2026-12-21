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

# Rex Board

Rex 看板系统的独立服务，从零开始实现。

项目目标是为 Rex Block Plugin 提供一个以 SQLite 为中心的数据服务，逐步支持看板、任务、评论、依赖、附件和实时同步。

任务执行记录保留三层关联。一个任务可以有多次 `task_run`，每次执行绑定一个具体的 `agent_runtime` 和一个 `runtime_session`。这样可以从看板任务追溯到实际使用的 agent、执行环境、provider session，以及后续恢复执行所需的 provider session ID。

当前支持两种 runtime provider。

- `codex` 使用 Codex CLI 的 `exec` 和 `resume` 工作流
- `agy` 使用 Google Antigravity CLI 的 headless prompt 和 conversation resume 工作流

## 当前状态

仓库目前包含一个 Go HTTP 服务、SQLite schema、runtime/session 数据模型和 Codex/Agy command adapter。REST API、WebSocket 同步以及 Rex Block Plugin 将在后续迭代中逐步加入。

## 运行

```bash
go run ./cmd/rex-boardd
```

默认监听 `127.0.0.1:4318`，SQLite 文件默认写入 `data/rex-board.sqlite`。可以使用 `-addr` 和 `-db` 修改地址与数据库路径。

```bash
curl http://127.0.0.1:4318/healthz
```

## 目录结构

```text
cmd/rex-boardd/   服务入口
data/             本地 SQLite 数据文件目录
```

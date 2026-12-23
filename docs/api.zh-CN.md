# Rex Board HTTP API

[返回首页](../README.zh-CN.md) · [English](api.md)

Agent 可以直接向 `rex-boardd` 发送请求。下面的示例使用默认服务地址、`curl` 和 `jq`。

## 从已有 Agent 会话提交进度

使用 `Content-Type: application/json` 发送 JSON。一个会话可以提交多个任务，多个会话也可以更新同一张任务卡。

| POST 接口 | 请求与结果 |
| --- | --- |
| `/api/tracking/context` | 传入 `provider`（`codex`、`agy`、`pi` 或 `opencode`）和 `provider_session_id`，可选传入 `runtime_id`、`host`、`workspace`。后续请求使用返回的 `session_id`。 |
| `/api/tracking/intake` | 传入 `session_id`、`request_id`、`title` 和可选的 `description`。提交草稿时额外传入 `"draft": true`。同一会话内使用相同请求键和内容重试可取回原记录。 |
| `/api/tracking/drafts/{id}` | 将 `state` 设为 `created` 确认建卡，或设为 `discarded` 放弃草稿。 |
| `/api/tasks/{taskID}/updates` | 传入 `session_id`、`state`（`in_progress`、`blocked` 或 `in_review`）和 `message`。提交验收需附上结果。旧输入 `review` 会转成 `in_review`。 |

读取完整看板，包括任务、草稿、运行环境和会话。

```bash
curl http://127.0.0.1:4318/api/board
```

## 项目

`POST /api/tasks` 和 `POST /api/tracking/intake` 接受可选的 `project` 字符串。确认草稿时，任务继承草稿的项目名。名称区分大小写，首尾空白会被去除，连续空白合并为一个空格。同一会话中使用相同请求键、不同项目名重试时返回 HTTP 409。

用 `GET /api/board?project=Mobile` 筛选任务与草稿，或用 `GET /api/tasks?project=Mobile` 只查询任务。省略参数时返回全部项目，`?project=` 仅返回未分组项。运行环境和会话列表涵盖整个看板。

向 `POST /api/tasks/{taskID}/project` 发送 `{"project":"Mobile"}` 可以修改任务项目，发送 `{"project":""}` 可以清空。任务 ID、执行记录以及会话历史都会保留。

## 0.12 看板与任务管理

用 `GET /api/boards` 列出看板，向 `POST /api/boards` 提交 `{"value":"发布计划"}` 创建看板。调用 `POST /api/tasks` 时可指定 `board_id`。Agent 提交或确认草稿创建的任务归入 `default`。查询 `GET /api/board` 和 `GET /api/tasks` 时可按 `board_id` 筛选，`archived=true` 仅返回归档任务，`archived=all` 返回全部。

GET `/api/tasks/{taskID}` 返回任务、进度、执行、会话、关系、活动和附件。操作时传当前 `revision`。版本冲突、循环依赖或手动推进父任务返回 409。

按 `activity[].kind == "comment"` 筛选评论，结果按新到旧排列。`text` 是当前正文，`created_at` 是发布时间，`actor` 和 `session_id` 在有记录时标明来源。将 `attachments[].comment_id` 与评论的 `id` 匹配即可找到随评论发布的文件，纯附件评论的正文可以为空。下载时使用附件自身的 `id`。

固定状态按 `todo, in_progress, in_review, blocked, done, backlog, cancelled` 排列。新建任务和子任务可传 `column_id`，允许 `todo` 或 `backlog`。默认前置在待验收时满足，关系传 `require_done: true` 可要求完成。父任务按子任务汇总，取消会递归取消未完成后代。

| POST 接口 | JSON 字段 |
| --- | --- |
| `/api/boards/{boardID}/actions` | 用 `rename` 和 `value` 重命名看板。 |
| `/api/tasks/{taskID}/upload-window` | 传 `locale`，返回仅供当前任务使用的临时上传窗口 `url` 和 `upload_id`。 |
| `/api/tasks/{taskID}/actions` | `edit` 支持 `title`、`description`、`priority`（P0～P3）、`labels`（字符串）、`project` 和 `due`（YYYY-MM-DD）。省略的字段保留原值，空字符串可清空可选字段。 |
| 同一任务接口 | `move` 的 `id` 是目标列 ID，可用 `value` 指定目标看板 ID，用 `before` 指定插入位置的任务 ID。省略 `before` 时移至列末。用 `archive` 和 `restore` 归档及恢复。 |
| 同一任务接口 | `link` 传入会话记录 `id` 和角色 `kind`（`origin`、`executor`、`reviewer` 或 `related`）。`unlink` 传入会话 `id`。 |
| 同一任务接口 | `subtask` 用 `value` 传入子任务标题，可选 `description` 和前置任务的内部 `id`。在同一个事务内创建任务、继承父任务看板和项目并写入关系。返回更新后的父任务。 |
| 同一任务接口 | `relate`、`unrelate` 传入另一张卡的 `id`。从当前任务的角度指定 `kind`，可填 `parent`、`child`、`blocks`、`blocked_by` 或 `related`。每张卡最多有一个父任务，前置未满足时看板暂停启动执行，仍可手动推进。 |
| 同一任务接口 | `comment` 接受 `value` 和可选附件 ID 数组 `attachments`。用 `session_id` 标识 Agent，界面传 `actor: "user"`。编辑或删除需传评论 `id`。待验收任务用 `return` 加 `value` 退回或用 `accept` 通过。 |
| `/api/sessions/{sessionID}/block` | 用 `{"block_id":"block:UUID"}` 登记终端。也可在 `POST /api/tracking/context` 中传入 `block_id`。 |

向 `POST /api/tasks/{taskID}/attachments?revision=N&name=FILE` 发送二进制内容，文件名按 URL 编码。若使用 Base64，请加 `Content-Transfer-Encoding: base64` 请求头。解码后大小上限为 32 MiB。用 `GET /api/tasks/{taskID}/attachments/{fileID}` 下载。删除时在下载路径后加 `/delete`，用 POST 发送 `{"revision":N}`。

```bash
base=http://127.0.0.1:4318
revision=$(curl -fsS "$base/api/tasks/$task_id" | jq -r .revision)
curl -fsS "$base/api/tasks/$task_id/actions" -H 'Content-Type: application/json' \
  -d "$(jq -n --argjson rev "$revision" '{action:"edit", revision:$rev, priority:"P1"}')"
```

## 注册运行环境

使用稳定的 ID 可以在重启后更新同一条 Runtime 记录。`workspace` 填写服务端机器上已有的目录。注册其他运行环境时，按实际环境修改 ID 和名称，`provider` 可选 `agy`、`pi` 或 `opencode`，`executable` 填相应的命令或绝对路径。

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

## 启动执行并查询记录

创建任务并使用返回的 ID 在指定 Runtime 上发起执行。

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

服务会调用 `codex exec --json`、`agy -p PROMPT --output-format json`、`pi --mode json -p` 或 `opencode run --standalone --format json`，将输出逐条保存为执行事件。看板启动 OpenCode 时需要支持 `--standalone` 的版本，让 Shell 工具继承本次执行的环境。用返回的执行 ID 替换 `RUN_ID`。

```bash
curl http://127.0.0.1:4318/api/runs/RUN_ID
curl http://127.0.0.1:4318/api/runs/RUN_ID/events
```

## 恢复会话

CLI 返回 Provider 会话 ID 后，服务会创建或更新对应的 Runtime 会话。按运行环境查询会话列表。

```bash
curl 'http://127.0.0.1:4318/api/sessions?runtime_id=runtime:codex:mac-mini'
```

下次执行时，将会话记录的内部 `id` 填入 `session_id`。Pi 和 OpenCode 使用 `--session PROVIDER_SESSION_ID` 在运行环境的工作目录中恢复会话。对于 Codex 和 Agy，`provider_session_id` 保存 thread ID 或 conversation ID，服务将它传给 `codex exec resume PROVIDER_SESSION_ID --json` 或 `agy --conversation PROVIDER_SESSION_ID -p PROMPT --output-format json`。

```bash
curl -X POST "http://127.0.0.1:4318/api/tasks/$task_id/runs" \
  -H 'Content-Type: application/json' \
  -d '{
    "runtime_id": "runtime:codex:mac-mini",
    "session_id": "SESSION_ID",
    "prompt": "继续处理登录测试失败的问题"
  }'
```

## 取消执行

执行状态包括 `queued`、`running`、`success`、`failed` 和 `canceled`。可用下面的命令取消仍在运行的任务。

```bash
curl -X POST http://127.0.0.1:4318/api/runs/RUN_ID/cancel
```

## 执行主机与网络访问

服务在本机启动 Runtime 的 CLI，使用配置的工作目录。`host` 字段用于标记所属机器。如需远程执行，可在目标机器运行 `rex-boardd`，或者由已有 Agent 通过 HTTP 提交结果。

`rex-boardd` 默认只监听本机回环地址。当前 API 没有内置认证。使用 `-addr 0.0.0.0:4318` 等设置让其他机器访问时，请在网络入口限制访问。

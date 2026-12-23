# Rex Board HTTP API

[README](../README.md) · [简体中文](api.zh-CN.md)

Agents can send work directly to `rex-boardd`. The examples assume the default service address, `curl` and `jq`.

## Report work from an existing agent session

Send JSON with `Content-Type: application/json`. A session can submit multiple tasks, and different sessions can post updates to the same task.

| POST endpoint | Request and result |
| --- | --- |
| `/api/tracking/context` | Send `provider` (`codex`, `agy`, `pi` or `opencode`) and `provider_session_id`. Optionally specify `runtime_id`, `host` and `workspace`. Use the returned `session_id` in subsequent requests. |
| `/api/tracking/intake` | Send `session_id`, `request_id`, `title` and an optional `description`. Add `"draft": true` to submit a draft. Retry with the same request key and content within the same session to retrieve the original record. |
| `/api/tracking/drafts/{id}` | Set `state` to `created` to create the task or `discarded` to dismiss the draft. |
| `/api/tasks/{taskID}/updates` | Send `session_id`, `state` (`in_progress`, `blocked` or `in_review`) and `message`. Include a result for review. Legacy `review` input maps to `in_review`. |

Fetch the full board, including tasks, drafts, runtimes and sessions.

```bash
curl http://127.0.0.1:4318/api/board
```

## Projects

Send an optional `project` string in `POST /api/tasks` or `POST /api/tracking/intake`. Drafts carry the name into the task on confirmation. Names are case-sensitive and whitespace is normalized. Retrying an intake with a different project for the same session and request key returns HTTP 409.

Use `GET /api/board?project=Mobile` for matching tasks and drafts or `GET /api/tasks?project=Mobile` for tasks alone. Omit the parameter for all projects. Use `?project=` for ungrouped items. Runtime and session lists cover the entire board.

Send `{"project":"Mobile"}` to `POST /api/tasks/{taskID}/project` to move a task. Send `{"project":""}` to clear it. The operation preserves the task ID, runs and session history.

## Board and task management in 0.12

Read `GET /api/boards` or create a board with `POST /api/boards` and `{"value":"Release"}`. Send `board_id` when creating a task through `POST /api/tasks`. Agent intake and confirmed drafts start on `default`. Filter `GET /api/board` or `GET /api/tasks` by `board_id`. Use `archived=true` for archived tasks alone or `archived=all` for both.

Read `GET /api/tasks/{taskID}` for updates, runs, links, relationships, activity and attachments. Send the latest `revision` for actions. Stale revisions, cycles and manual parent transitions return 409.

Filter `activity` by `kind == "comment"` for comments in newest-first order. Each entry has the current `text`, original `created_at`, and attribution (`actor`, `session_id`) when available. Match `attachments[].comment_id` to the comment's `id`, including entries with empty text. Use the attachment's own `id` to download it.

Columns follow `todo, in_progress, in_review, blocked, done, backlog, cancelled`. Create tasks and subtasks with `column_id` set to `todo` or `backlog`. Dependencies allow review by default. Send `require_done: true` to require completion. Parents follow their children. Cancelling a parent recursively cancels unfinished descendants.

| POST endpoint | JSON fields |
| --- | --- |
| `/api/boards/{boardID}/actions` | Use `rename` with the new board name in `value`. |
| `/api/tasks/{taskID}/upload-window` | Send `locale` for a temporary task-specific upload `url` and `upload_id`. |
| `/api/tasks/{taskID}/actions` | `edit` accepts any of `title`, `description`, `priority` (P0–P3), `labels` (string), `project`, `due` (YYYY-MM-DD). Omit fields to keep them. Use an empty string to clear optional fields. |
| Same task endpoint | `move` takes the column `id`, optional destination board ID in `value`, and optional task ID in `before`. Omitting `before` appends the card. `archive` and `restore` preserve history. |
| Same task endpoint | `link` requires a session record `id` and `kind` of `origin`, `executor`, `reviewer` or `related`. `unlink` takes its `id`. |
| Same task endpoint | `subtask` takes a title in `value`, optional `description` and an optional prerequisite task’s internal `id`. Creates a task on the parent’s board and project and links the tasks in one transaction. Returns the updated parent. |
| Same task endpoint | `relate` and `unrelate` take the other task’s `id`. The subject is the current task. Use `parent`, `child`, `blocks`, `blocked_by` or `related` for `kind`. A card can have one parent. Unmet dependencies prevent board-launched runs. Manual progress can still be recorded. |
| Same task endpoint | `comment` accepts `value` and an optional array of file IDs in `attachments`. Identify an agent with `session_id`. The UI sends `actor: "user"`. Edit and delete require the comment activity `id`. Use `return` with feedback in `value` or `accept` during review. |
| `/api/sessions/{sessionID}/block` | Send `{"block_id":"block:UUID"}` to register a terminal. `POST /api/tracking/context` also accepts `block_id`. |

Upload raw bytes to `POST /api/tasks/{taskID}/attachments?revision=N&name=FILE` with the file name URL-encoded. Send `Content-Transfer-Encoding: base64` for a base64 body. Maximum decoded size is 32 MiB. Read bytes with `GET /api/tasks/{taskID}/attachments/{fileID}`. To remove a file, POST `{"revision":N}` to the same path with `/delete` appended.

```bash
base=http://127.0.0.1:4318
revision=$(curl -fsS "$base/api/tasks/$task_id" | jq -r .revision)
curl -fsS "$base/api/tasks/$task_id/actions" -H 'Content-Type: application/json' \
  -d "$(jq -n --argjson rev "$revision" '{action:"edit", revision:$rev, priority:"P1"}')"
```

## Register a runtime

Use a stable ID to update the same runtime across restarts. Set `workspace` to an existing directory on the service host. For Agy, Pi or OpenCode, change the ID, name, `provider` and `executable` to match that runtime.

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

## Start and inspect a run

Create a task and use its ID to start a run on the registered runtime.

```bash
task_id=$(curl -s -X POST http://127.0.0.1:4318/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "title": "Implement sign-in",
    "description": "Add the sign-in endpoint, persist sessions and write tests"
  }' | jq -r .id)

curl -X POST "http://127.0.0.1:4318/api/tasks/$task_id/runs" \
  -H 'Content-Type: application/json' \
  -d '{
    "runtime_id": "runtime:codex:mac-mini",
    "prompt": "Implement sign-in and run the tests"
  }'
```

The service records output from `codex exec --json`, `agy -p PROMPT --output-format json`, `pi --mode json -p` or `opencode run --standalone --format json`. OpenCode needs a version supporting `--standalone` so shell tools inherit the current run’s environment. Replace `RUN_ID` with the returned run ID.

```bash
curl http://127.0.0.1:4318/api/runs/RUN_ID
curl http://127.0.0.1:4318/api/runs/RUN_ID/events
```

## Resume a session

When the CLI returns a provider session ID, the service creates or updates the corresponding runtime session. List sessions for the runtime.

```bash
curl 'http://127.0.0.1:4318/api/sessions?runtime_id=runtime:codex:mac-mini'
```

Use the session record’s internal `id` as `session_id` when starting another run. Pi and OpenCode resume with `--session PROVIDER_SESSION_ID` in the runtime workspace. For Codex and Agy, `provider_session_id` holds the thread or conversation ID. The service passes it to `codex exec resume PROVIDER_SESSION_ID --json` or `agy --conversation PROVIDER_SESSION_ID -p PROMPT --output-format json`.

```bash
curl -X POST "http://127.0.0.1:4318/api/tasks/$task_id/runs" \
  -H 'Content-Type: application/json' \
  -d '{
    "runtime_id": "runtime:codex:mac-mini",
    "session_id": "SESSION_ID",
    "prompt": "Continue debugging the sign-in test failure"
  }'
```

## Cancel an active run

Run states are `queued`, `running`, `success`, `failed` and `canceled`.

```bash
curl -X POST http://127.0.0.1:4318/api/runs/RUN_ID/cancel
```

## Hosts and network access

The service executes the runtime CLI locally using its configured workspace. The `host` field identifies the machine. For remote execution, run `rex-boardd` on the target machine or have an existing agent report its results over HTTP.

The default listener is loopback only. The API has no built-in authentication. When exposing it to another machine with a setting such as `-addr 0.0.0.0:4318`, restrict access at the network boundary.

---
name: rex-board
description: Read or write Rex Board tasks, drafts, session links, progress and results when an agent chooses to use the board or the user requests a board operation.
---

# Rex Board

Choose the operations that fit the conversation. Commands return JSON. Use `rex-board --help` for flags.

| Operation | Command |
| --- | --- |
| Show the current runtime and session | `rex-board context` |
| List cards and drafts linked to this session | `rex-board list` |
| Create a task | `rex-board create KEY "title" "description"` |
| Create or list within a project | `rex-board --project NAME create KEY "title"` or `rex-board --project NAME list` |
| Move or ungroup a task | `rex-board project TASK_ID NAME` or `rex-board project TASK_ID ""` |
| Submit a draft | `rex-board draft KEY "title" "description"` |
| Resolve a draft | `rex-board confirm DRAFT_ID` or `rex-board discard DRAFT_ID` |
| Report progress on an existing task | `rex-board progress TASK_ID "update"` |
| Submit a result for review | `rex-board review TASK_ID "result"` |
| Record acceptance | `rex-board accept TASK_ID` |

The description and project are optional. A project is a label independent of the workspace. Use `--project NAME` before `create`, `draft`, `track` or `list`. Use a distinct key for each new item within a session. Retry with the same key, project and text to fetch the original result. The response includes `task_id` for a created task or `id` for a proposal.

A board-launched run exposes its task as `REX_BOARD_TASK_ID`. Progress and review messages link the reporting session to an existing task. The CLI uses `CODEX_THREAD_ID` or `ANTIGRAVITY_CONVERSATION_ID`. Select a specific session with `--provider codex|agy --thread ID` before the command. `REX_BOARD_URL` selects the service.

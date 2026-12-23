---
name: rex-board
description: Read or write Rex Board tasks, drafts, session links, progress and results when an agent chooses to use the board or the user requests a board operation.
---

# Rex Board

When working on a tracked task, use its ID from the comment or `REX_BOARD_TASK_ID`. Read `show` for context, including new comments. Keep the board current with `progress` while working, `blocked` with the reason when stuck, and `review` with the result and checks when ready. Use `comment` for replies that leave the status intact. Parent states follow subtasks. Report against the relevant child. Leave acceptance to the user unless explicitly requested.

Choose the operations that fit the conversation. Commands return JSON. Use `rex-board --help` for flags.

| Operation | Command |
| --- | --- |
| Show the current runtime and session | `rex-board context` |
| Open the session task pane on request in a Rex terminal | `rex do -b "$REX_BLOCK" rex_board_session_tasks` |
| List cards and drafts linked to this session | `rex-board list` |
| Create a task | `rex-board create KEY "title" "description"` |
| Create with attachments (32 MiB each) | `rex-board create KEY "title" --attach image.png --attach notes.md` |
| Create or list within a project | `rex-board --project NAME create KEY "title"` or `rex-board --project NAME list` |
| Move or ungroup a task | `rex-board project TASK_ID NAME` or `rex-board project TASK_ID ""` |
| Submit a draft | `rex-board draft KEY "title" "description"` |
| Resolve a draft | `rex-board confirm DRAFT_ID` or `rex-board discard DRAFT_ID` |
| Report progress on an existing task | `rex-board progress TASK_ID "update"` |
| Report a blocker | `rex-board blocked TASK_ID "reason"` |
| Reply as this session | `rex-board comment TASK_ID "reply"` |
| Submit a result for review | `rex-board review TASK_ID "result"` |
| Read the revision, linked tasks, review feedback and files | `rex-board show TASK_ID` |
| Submit an action with the revision returned by show | `rex-board action TASK_ID '{"action":"comment","revision":3,"value":"Retested"}'` |
| Attach a file up to 32 MiB | `rex-board attach TASK_ID FILE` or `rex-board attach TASK_ID - < image.png` |
| Register the current session against a Rex terminal | `rex-board --block block:UUID context` |
| Record acceptance | `rex-board accept TASK_ID` |

The description and project are optional. A project is a label independent of the workspace. Use `--project NAME` before `create`, `draft`, `track` or `list`. Use a distinct key for each new item within a session. Retry with the same key, project, text and files (same names, contents and order) to fetch the original result. The response includes `task_id` for a created task or `id` for a proposal.

A board-launched run exposes its task as `REX_BOARD_TASK_ID`. Progress and review messages link the reporting session to an existing task. The CLI uses `CODEX_THREAD_ID` or `ANTIGRAVITY_CONVERSATION_ID`. Select a specific session with `--provider codex|agy --thread ID` before the command. `REX_BOARD_URL` selects the service.

The CLI picks up the current Rex terminal from `REX_BLOCK`. Use the internal task ID for commands. A display number such as RB-001 helps locate the card in the UI. If an action returns HTTP 409, read the card again before updating. Returned tasks include review feedback in the latest update. Use `review` to resubmit after changes.

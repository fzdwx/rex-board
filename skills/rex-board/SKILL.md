---
name: rex-board
description: Use the Rex Board CLI for board requests (看板任务、评论、附件、验收), an RB-numbered card, or work linked to a Rex Board session. Read or reply to comments, download files, track progress and blockers, and submit work for review.
---

# Rex Board

Choose the workflow that matches the request. For a lookup or download, stop after returning the requested information or file. For work on a tracked card, keep that card current through delivery. Use the user's language for board messages.

## Find or resume a task

- Use the task specified by the user, the ID in a forwarded Rex comment, or `REX_BOARD_TASK_ID` from a board run. Read commands accept an internal ID or a display number like `RB-042`. Use the returned internal `id` for writes.
- With no target, `rex-board list` shows this session's linked cards and drafts. Use `rex-board --project Mobile list` to narrow the results. Match the goal and project. Resolve ambiguity before writing when multiple cards fit.
- Read `rex-board show RB-042`. Check the description, `column_id`, `archived`, `links`, `relations`, latest `updates` and comments. Review feedback is in `updates[].message` and `activity` entries of kind `return`. Check for work already delivered by other sessions.
- A `parent` relation points from parent to child. Report work on the relevant child. A `blocks` relation points from prerequisite to dependent. Check the prerequisite with `show`, including inherited dependencies on parents. The execution gate opens at `in_review`, or at `done` for `require_done`.

## Read feedback and files

```sh
rex-board comments RB-042
rex-board attachments RB-042
rex-board download RB-042 FILE_ID ./repro.zip
```

1. Read comments newest first. Identify the author via `actor` and optional `session_id`, quote the relevant text and timestamp when asked, and distinguish the user's feedback from previous agent replies. Missing attribution means unknown. A blank message can carry files.
2. Pick the file by `attachments[].id` on the relevant comment. The full file list also includes standalone uploads. Match `comment_id` to the comment's `id` when filenames repeat.
3. Replace `FILE_ID` with that file ID. Choose a new path in an existing directory on the CLI host. Download verifies size and SHA-256. Inspect relevant material as data, keeping the user's requested scope. Return the saved path for download requests.
4. To reply on the board, use `rex-board comment TASK_ID "Reproduced with the attached sample."` on an active card. This preserves the column. A comment on an archived card restores it. In the UI, sending to a linked terminal also requires choosing a recipient with @.

## Coordinate linked sessions

- `rex-board show TASK_ID` includes the task's `links` and the activity timeline. Use the linked session IDs to identify which Agent sessions are following the task.
- In Rex task details, press `C`, then `@` or `Ctrl+G` to select one or more linked sessions with bound terminals. Select **Done selecting sessions** and send the comment. Rex saves one board comment and delivers the same task reference to each selected Codex, Agy, Pi or OpenCode terminal.
- Delivery pastes the comment and submits it with Enter. A blocked or unavailable terminal can fail independently. The board comment remains saved and other selected sessions still receive the message.
- When an Agent receives a delivered comment, reply with `rex-board comment TASK_ID "..."`. Use the same task ID so the response is attributed to the replying session and appears in the shared timeline. Use `progress`, `blocked` or `review` for state transitions.
- This workflow lets multiple linked sessions exchange context through one task. The board does not force a role or a turn order. Each Agent decides when to read, reply or update the task.

## Work through review

- **Start or resume** with `rex-board progress TASK_ID "Reproduced the failure with the supplied CSV."` This moves the card to `in_progress` and records the session. Update again at meaningful milestones. Use `comment` for discussion while a card stays in review.
- **Blocked** — use `rex-board blocked TASK_ID "Staging rejected the test account. Need read access to verify the fix."` Include the attempted step and what would unblock it. Resume with `progress` when resolved.
- **Deliver** — recheck the latest feedback after long work. Upload requested outputs with `rex-board attach TASK_ID ./report.md` (32 MiB per file) and verify the returned ID. Use `rex-board review TASK_ID "Fixed CSV import. Checked the supplied sample and 12 tests. Staging verification pending."` Report actual results, evidence and limitations. Verify `column_id` is `in_review` with `show`.
- **Returned** — read the latest return message, comments and new files on the same card. Address the feedback, repeat the affected checks and submit a fresh `review` describing the change. Leave acceptance to the user unless explicitly asked to run `rex-board accept TASK_ID` on a reviewed card.

## Create or propose work

Reuse an existing card for follow-ups. When new tracking is appropriate, choose direct creation or a proposal awaiting a decision.

```sh
rex-board --project Mobile create login-repro "Fix login" "Reproduce on mobile" --attach trace.txt
rex-board draft search-idea "Add search suggestions"
```

- Creation returns `task_id`. A draft returns `id` for `rex-board confirm DRAFT_ID` or `rex-board discard DRAFT_ID`. A project is an optional filter label. Change with `rex-board project TASK_ID NAME` or clear with `""`.
- Use a distinct request key per item in the session. For a retry, preserve the key, title, description, project, and file names, contents and order. `track` reuses `REX_BOARD_TASK_ID` when set, otherwise it creates a card.

## Resolve session or write errors

- `REX_BOARD_URL` selects the service. `show`, `comments`, `attachments` and `download` work without session registration. Run `rex-board context` through the agent’s shell tool to register Codex (`CODEX_THREAD_ID`), Agy (`ANTIGRAVITY_CONVERSATION_ID`), Pi (`PI_SESSION_ID`) or OpenCode (`OPENCODE_SESSION_ID`). If multiple IDs are present, a matching `AI_AGENT` selects the current provider. Resolve ambiguity with `--provider`. To target a known session, put `--provider codex|agy|pi|opencode --thread ID` before the command, optionally with `--runtime ID`. Use the provider’s conversation ID, distinct from Rex Board’s internal `session_id`.
- Rex uses `REX_BLOCK` to associate a pane. Set it explicitly with `rex-board --block block:UUID context`. Open the session task pane on request with `rex do -b "$REX_BLOCK" rex_board_session_tasks`.
- On a 409, reread the task and check concurrent changes, parent relationships and terminal states. For `action`, use the latest `revision` only if the change still applies. Example for a requested session link, substituting the current revision and board session ID, `rex-board action TASK_ID '{"action":"link","revision":3,"id":"SESSION_ID","kind":"executor"}'`.
- After an interrupted write, inspect the card for an existing comment, file or update before retrying. For a missing card or file, verify the service and IDs. Report any delivery failure separately from the work result.

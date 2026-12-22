---
name: rex-board
description: Track concrete software development requests in Rex Board automatically when the user asks for implementation, bug fixes, or follow-up changes. Also use for explicit board actions and draft decisions. Skip casual chat, explanation, status questions and design discussion.
---

# Rex Board

Use the local `rex-board` command for task tracking. Respect the user's tracking preferences. Keep the requested development work independent of board availability. Use concise summaries in the user's language and omit secrets and raw chat logs.

- If `REX_BOARD_TASK_ID` is set, the board already owns this run. Use that task. Skip intake.
- For a development request run `rex-board list` to identify an existing task in this conversation. Reuse its task ID for progress and follow-up fixes. A separate goal in the same session gets its own task. Skip closed tasks.
- For a new goal run `rex-board track KEY "title" "acceptance criteria"`. Use a stable, distinct request key within the session. Repeat the same key and text on retries. Use `create` in place of `track` only when the user explicitly asks to create a board card.
- For `created`, use the returned `task_id`. For `skipped` or `discarded`, leave the request off the board. For `draft`, mention the proposal and let the user decide in the board or in chat. Confirm or discard only on the user's decision using `rex-board confirm DRAFT_ID` or `rex-board discard DRAFT_ID`. A pending draft affects tracking only. Check `rex-board list` again before reporting completion if a draft was pending.
- When starting and at meaningful milestones, run `rex-board progress TASK_ID "update"`. After completing and verifying the work, use `rex-board review TASK_ID "result and verification"`. Leave acceptance to the user. For incomplete work record progress with the blocker.
- `rex-board context` returns the effective setting. On request, use `rex-board mode auto|confirm|manual|inherit` for the current session. Use `rex-board --help` for other scopes. When both provider IDs are present explicitly select the active provider with `--provider codex` or `--provider agy`.

The CLI reads the current provider conversation ID from the environment. Use a verified ID if explicit selection is necessary. If the service or ID is unavailable, continue the user's work and mention the missing tracking when relevant.

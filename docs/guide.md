# Rex Board user guide

[Quick start](../README.md) · [简体中文](guide.zh-CN.md) · [HTTP API](api.md)

## Check the installation and open a split

After following the [quick start](../README.md), check the service, database connection and registered block types.

```bash
curl http://127.0.0.1:4318/healthz
rex block types --json
```

When upgrading from the legacy Go plugin, replace its `command` registration in `init.lua` with the Lua registration in the quick start. Both register the same block type.

To open a split with an explicit server and language, pass block options.

```bash
rex block new com.fzdwx.rex-board.board '{"api_url":"http://127.0.0.1:4318","locale":"zh-CN"}' --json
```

## Projects

A task or draft can have one optional project name, independent of the workspace, Git repository and session. Use a name such as `Mobile` or `Research`. A project appears in the picker as soon as a task or draft uses it. Existing items start in **Ungrouped**. Upgrade the service, CLI and Lua block together. The service adds the project fields when it opens SQLite.

Press **P** or click the project name in the toolbar. Type or paste part of a name to narrow the menu, then click a result or press **Enter**. **Esc** or a click outside closes the menu. In **All projects**, click a project label on a card to filter in one step. Click **×** beside the selected project to show all projects again.

Each block remembers its selection. The number on the right of each project matches the progress total for that project. Both count unarchived tasks on the current board that match the task search, including hidden finished tasks. Pending drafts appear separately and count as tasks once confirmed.

New tasks start with the selected project. In task details, press **P** to edit the name or clear it to ungroup the task. When a filter is active, saving follows the task to its new project.

## Language and controls

Press **L** on the board to switch between English (`en`) and Simplified Chinese (`zh-CN`). Each block remembers its selection across reloads. The choice affects UI labels and messages. Task text, agent output and session IDs retain their original values.

New blocks use the `locale` option first, then the first nonempty variable in the Rex Server environment, checking `REX_BOARD_LOCALE`, `LC_ALL`, `LC_MESSAGES` and `LANG` in order. Chinese locales such as `zh_CN.UTF-8` select Simplified Chinese. English is the fallback. Existing boards from the Chinese-only plugin open in Chinese after the upgrade.

The board uses a fixed order of **To do, In progress, In review, Blocked, Done, Backlog, Cancelled**. **Y** toggles finished work. New panes hide the Done column and cancelled cards by default. Upgraded panes initially show both. Existing review entries migrate to `in_review` and cards in custom columns move to To do.

Click **+** in a column header. Backlog preselects Backlog, other columns preselect To do. Click either state or press **Ctrl+T** to toggle. Use **M** to change a leaf task’s state. **A** accepts a review and **Z** requests changes. Board-launched runs move to In review on success and Blocked on failure. External sessions report through the CLI or API.

When you return to a board tab, it draws the cached cards first and checks for changes if the last refresh was at least a second ago. The board also checks every five seconds and keeps the last snapshot visible while offline.

The selected card has a highlighted background and task number. Click a parent or dependency reference to open that task. Click a provider marked **↗** to jump to the linked session.

Cards give priority to dependencies and subtask progress. When space allows, they show the latest progress message or review result, falling back to the task description. Press **/** to search the full text of the latest message or **Enter** to read the original description and history.

Each board has its own cards and the same fixed states. Use **P** to filter projects. Clicking a card opens a drawer on the right. In narrow panes the details fill the pane.

Parent status follows the non-cancelled children. All done yields Done. All reviewed or done yields In review. Otherwise the first match wins, in order of any in progress, any blocked, partial review or completion (In progress), any to do, then Backlog. Cancelling every child blocks the parent. Cancelling the parent cancels unfinished descendants. Restoring it recomputes its state. Archive and restore include the full subtree.

For example, set “Adapt the layout” as a prerequisite of “Test keyboard navigation”. The keyboard card waits until the layout reaches In review or Done. **G** also offers **Require completion**. Children inherit ancestor dependencies. A cancelled prerequisite blocks downstream work. Restoring or removing it releases automatically blocked tasks to To do while preserving manual blocks.

| Action | Controls |
| --- | --- |
| Open actions and type to filter | H or Shift+/, Esc to dismiss |
| Create, switch or rename boards | B or click the board name |
| Edit title, description, priority, labels and due date | E, Tab to switch, Enter to save |
| Move between columns or boards, reorder within a column | M |
| Archive or restore | X to confirm archive, U to pick a card to restore |
| Follow selection in a right-hand detail pane | V, then Esc or Enter in the pane to return |
| Find sessions, assign roles, find linked tasks, set or open a Rex terminal | S |
| Open a linked session, choosing one if several are linked | J, or press 1–9 in details to jump directly to a numbered session. You can also click a session row. |
| Open the linked session’s task pane | Q from the board or task details, Ctrl+Shift+J from an agent terminal |
| Create a subtask on the same board and project | K, Tab for description and optional prerequisite number |
| Link an existing subtask or select a prerequisite | I or W |
| Manage parent, child, blocking and related tasks | G |
| Write a comment | C or click the input at the bottom of task details. Enter sends, Shift+Enter or Ctrl+J inserts a line break |
| Edit or delete a comment | O or click Manage comments in Activity |
| Upload, download or remove files | F |
| Request changes to work in review | Z, enter feedback and let the agent resubmit |
| Filter projects | P, type to search, ↑ / ↓ to select, Enter to apply, Esc to cancel |
| Edit a task’s project | P in task details, Enter to save |
| Change column | ← / → or Tab / Shift+Tab |
| Select task | ↑ / ↓ or mouse wheel |
| Create task | N, Tab to switch fields, Enter to save |
| Search project, title, description, ID, agent, session or status in either language | / or Ctrl+F, Enter to apply, Esc to cancel or clear |
| Inspect task | Click a card or press Enter, ↑ / ↓ to scroll, Y to copy the task ID, Esc to close |
| Review drafts | D, ↑ / ↓ to select, Enter to create, X to discard |
| Accept a task | A in the details of a task in review |
| Refresh | R |
| Switch language | L |

Find the block ID with `rex block ls --json`. The `status` method includes the current locale, API URL and active project filter. Both `snapshot` and `board` return the full response from `GET /api/board`.

```bash
rex block call -b BLOCK_ID ping '{}'
rex block call -b BLOCK_ID status '{}'
rex block call -b BLOCK_ID snapshot '{}'
rex capture -b BLOCK_ID --trim
```

## Upgrades, sessions and files

Back up SQLite and the adjacent `<database path>.attachments/` directory. Start the new service with the original `-db` path, update the CLI, skill and all Lua files, then reload Rex configuration. Startup assigns existing tasks to the default board with searchable references such as `RB-001`, preserving IDs and history. On an edit conflict, exit the form and press **R** before reopening it.

### View tasks from an agent terminal

In a registered Codex, Agy, Pi or OpenCode terminal, press **Ctrl+Shift+J** or run `rex do -b "$REX_BLOCK" rex_board_session_tasks`. From the board or task details, press **Q** and choose a session if the task has several. Ask the agent to run `rex-board context` to register its terminal or use **S** to bind it manually.

The `com.fzdwx.rex-board.session` block follows the agent session bound to its `terminal_id`. It lists active and completed tasks across boards, most recently updated first. Archived and unlinked tasks disappear on refresh. Opening the pane again reuses it for the same terminal and API in the same window. Press **/** to search. Click a task or press **Enter** for details, **C** to comment and **F** for files. **Esc** leaves the editor or returns to the list. **J** focuses the terminal.

For a remote Rex client, also copy `plugin/rex-board/shortcuts.lua` into `rex-board/` under the client’s Rex configuration directory. Add `require("rex-board.shortcuts").register()` once to its local `init.lua`, check and reload the configuration to enable the terminal shortcut. To customize the service or language, use `require("rex-board.shortcuts").register({api_url = "http://127.0.0.1:4318", locale = "en"})`. The block accesses this URL from the server.

Session rows show the registered title or live Rex terminal title, falling back to a linked task, draft or workspace. Press **S** and type a title, Codex, Agy, Pi, OpenCode, a runtime name or a full session ID. Assign an origin, executor, reviewer or related session. Select a session to see its linked cards. The CLI registers the current Rex terminal automatically. On Linux it checks the full thread ID of a running `codex resume` command and verifies the foreground process with Rex. When targeting another thread, the CLI skips the caller’s terminal unless it can match that thread. Use `rex-board --block block:UUID context` to specify it or **Set Rex terminal** to connect an older session. Pick a local terminal or choose another Rex session and then its terminal. Cross-session jumps require a client that supports `session.select`. The last session registered for a terminal owns its jump target. Unlinking preserves history.

The **S** session list in task details shows which Agent sessions are following the task. A linked session with a Rex terminal can receive a comment immediately. In the comment editor, click **@** or press **Ctrl+G**, select any number of linked sessions, then choose **Done selecting sessions**. The board stores one comment and submits the same task reference to every selected terminal. Delivery pastes the message and presses Enter, so an idle Codex, Agy, Pi or OpenCode prompt is woken up. A blocked or unavailable terminal is reported after the comment is saved, while other selected sessions still receive it. An Agent can reply with `rex-board comment TASK_ID \"...\"`. Each reply keeps the Agent session ID in the timeline, which lets two linked sessions exchange messages through the same task.

**F** offers local files and Rex Server paths. Use absolute paths on Linux and choose a new path for downloads. The daemon stores files in the attachments directory and saves the name, size and SHA-256 in SQLite.

### Preview attachments

Cards show 📎 and the file count, including comment attachments. Open task details and click a filename or **Preview** to open the file in your browser. PNG, JPEG and GIF thumbnails use colored terminal cells when space permits. Use **⋯** on a row or **F** to download to a new path on the server or delete an attachment.

The Block asks `rex-boardd` for a link to one attachment and opens it via `rex open`. The backend reads the uploaded file directly. Each link expires after ten minutes, when the file is deleted or when the backend restarts. Use **Download** to save the original to your device.

- Markdown renders headings, tables, task lists, quotes and code blocks. External images are blocked.
- JSON has collapsible objects and arrays, preserving key order and large numbers. CSV and TSV use a table with the first row as headers. Common source files have syntax highlighting and line numbers. Use **Source** to see the original text.
- Images, PDFs, audio and video use the browser viewer. ZIP shows its file list. DOCX and PPTX show extracted text. Other binaries show a hex excerpt. Large or malformed documents fall back to source or a partial preview.

For shared boards, set `REX_BOARD_PREVIEW_URL` on **rex-boardd** to the origin reachable from the browser, for example `https://board.example.org`. Route `GET` and `HEAD` on `/preview/` to this service. The plugin requests a link via `POST /api/tasks/{taskID}/attachments/{file}/preview-link` on the configured API. By default it opens preview links relative to `api_url`.

### Attach files when creating a task

Press **N** and use **Tab** to move between title, description and project. Paste multiple lines into the description or insert a line break with **Shift+Enter** or **Ctrl+J**.

- With the Mac clipboard script below installed, press **⌘V** anywhere in the dialog to paste a screenshot or multiple files and folders copied in Finder. Folders become ZIP archives. Each file or archive can be up to 32 MiB.
- Click **+ File** or press **Ctrl+O**, enter an absolute file path on the Rex server and press **Enter** to add it. Repeat for additional files.
- Click **Retry** or **×** on a file, or select it with the wheel or **PgUp/PgDn**, then press **Ctrl+R** to retry or **Ctrl+D** to remove.
- Once every file shows ✓, press **Enter** to create the task. Open its details and press **F** to see the files. **Esc** closes the path input. Press **Esc** in the task dialog to cancel and discard staged files. The server periodically clears abandoned uploads after 24 hours.

### Comments and Mac clipboard

Paste multiline text in task details or click the input at the bottom. Ctrl+A selects all and Ctrl+C copies the draft. Esc leaves the input. Each task keeps its own draft in the current block until the plugin reloads. When editing an existing comment, Esc cancels the edit and restores the draft.

Click **+ File** or press **Ctrl+O** in the editor. Rex forwards a task-specific upload page to your local browser for ten minutes. Choose, drop or paste files and screenshots. Selecting a folder uploads a ZIP. Each file or folder can be up to 32 MiB. Return to Rex and press Enter to post the attached files with or without a message.

By default comments stay on the board. Click **@** or press **Ctrl+G** to select one or more linked terminals. Posting then also submits the comment and task reference to Codex, Agy, Pi or OpenCode. The comment stays saved if delivery fails. The timeline shows User, System, API or an agent with a short session ID. Older records without attribution show Unknown author.

Open Terminal on the Mac running Rex. From the repository root, run `bash scripts/install-mac-clipboard.command --with-session` to install both **⌘V** for paste and **Ctrl+Shift+J** for session tasks. Omit `--with-session` for paste alone.

If the repository is on a remote server, run `bash scripts/install-mac-clipboard.command --bundle > RexBoard-Mac.sh` at the repository root and download the single file to your Mac. In Terminal on the Mac, type `/bin/bash` followed by a space, drag the downloaded file into Terminal and press Return.

The installer backs up the local configuration. When the Rex CLI is available it checks the configuration and restores the backup if validation fails. If prompted to reload manually, press **⌘⇧P** in Rex on the Mac and run **Reload Config**.

Copy files or folders in Finder and press **⌘V** in task details. Folders upload as ZIP archives and screenshots as PNG images. Each file or archive can be up to 32 MiB. Keep the task open during upload. Attachments are saved immediately. Press Enter to send the comment and **F** to view, download or remove attachments. You can also run `bash scripts/copy-image.sh` to convert an image to a PNG data URL and paste it in task details.

## Agent CLI

Install the CLI and optional skill on the agent host. Add `~/.local/bin` to `PATH`. Set `REX_BOARD_URL` to connect to a service other than `http://127.0.0.1:4318`.

```bash
mkdir -p ~/.local/bin ~/.agents/skills
go build -o ~/.local/bin/rex-board ./cmd/rex-board
cp -R skills/rex-board ~/.agents/skills/
```

The agent chooses when to submit work. The CLI detects Codex (`CODEX_THREAD_ID`), Agy (`ANTIGRAVITY_CONVERSATION_ID`), Pi (`PI_SESSION_ID`) and OpenCode (`OPENCODE_SESSION_ID`). Ask the agent to run `rex-board context` through its shell tool. If several IDs are present, the CLI uses a matching `AI_AGENT` or asks for `--provider`. To specify a session explicitly, run `rex-board --provider codex --thread THREAD_ID context`. The CLI registers a runtime per host and provider by default. Use `--runtime ID` to select an existing one.

| Action | Command |
| --- | --- |
| Inspect session and tasks | `rex-board context`, `rex-board list` |
| Read a card, revision and review feedback | `rex-board show TASK_ID` |
| Read comments with authors, timestamps and files | `rex-board comments RB-042` |
| List all task and comment attachments | `rex-board attachments RB-042` |
| Download to the CLI host | `rex-board download RB-042 FILE_ID ./sample.zip` |
| Submit an action using the current revision | `rex-board action TASK_ID '{"revision":3,"action":"comment","value":"Retested"}'` |
| Upload a file or stream PNG bytes | `rex-board attach TASK_ID FILE`, `rex-board attach TASK_ID - < image.png` |
| Create a task | `rex-board create fix-search "Fix search" "Test Chinese keywords"` |
| Create a task with files | `rex-board create fix-login "Fix login" --attach screenshot.png --attach requirements.md` |
| Create in a project | `rex-board --project Mobile create fix-login "Fix sign-in"` |
| List this session’s tasks and drafts by project | `rex-board --project Mobile list`, `rex-board --project "" list` for ungrouped items |
| Move or ungroup a task | `rex-board project TASK_ID Mobile`, `rex-board project TASK_ID ""` |
| Submit a draft | `rex-board draft search-idea "Support pinyin search"` |
| Create or discard a draft | `rex-board confirm DRAFT_ID`, `rex-board discard DRAFT_ID` |
| Report progress | `rex-board progress TASK_ID "Found the cause"` |
| Report a blocker or add a comment | `rex-board blocked TASK_ID "Waiting for access"` or `rex-board comment TASK_ID "Checking"` |
| Submit for review | `rex-board review TASK_ID "Fixed and tested"` |

The four read commands accept display numbers without session registration. For writes, use the internal `id` from `show`. Comments appear newest first. Replace `FILE_ID` with the matching comment's `attachments[].id` or match `comment_id` in the full list. Choose a new path in an existing directory. The CLI verifies size and SHA-256 before publishing the file.

The [Rex Board skill](../skills/rex-board/SKILL.md) covers resuming work, handling feedback and files, reporting blockers, submitting for review and addressing returned work.

Use a distinct request key per task in a session. Use `--project NAME` before `create`, `draft`, `track` or `list`. Retry with the same key, project, title, description and files (same names, contents and order) to retrieve the original record. The compatibility command `track` reuses the current run’s task when available and otherwise behaves like `create`. Run `rex-board --help` for all commands.

For direct integration, runtime registration and examples of starting, resuming and canceling runs, see the [HTTP API guide](api.md).

## Legacy Go plugin

For versions of Rex that only support external block processes, build the read-only plugin and register its absolute path in `init.lua`.

```bash
go build -o bin/rex-board-plugin ./cmd/rex-board-plugin
```

```lua
rex.plugin {
  name = "rex-board",
  command = {
    "/absolute/path/to/rex-board/bin/rex-board-plugin"
  }
}
```

## Development

| Path | Responsibility |
| --- | --- |
| `cmd/rex-boardd/`, `cmd/rex-board/` | Service and agent CLI |
| `plugin/rex-board.lua` | Block registration and lifecycle |
| `plugin/rex-board/api.lua`, `model.lua`, `input.lua` | HTTP requests, board state and input handling |
| `plugin/rex-board/view.lua`, `lanes.lua`, `detail.lua`, `activity.lua`, `projects.lua`, `panels.lua`, `screen.lua` | Layout, cards, project picker, dialogs and terminal drawing |
| `session_view.lua`, `shortcuts.lua` | Session task list, terminal shortcut and pane reuse |
| `attachments.lua`, `internal/preview/`, `internal/httpapi/preview.go` | Attachment rows, terminal thumbnails and browser previews |
| `multiline.lua`, `composer.lua`, `creation.lua`, `clipboard.lua` | Multiline editing, comments, task creation and clipboard attachments |
| `menu.lua`, `manage.lua`, `collaboration.lua`, `panes.lua` | Forms, board and task management, sessions, collaboration and split synchronization |
| `plugin/rex-board/i18n.lua`, `en.lua`, `zh_cn.lua` | Locale selection and translations |

Keep message keys and format placeholders aligned across the two catalogs. The integration test uses the Rex CLI, a private socket, a temporary SQLite database and an HTTP test server. It covers language switching, narrow layouts, task creation, filtering, drafts and acceptance.

```bash
go test ./...
go test -tags rex_integration ./internal/rexplugin -run TestLuaBoard -count=1
```

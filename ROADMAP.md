# Rex Board roadmap

[简体中文](ROADMAP.zh-CN.md) · [User guide](docs/guide.md)

Rex Board runs inside Rex. A single Go service owns SQLite and the attachment directory. Boards share ETA’s seven fixed statuses. Projects are optional filters across cards, independent of Git and working directories. A Codex or Agy session can span many tasks and a task can involve several sessions. Agents decide when to report progress. A run and a task have separate lifecycles.

## Milestones and acceptance criteria

| Scope | What to verify |
| --- | --- |
| 0.8 · Tasks | Edit titles, descriptions, priorities P0–P3, labels and due dates. Move cards, reorder a lane, archive and restore. Preserve task IDs and history. |
| 0.9 · Boards | Create, switch and rename boards. A right-hand detail block follows selection. Reject stale revisions. |
| 0.10 · Sessions | Browse Codex, Agy, Pi and OpenCode runtimes and sessions, link or unlink a role, navigate both directions and jump to a registered Rex block. |
| 0.11 · Relationships | Show parent and children, blocking and blocked tasks, and related tasks. Reject cycles. A blocking hint still allows manual progress. |
| 0.12 · Collaboration | Add, edit and remove comments. Return work for revision with feedback, read the timeline, upload, download and remove attachments. Support pasted images through a clipboard bridge. |
| 0.13 · Workflow | Fixed columns, derived parent state, inherited prerequisites, review and cancellation. Attribute comments, select multiple linked sessions, wake their Rex terminals and exchange replies through the task timeline. |
| Reliability | Token authentication, WebSocket updates, catch-up after disconnect, multi-device consistency, restart and backup recovery tests. |
| 1.0 · Release | Review interaction, performance, installation, accessibility, translations and end-to-end acceptance. |

The milestones describe scope. Earlier plugin builds through 0.7 shipped agent reporting, project filtering, search, localization, cached redraw and activity previews. Scheduling and remote execution remain separate proposals. Preserve keyboard access, narrow panes, both languages and existing databases throughout.

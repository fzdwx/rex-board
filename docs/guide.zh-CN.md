# Rex Board 使用指南

[快速开始](../README.zh-CN.md) · [English](guide.md) · [HTTP API](api.zh-CN.md)

## 检查安装与打开分屏

按照[快速开始](../README.zh-CN.md)启动服务并安装插件后，检查数据库连接和插件注册状态。

```bash
curl http://127.0.0.1:4318/healthz
rex block types --json
```

在旧版 Go 插件上升级时，先把 `init.lua` 中的 `command` 注册段替换为快速开始里的 Lua 配置。两者注册相同的 Block 类型。

要在当前窗口分屏打开看板，可以同时指定服务地址和语言。

```bash
rex block new com.fzdwx.rex-board.board '{"api_url":"http://127.0.0.1:4318","locale":"zh-CN"}' --json
```

## 项目筛选

每个任务或草稿可以填写一个项目名，例如「移动端」或「调研」。项目名独立于工作目录、Git 仓库和会话。第一条任务或草稿使用这个名称时，项目就会出现在列表里。旧数据默认归入「未分组」。升级时请一并更新服务、CLI 和 Lua 插件，服务启动时会自动为 SQLite 补齐项目字段。

按 **P** 或点击顶栏的项目名打开菜单。输入或粘贴部分项目名，点击结果或按 **Enter** 应用。按 **Esc** 或点击菜单外部即可关闭。在「全部项目」下，也可以直接点击卡片上的项目标签进行筛选。点击当前项目旁的 **×** 即可回到全部项目。

每个 Block 单独记住筛选项。菜单右侧的任务数与顶部进度使用同一统计口径，计入当前看板中符合任务搜索条件的所有未归档任务，包括已隐藏的已结束任务。待确认草稿单独显示，确认建卡后才计入任务数。

新建任务时会预填当前项目。在任务详情里按 **P** 可以修改项目，清空名称即可移回「未分组」。启用项目筛选时，保存后看板会跟随任务切换到目标项目。

## 语言与操作

在看板主界面按 **L** 切换简体中文（`zh-CN`）和英文（`en`）。每个 Block 单独保存语言，热加载后继续生效。语言设置仅影响界面文案，任务内容、Agent 输出和会话 ID 保留原文。

新建 Block 时优先使用 `locale` 参数。省略时依次读取 Rex Server 进程环境里的 `REX_BOARD_LOCALE`、`LC_ALL`、`LC_MESSAGES`、`LANG`，取第一个非空值。`zh_CN.UTF-8` 等中文区域设置使用简体中文，其他情况默认英文。旧版中文看板升级后沿用中文。

看板的固定列依次为 **待办、进行中、待验收、已阻塞、已完成、待规划、已取消**。按 **Y** 切换已结束任务。新看板窗格默认隐藏已完成列及已取消卡片，升级已有窗格时保留已完成视图。旧版待验收记录迁入 `in_review`，自定义列中的任务回到待办。

点击列头 **+** 新建，待规划列预选待规划，其他列预选待办。可点状态或按 **Ctrl+T** 在两者之间切换。按 **M** 修改叶子任务状态，按 **A** 验收或 **Z** 退回。看板启动的执行成功后进入待验收，失败后进入已阻塞。外部会话通过 CLI 或 API 上报状态。

切回看板标签时，先显示缓存的卡片。距上次刷新满 1 秒时，看板会再检查一次更新。看板也会每 5 秒检查更新，断开连接时保留上一次成功同步的数据。

选中任务时，整张卡片的背景和任务编号会高亮。点击父任务或依赖任务的编号可查看对应任务，点击带 **↗** 的 Agent 名称可跳转到关联会话。

卡片优先显示依赖关系和子任务进度。有空间时会显示最近一次进度或验收结果，尚无更新时显示任务描述。按 **/** 可以搜索最近一次更新的完整正文，按 **Enter** 打开原始描述和历史记录。

每个看板有自己的卡片，所有看板共用固定状态。按 **P** 筛选项目。点卡片展开右侧详情，窄屏会用整个面板显示详情。

父任务按未取消的子任务汇总。全部完成时父任务完成，全部待验收或完成时进入待验收。其余情况按顺序判断，有进行中则进行中，有阻塞则阻塞，部分进入验收或完成则进行中，有待办则待办，其余为待规划。全部取消时父任务阻塞。取消父任务会取消未完成的后代，恢复父任务时按子任务重算。归档和恢复作用于整棵子树。

例如给「验证键盘导航」添加「适配窄屏」作为前置。卡片会显示等待，前置进入待验收或完成时解除。按 **G** 可添加「前置必须完成」。子任务继承上级前置。取消前置会自动阻塞下游可执行任务。恢复或移除前置时，自动阻塞的任务回到待办，手动阻塞的任务保留。

| 操作 | 快捷键 |
| --- | --- |
| 打开操作菜单，直接输入关键词筛选 | H 或 Shift+/，Esc 退出 |
| 创建、切换或重命名看板 | B 或点击看板名 |
| 编辑标题、描述、优先级、标签和截止日期 | E，Tab 切换，Enter 保存 |
| 移列、列内排序或移到其他看板 | M |
| 归档、恢复 | X 确认归档，U 选择要恢复的卡 |
| 打开跟随选中任务的右侧详情 | V，右侧按 Esc 或 Enter 回到看板 |
| 查找会话、关联角色、反查任务、指定或跳转到 Rex 终端 | S |
| 打开关联会话，多会话时先选择 | J，或在详情中按 1–9 直达对应会话，也可以点击会话行 |
| 打开会话任务侧栏 | 看板或任务详情按 Q，Agent 终端按 Ctrl+Shift+J |
| 新建子任务，继承当前看板和项目 | K，Tab 可填写描述和前置任务编号 |
| 把已有卡片设为子任务、选择前置任务 | I、W |
| 添加、查看或移除父子、阻塞与普通关联 | G |
| 写评论 | C 或点击详情底部输入框。Enter 发送，Shift+Enter 或 Ctrl+J 换行 |
| 编辑或删除已有评论 | O 或点击时间线的「管理评论」 |
| 上传、下载、删除附件 | F |
| 退回待验收的任务并填写修改意见 | Z，Agent 可再次提交验收 |
| 筛选项目 | P，输入名称搜索，↑ / ↓ 选择，Enter 应用，Esc 取消 |
| 修改任务项目 | 在任务详情里按 P，Enter 保存 |
| 选择列 | ← / → 或 Tab / Shift+Tab |
| 选择任务 | ↑ / ↓，也可用鼠标滚轮 |
| 新建任务 | N，Tab 切换标题、描述和项目，Enter 保存 |
| 搜索项目、标题、描述、任务 ID、Agent、会话 ID 或中英文状态 | / 或 Ctrl+F，Enter 保留筛选，Esc 取消或清除 |
| 查看任务详情 | 点击卡片或按 Enter，↑ / ↓ 滚动，Y 复制任务 ID，Esc 返回 |
| 待确认草稿 | D 打开，↑ ↓ 选择，Enter 建卡，X 放弃 |
| 验收通过 | 在待验收任务详情里按 A |
| 刷新数据 | R |
| 切换语言 | L |

使用 `rex block ls --json` 查找 Block ID。`status` 会返回当前语言、服务地址和生效的项目筛选条件，`snapshot` 与 `board` 均返回 `GET /api/board` 的完整数据。

```bash
rex block call -b BLOCK_ID ping '{}'
rex block call -b BLOCK_ID status '{}'
rex block call -b BLOCK_ID snapshot '{}'
rex capture -b BLOCK_ID --trim
```

## 升级、会话和附件

升级前备份 SQLite 与同目录的 `<数据库路径>.attachments/`。用原来的 `-db` 路径启动新版服务，更新 CLI、Skill 和所有 Lua 文件后热加载。启动时会自动把旧任务放入默认看板，分配可搜索的编号（如 `RB-001`），保留原 ID 和历史。多个设备同时编辑时，遇到冲突请退出编辑，按 **R** 刷新后重新打开。

### 在 Agent 终端查看任务

在已登记的 Codex、Agy、Pi 或 OpenCode 终端按 **Ctrl+Shift+J**，或在该终端执行 `rex do -b "$REX_BLOCK" rex_board_session_tasks`。也可以在看板或详情按 **Q**，有多个关联会话时先选择。初次使用时可让 Agent 执行 `rex-board context` 登记终端，或在看板按 **S** 手动绑定。

右侧的 `com.fzdwx.rex-board.session` Block 通过 `terminal_id` 跟随终端当前绑定的 Agent 会话，按最近更新显示各看板中关联的未归档任务。再次打开会复用当前窗口内同一终端、同一服务的侧栏。按 **/** 搜索，单击任务或按 **Enter** 查看详情，按 **C** 评论，按 **F** 查看附件。**Esc** 退出输入或返回列表，**J** 跳回终端。解除关联或归档后任务会从侧栏移除。

远程使用 Rex 时，在客户端也将 `plugin/rex-board/shortcuts.lua` 复制到本地 Rex 配置目录下的 `rex-board/`，在本地 `init.lua` 加入一次 `require("rex-board.shortcuts").register()`，检查并重载配置即可启用终端快捷键。自定义服务地址或语言可写成 `require("rex-board.shortcuts").register({api_url = "http://127.0.0.1:4318", locale = "zh-CN"})`。地址由运行 Block 的服务器访问。

会话列表优先显示登记标题或关联的 Rex 终端标题，缺少标题时使用关联任务、草稿或工作目录。按 **S** 可搜索标题、Codex、Agy、Pi、OpenCode、Runtime 名称或完整会话 ID。可以给当前任务关联来源、执行、验收或相关会话。选中会话即可查看关联任务。CLI 自动登记当前终端。在 Linux 上，CLI 会匹配正在运行的 `codex resume` 的完整线程 ID，并通过 Rex 核对前台进程。指定其他线程时，只有确认匹配后才会自动登记终端。也可以用 `rex-board --block block:UUID context` 显式指定。旧会话可在菜单里选「指定 Rex 终端」。可选择当前 Rex 会话的终端，也可先选其他 Rex 会话再选终端。跨会话跳转需要当前客户端支持 `session.select`。同一个终端最后一次登记的会话拥有跳转目标。解除任务关联后，历史记录仍可查看。

任务详情中的 **S** 会显示正在关注这个任务的 Agent 会话。已经绑定 Rex 终端的会话可以直接接收评论。在评论输入框点击 **@** 或按 **Ctrl+G**，勾选一个或多个关联会话，再选择「完成会话选择」。看板只保存一条评论，然后把相同的任务引用依次发送到选中的终端。发送过程会粘贴内容并按回车，因此处于等待输入状态的 Codex、Agy、Pi 或 OpenCode 会话会被唤醒。某个终端阻塞或不可用时，评论仍会保留，其他会话继续投递。Agent 可以用 `rex-board comment TASK_ID \"...\"` 回复。每条回复都会在时间线中保留 Agent 会话 ID，两个关联会话可以围绕同一个任务互相交流。

**F** 可选择本机文件或指定服务器路径。Linux 服务器路径使用绝对路径，下载时填写新的文件路径。附件保存在服务端附件目录，SQLite 保存文件名、大小和 SHA-256。

### 预览附件

任务卡片上的 📎 显示附件总数，包含评论里的文件。打开详情，点击文件名或 **预览** 即可在浏览器查看。空间足够时，PNG、JPEG、GIF 图片会显示用终端色块绘制的缩略图。点击附件右侧的 **⋯** 或按 **F** 可下载到服务器新路径或删除附件。

插件向 `rex-boardd` 申请单个附件的预览链接，通过 `rex open` 在客户端浏览器打开。后端直接读取已上传的文件。链接有效期为 10 分钟，删除附件或重启后端后立即失效。点击 **下载原文件** 可保存到本机。

- Markdown 支持标题、表格、任务列表、引用和代码块。页面会阻止加载外部图片。
- JSON 支持折叠对象和数组，保留键的顺序和大整数精度。CSV、TSV 以首行为表头展示表格。常用代码文件支持语法高亮和行号。点击 **源码** 可查看原文。
- 图片、PDF 和音视频使用浏览器查看。ZIP 展示文件列表，DOCX 和 PPTX 展示提取的正文，其他二进制文件展示十六进制片段。超大文件或格式异常时显示源码或部分内容。

共享看板时，可在 **rex-boardd** 上将 `REX_BOARD_PREVIEW_URL` 设为浏览器能直接访问的地址，例如 `https://board.example.org`。将 `/preview/` 下的 `GET` 和 `HEAD` 请求转发到该服务。插件通过看板 API 的 `POST /api/tasks/{taskID}/attachments/{file}/preview-link` 申请链接。默认使用 `api_url` 作为预览地址。

### 新建任务时添加附件

按 **N** 打开新建任务，**Tab** 切换标题、描述和项目。描述可以直接粘贴多行文本，用 **Shift+Enter** 或 **Ctrl+J** 换行。

- Mac 安装下方的剪贴板脚本后，在弹窗内按 **⌘V** 粘贴截图或 Finder 复制的多个文件和文件夹。文件夹自动打包为 ZIP。每个文件或压缩包上限 32 MiB。
- 点击 **＋ 附件** 或按 **Ctrl+O**，输入 Rex 服务器上的文件绝对路径，按 **Enter** 添加。可以重复添加多个文件。
- 点击 **重试** 或 **×** 处理单个文件。也可以用滚轮或 **PgUp/PgDn** 选择，**Ctrl+R** 重试，**Ctrl+D** 移除。
- 等所有附件显示 ✓ 后按 **Enter** 创建任务。在详情中按 **F** 查看附件。**Esc** 退出路径输入，再在新建弹窗按 **Esc** 取消创建并清理暂存文件。异常断开后，服务端会定期清理暂存超过 24 小时的文件。

### 评论与 Mac 粘贴

在任务详情直接粘贴多行文本，或点击底部输入框输入。Ctrl+A 全选，Ctrl+C 复制整段草稿。Esc 退出输入，切换任务会在当前 Block 内保留各自的草稿，重载插件会清空草稿。编辑已有评论时，Esc 取消编辑并恢复原草稿。

默认评论只写入看板。点击 **@** 或按 **Ctrl+G** 可选择一个或多个关联终端，发送时会同时把评论和任务引用提交给 Codex、Agy、Pi 或 OpenCode。即使投递失败，评论也会保留。时间线会显示用户、系统、API 或带短会话 ID 的 Agent，旧记录没有归属时显示作者未知。收到评论的 Agent 可以用 `rex-board comment TASK_ID \"...\"` 回复，其他关联会话刷新任务后就能看到这条回复。

点击 **＋ 附件** 或在输入框按 **Ctrl+O**。Rex 通过端口转发在本机浏览器打开仅对应此任务的上传窗口，有效期 10 分钟。可以选择、拖入或粘贴文件及截图，选择目录会上传 ZIP。每个文件或目录上限 32 MiB。上传完成后回到 Rex，按 Enter 将已附加的文件与评论一起发布，也可以只发附件。

评论默认保存在看板。点 **@** 或在输入框按 **Ctrl+G** 选择一个已绑定的会话，发送时会同时向当前 Codex、Agy、Pi 或 OpenCode 终端提交评论和任务编号。提交失败时保留评论并提示。时间线显示用户、系统、API 或 Agent 及会话短 ID，旧记录缺少作者时显示「作者未知」。

在运行 Rex 的 Mac 上打开「终端」，从仓库根目录执行 `bash scripts/install-mac-clipboard.command --with-session`，同时安装 **⌘V** 粘贴和 **Ctrl+Shift+J** 会话任务。只安装粘贴功能时省略 `--with-session`。

如果仓库在远程服务器上，在仓库根目录运行 `bash scripts/install-mac-clipboard.command --bundle > RexBoard-Mac.sh`，把生成的单个文件下载到 Mac。在 Mac 本机「终端」输入 `/bin/bash`（末尾留一个空格），将下载的文件拖入终端并按回车。

安装程序先备份本机配置。检测到 Rex CLI 时会检查配置，检查出错会恢复备份。若提示手动重载，在 Mac 的 Rex 中按 **⌘⇧P** 执行 **Reload Config**。

在 Finder 复制文件或文件夹，回到任务详情按 **⌘V**。文件夹自动打包成 ZIP，截图以 PNG 上传。每个文件或压缩包上限为 32 MiB，上传后立即成为任务附件，评论另按 Enter 发送。上传时请保持当前任务打开。可用 **F** 查看、下载或删除附件。也可运行 `bash scripts/copy-image.sh` 把图片转成 PNG 数据 URL，再粘贴到详情中。

## Agent 命令行

在运行 Agent 的机器上安装 CLI 和可选的 Skill，将 `~/.local/bin` 加入 `PATH`。CLI 默认访问 `http://127.0.0.1:4318`，可用 `REX_BOARD_URL` 指定服务。

```bash
mkdir -p ~/.local/bin ~/.agents/skills
go build -o ~/.local/bin/rex-board ./cmd/rex-board
cp -R skills/rex-board ~/.agents/skills/
```

Agent 自行决定何时提交任务和更新。请让 Agent 在它的 Shell 工具里执行 `rex-board context`。CLI 会识别 Codex（`CODEX_THREAD_ID`）、Agy（`ANTIGRAVITY_CONVERSATION_ID`）、Pi（`PI_SESSION_ID`）和 OpenCode（`OPENCODE_SESSION_ID`）。多个会话 ID 共存时使用匹配的 `AI_AGENT`，有歧义时提示指定 `--provider`。也可以用 `rex-board --provider codex --thread THREAD_ID context` 显式指定会话。默认按主机和 Provider 注册本地 Runtime，`--runtime ID` 可指定已有 Runtime。

| 操作 | CLI |
| --- | --- |
| 查询会话与任务 | `rex-board context`、`rex-board list` |
| 查询卡片详情、版本和退回意见 | `rex-board show TASK_ID` |
| 查看评论、作者、时间和随评论发布的文件 | `rex-board comments RB-042` |
| 列出任务和评论的全部附件 | `rex-board attachments RB-042` |
| 下载到运行 CLI 的机器 | `rex-board download RB-042 FILE_ID ./sample.zip` |
| 按当前版本提交操作 | `rex-board action TASK_ID '{"revision":3,"action":"comment","value":"已复测"}'` |
| 上传文件或 PNG 数据流 | `rex-board attach TASK_ID FILE`、`rex-board attach TASK_ID - < image.png` |
| 直接创建任务 | `rex-board create fix-search "修复搜索" "验证中文关键字匹配"` |
| 创建任务并添加附件 | `rex-board create fix-login "修复登录问题" --attach screenshot.png --attach requirements.md` |
| 在项目中创建任务 | `rex-board --project 移动端 create fix-login "修复登录"` |
| 按项目查看本会话任务与草稿 | `rex-board --project 移动端 list`，未分组用 `rex-board --project "" list` |
| 修改或清空任务项目 | `rex-board project TASK_ID 移动端`、`rex-board project TASK_ID ""` |
| 仅提交草稿 | `rex-board draft search-idea "增加拼音搜索"` |
| 确认或放弃草稿 | `rex-board confirm DRAFT_ID`、`rex-board discard DRAFT_ID` |
| 更新已有卡片 | `rex-board progress TASK_ID "已定位问题"` |
| 回报阻塞或留言 | `rex-board blocked TASK_ID "等待权限"` 或 `rex-board comment TASK_ID "正在确认"` |
| 提交结果供验收 | `rex-board review TASK_ID "已修复，回归测试通过"` |

查询详情、评论、附件和下载时可以直接用看板编号，无需登记会话。写入时用 `show` 返回的内部 `id`。评论按新到旧排列。下载时用对应评论的 `attachments[].id` 替换 `FILE_ID`，也可以在全部附件中按 `comment_id` 匹配。目标目录需已存在，CLI 校验大小和 SHA-256 后才保存到新文件。

[Rex Board Skill](../skills/rex-board/SKILL.md) 包含接手任务、处理评论与附件、回报阻塞、提交验收和退回重做的工作流。

同一会话内的不同任务使用不同的请求键。在 `create`、`draft`、`track` 或 `list` 之前加 `--project 名称` 可以指定项目。重试时复用原请求键、项目、标题和描述，按原顺序提供同名且内容相同的附件，即可取回原记录。兼容命令 `track` 优先复用当前 Run 的任务，独立使用时等价于 `create`。执行 `rex-board --help` 查看全部命令。

直接接入看板、注册 Runtime、启动与取消执行、恢复会话的示例见 [HTTP API 指南](api.zh-CN.md)。

## 旧版 Go 插件

使用只支持外部进程 Block 的 Rex 版本时，可构建只读插件，并在 `init.lua` 中注册可执行文件的绝对路径。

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

## 开发与验证

| 路径 | 职责 |
| --- | --- |
| `cmd/rex-boardd/`、`cmd/rex-board/` | 服务端和 Agent 命令行 |
| `plugin/rex-board.lua` | Block 注册与生命周期 |
| `plugin/rex-board/api.lua`、`model.lua`、`input.lua` | HTTP 请求、看板状态与输入处理 |
| `plugin/rex-board/view.lua`、`lanes.lua`、`projects.lua`、`panels.lua`、`screen.lua` | 布局、卡片、项目选择器、弹窗与终端绘制 |
| `session_view.lua`、`shortcuts.lua` | 会话任务列表、终端快捷键与侧栏复用 |
| `attachments.lua`、`internal/preview/`、`internal/httpapi/preview.go` | 附件列表、终端缩略图与网页预览 |
| `multiline.lua`、`composer.lua`、`creation.lua`、`clipboard.lua` | 多行编辑、评论、创建任务和剪贴板附件上传 |
| `menu.lua`、`manage.lua`、`collaboration.lua`、`panes.lua` | 表单、任务与看板管理、会话与协作、分屏同步 |
| `plugin/rex-board/i18n.lua`、`en.lua`、`zh_cn.lua` | 语言选择与中英文文案 |

修改文案时，两个语言包中的键名和格式占位符应保持一致。集成测试通过 Rex CLI 使用独立的 socket、临时 SQLite 和 HTTP 服务，覆盖语言切换、窄屏布局、任务创建、筛选、草稿和验收。

```bash
go test ./...
go test -tags rex_integration ./internal/rexplugin -run TestLuaBoard -count=1
```

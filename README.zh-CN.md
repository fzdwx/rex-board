# Rex Board

[English](README.md) · 简体中文 · [版本路线图](ROADMAP.zh-CN.md)

Rex Board 是一个用 SQLite 存储数据的任务看板，可以在 Rex 标签页或分屏里打开。Agent 可通过 CLI 或 HTTP API 提交任务、草稿、进度和结果。一个会话可以处理多张任务卡，同一张卡也可以汇总多个会话的更新。

打开详情，可以查看关联会话、任务依赖、评论、指令、结果和错误。当前支持 Codex 和 Agy（Google Antigravity）。

## 快速开始

### 启动服务

在仓库根目录运行服务。构建需要 Go 和用于编译 SQLite 的 C 编译器。默认监听 `127.0.0.1:4318`，数据库默认写入 `data/rex-board.sqlite`。可用 `-addr` 和 `-db` 修改地址与数据库路径。

```bash
go run ./cmd/rex-boardd
```

保持服务运行，在另一个终端检查服务和数据库状态。

```bash
curl http://127.0.0.1:4318/healthz
```

### 安装 Lua Block

在运行 Rex Server 的机器上，从仓库根目录执行以下命令。插件需要 `curl`，已在 Rex Server `1.1.0-preview.2`（API 64）验证。升级时一并复制入口和全部模块。

```bash
config_file="${REX_CONFIG:-${XDG_CONFIG_HOME:-$HOME/.config}/rex/init.lua}"
config_dir="$(dirname "$config_file")"
mkdir -p "$config_dir/rex-board"
cp plugin/rex-board.lua "$config_dir/"
cp plugin/rex-board/*.lua "$config_dir/rex-board/"
```

在 `init.lua` 加入下面的配置。旧版 Go 插件使用相同的 Block 类型，从旧版迁移时用这段配置替换原有的 `command` 注册段。

```lua
rex.plugin {
  name = "rex-board",
  module = "rex-board"
}
require("rex-board.shortcuts").register()
```

检查配置并热加载。已有看板会在原标签页恢复，并保留服务地址、当前列、选中的任务、主题和语言。

```bash
rex config check
rex config reload
rex block types --json
```

### 打开看板

在目标 Rex 会话中执行以下命令，新建一个独立标签页。

```bash
rex do -e 'return rex.session.new_window{
  window_label = "Rex Board UI",
  layout = rex.layout.block{ flavor = "com.fzdwx.rex-board.board" }
}'
```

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

0.13.1 使用 ETA 的固定列，依次为 **待办、进行中、待验收、已阻塞、已完成、待规划、已取消**。按 **Y** 切换已结束任务。新看板窗格默认隐藏已完成列及已取消卡片，升级已有窗格时保留已完成视图。旧版待验收记录迁入 `in_review`，自定义列中的任务回到待办。

点击列头 **+** 新建，待规划列预选待规划，其他列预选待办。可点状态或按 **Ctrl+T** 在两者之间切换。按 **M** 修改叶子任务状态，按 **A** 验收或 **Z** 退回。看板启动的执行成功后进入待验收，失败后进入已阻塞。外部会话通过 CLI 或 API 上报状态。

切回看板标签时，先显示缓存的卡片。距上次刷新满 1 秒时，看板会再检查一次更新。看板也会每 5 秒检查更新，断开连接时保留上一次成功同步的数据。

卡片优先显示 Agent 最近一次有内容的进度或验收结果，验收通过后仍可看到结果。尚无更新时显示任务描述。按 **/** 可以搜索这条更新的完整正文，按 **Enter** 打开原始描述和历史记录。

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
| 切换浅色和深色主题 | T |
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

在已登记的 Codex 或 Agy 终端按 **Ctrl+Shift+J**，或在该终端执行 `rex do -b "$REX_BLOCK" rex_board_session_tasks`。也可以在看板或详情按 **Q**，有多个关联会话时先选择。初次使用时可让 Agent 执行 `rex-board context` 登记终端，或在看板按 **S** 手动绑定。

右侧的 `com.fzdwx.rex-board.session` Block 通过 `terminal_id` 跟随终端当前绑定的 Agent 会话，按最近更新显示各看板中关联的未归档任务。再次打开会复用当前窗口内同一终端、同一服务的侧栏。按 **/** 搜索，单击任务或按 **Enter** 查看详情，按 **C** 评论，按 **F** 查看附件。**Esc** 退出输入或返回列表，**J** 跳回终端。解除关联或归档后任务会从侧栏移除。

远程使用 Rex 时，在客户端也将 `plugin/rex-board/shortcuts.lua` 复制到本地 Rex 配置目录下的 `rex-board/`，在本地 `init.lua` 加入一次 `require("rex-board.shortcuts").register()`，检查并重载配置即可启用终端快捷键。自定义服务地址或语言可写成 `require("rex-board.shortcuts").register({api_url = "http://127.0.0.1:4318", locale = "zh-CN"})`。地址由运行 Block 的服务器访问。

会话列表优先显示登记标题或关联的 Rex 终端标题，缺少标题时使用关联任务、草稿或工作目录。按 **S** 可搜索标题、Codex、Agy、Runtime 名称或完整会话 ID。可以给当前任务关联来源、执行、验收或相关会话。选中会话即可查看关联任务。CLI 从 `REX_BLOCK` 登记终端，也可以用 `rex-board --block block:UUID context` 显式指定。旧会话可在菜单里选「指定 Rex 终端」。可选择当前 Rex 会话的终端，也可先选其他 Rex 会话再选终端。跨会话跳转需要当前客户端支持 `session.select`。同一个终端最后一次登记的会话拥有跳转目标。解除任务关联后，历史记录仍可查看。

**F** 可选择本机文件或指定服务器路径。Linux 服务器路径使用绝对路径，下载时填写新的文件路径。附件保存在服务端附件目录，SQLite 保存文件名、大小和 SHA-256。

### 评论与 Mac 粘贴

在任务详情直接粘贴多行文本，或点击底部输入框输入。Ctrl+A 全选，Ctrl+C 复制整段草稿。Esc 退出输入，切换任务会在当前 Block 内保留各自的草稿，重载插件会清空草稿。编辑已有评论时，Esc 取消编辑并恢复原草稿。

点击 **＋ 附件** 或在输入框按 **Ctrl+O**。Rex 通过端口转发在本机浏览器打开仅对应此任务的上传窗口，有效期 10 分钟。可以选择、拖入或粘贴文件及截图，选择目录会上传 ZIP。每个文件或目录上限 32 MiB。上传完成后回到 Rex，按 Enter 将已附加的文件与评论一起发布，也可以只发附件。

评论默认保存在看板。点 **@** 或在输入框按 **Ctrl+G** 选择一个已绑定的会话，发送时会同时向当前 Codex 或 Agy 终端提交评论和任务编号。提交失败时保留评论并提示。时间线显示用户、系统、API 或 Agent 及会话短 ID，旧记录缺少作者时显示「作者未知」。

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

Agent 自行决定何时提交任务和更新。CLI 读取 `CODEX_THREAD_ID` 或 `ANTIGRAVITY_CONVERSATION_ID`，也可以用 `rex-board --provider codex --thread THREAD_ID context` 显式指定会话。默认按主机和 Provider 注册本地 Runtime，`--runtime ID` 可指定已有 Runtime。

| 操作 | CLI |
| --- | --- |
| 查询会话与任务 | `rex-board context`、`rex-board list` |
| 查询卡片详情、版本和退回意见 | `rex-board show TASK_ID` |
| 按当前版本提交操作 | `rex-board action TASK_ID '{"revision":3,"action":"comment","value":"已复测"}'` |
| 上传文件或 PNG 数据流 | `rex-board attach TASK_ID FILE`、`rex-board attach TASK_ID - < image.png` |
| 直接创建任务 | `rex-board create fix-search "修复搜索" "验证中文关键字匹配"` |
| 在项目中创建任务 | `rex-board --project 移动端 create fix-login "修复登录"` |
| 按项目查看本会话任务与草稿 | `rex-board --project 移动端 list`，未分组用 `rex-board --project "" list` |
| 修改或清空任务项目 | `rex-board project TASK_ID 移动端`、`rex-board project TASK_ID ""` |
| 仅提交草稿 | `rex-board draft search-idea "增加拼音搜索"` |
| 确认或放弃草稿 | `rex-board confirm DRAFT_ID`、`rex-board discard DRAFT_ID` |
| 更新已有卡片 | `rex-board progress TASK_ID "已定位问题"` |
| 回报阻塞或留言 | `rex-board blocked TASK_ID "等待权限"` 或 `rex-board comment TASK_ID "正在确认"` |
| 提交结果供验收 | `rex-board review TASK_ID "已修复，回归测试通过"` |

同一会话内的不同任务使用不同的请求键。在 `create`、`draft`、`track` 或 `list` 之前加 `--project 名称` 可以指定项目。重试时复用原请求键、项目、标题和描述，即可取回原记录。兼容命令 `track` 优先复用当前 Run 的任务，独立使用时等价于 `create`。执行 `rex-board --help` 查看全部命令。

直接接入看板、注册 Runtime、启动与取消执行、恢复会话的示例见 [HTTP API 指南](docs/api.zh-CN.md)。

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
| `composer.lua`、`clipboard.lua` | 评论输入与剪贴板附件上传 |
| `menu.lua`、`manage.lua`、`collaboration.lua`、`panes.lua` | 表单、任务与看板管理、会话与协作、分屏同步 |
| `plugin/rex-board/i18n.lua`、`en.lua`、`zh_cn.lua` | 语言选择与中英文文案 |

修改文案时，两个语言包中的键名和格式占位符应保持一致。集成测试通过 Rex CLI 使用独立的 socket、临时 SQLite 和 HTTP 服务，覆盖语言切换、窄屏布局、任务创建、筛选、草稿和验收。

```bash
go test ./...
go test -tags rex_integration ./internal/rexplugin -run TestLuaBoard -count=1
```

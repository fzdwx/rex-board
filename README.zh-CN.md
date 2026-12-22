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

每个 Block 单独记住筛选项。菜单里的数字包含任务和待确认草稿，进度条只统计同时满足项目和任务搜索条件的任务。

新建任务时会预填当前项目。在任务详情里按 **P** 可以修改项目，清空名称即可移回「未分组」。启用项目筛选时，保存后看板会跟随任务切换到目标项目。

## 语言与操作

在看板主界面按 **L** 切换简体中文（`zh-CN`）和英文（`en`）。每个 Block 单独保存语言，热加载后继续生效。语言设置仅影响界面文案，任务内容、Agent 输出和会话 ID 保留原文。

新建 Block 时优先使用 `locale` 参数。省略时依次读取 Rex Server 进程环境里的 `REX_BOARD_LOCALE`、`LC_ALL`、`LC_MESSAGES`、`LANG`，取第一个非空值。`zh_CN.UTF-8` 等中文区域设置使用简体中文，其他情况默认英文。旧版中文看板升级后沿用中文。

0.12.3 默认显示「待办」「进行中」「待验收」「已完成」。按 **B** 可以切换看板或调整列。窄屏只显示当前列的卡片。手动移动和 Agent 进度更新都会改变任务所在列。只有执行记录的旧任务在首次移动或更新前按最近一次 Run 归列。

切回看板标签时，先显示缓存的卡片。距上次刷新满 1 秒时，看板会再检查一次更新。看板也会每 5 秒检查更新，断开连接时保留上一次成功同步的数据。

卡片优先显示 Agent 最近一次有内容的进度或验收结果，验收通过后仍可看到结果。尚无更新时显示任务描述。按 **/** 可以搜索这条更新的完整正文，按 **Enter** 打开原始描述和历史记录。

每个看板有独立的卡片和列。只想按项目查看同一套流程时，在默认看板用 **P** 筛选就够了。点卡片展开右侧详情，窄屏会用整个面板显示详情。

以「改版登录页」为例，点 **新建子任务** 创建「适配窄屏」，再创建「验证键盘导航」，在前置编号里填窄屏任务的编号。父卡显示完成数和分段进度条，详情按依赖顺序分组。同一步里的任务可以并行。键盘导航卡会显示「等待 RB-…」，前置任务移到「已完成」后提示消失。点击关系标签可打开对应卡片。依赖只提供提示，手动移动和 Agent 上报都可以继续。

| 操作 | 快捷键 |
| --- | --- |
| 打开操作菜单，直接输入关键词筛选 | H 或 Shift+/，Esc 退出 |
| 创建、切换或重命名看板，新增、改名、移动列或删除空的自定义列 | B 或点击看板名 |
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

**F** 使用 Rex Server 主机上的绝对路径，单文件上限为 32 MiB。Linux 上的文件操作使用 curl 和 GNU coreutils，下载时请填写新的文件路径。附件内容保存在服务端附件目录中，SQLite 保存文件名、大小和 SHA-256。

### 评论与 Mac 粘贴

在任务详情直接粘贴多行文本，或点击底部输入框输入。Ctrl+A 全选，Ctrl+C 复制整段草稿。Esc 退出输入，切换任务会在当前 Block 内保留各自的草稿，重载插件会清空草稿。编辑已有评论时，Esc 取消编辑并恢复原草稿。

在运行 Rex 的 Mac 上执行一次 `bash scripts/install-mac-clipboard.command`。安装脚本备份本机 Rex 配置，加载 `rex-board-clipboard.lua`，把 **⌘V** 绑定到粘贴操作并检查、重载配置。其他窗格和普通文本会转给 Rex 的粘贴操作。若在 Rex 客户端自行绑定过 ⌘V，请检查快捷键优先级。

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

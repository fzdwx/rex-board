#!/bin/bash
set -euo pipefail
umask 077

# Bundle the canonical session shortcut with the clipboard installer for offline use.
script_dir="$(cd "$(dirname "$0")" && pwd)"
shortcuts="$script_dir/../plugin/rex-board/shortcuts.lua"
case "${1:-}" in
  --bundle)
    test -r "$shortcuts" || { echo "Run --bundle from the rex-board checkout." >&2; exit 1; }
    echo '#!/bin/bash'
    echo 'set -euo pipefail'
    echo 'umask 077'
    echo "write_shortcuts() { cat <<'SHORTCUTS_LUA'"
    cat "$shortcuts"
    echo 'SHORTCUTS_LUA'
    echo '}'
    echo 'install_session=yes'
    sed -n '/^# Start installer/,$p' "$0"
    exit 0
    ;;
  --with-session)
    test -r "$shortcuts" || { echo "Missing $shortcuts" >&2; exit 1; }
    write_shortcuts() { cat "$shortcuts"; }
    install_session=yes
    ;;
  "") install_session=no ;;
  *) echo "Usage: bash $0 [--with-session | --bundle]" >&2; exit 1 ;;
esac

# Start installer
if [[ "$(uname -s)" != Darwin ]]; then
  echo "请在 Mac 本机打开「终端」运行。当前机器是 $(uname -s)。 / Run in Terminal on your Mac." >&2
  exit 1
fi

# MacOS/Rex may be the GUI executable on case-insensitive volumes.
export PATH="$PATH:/usr/local/bin:/opt/homebrew/bin:$HOME/.local/bin"
rex_cli="$(command -v rex || true)"
if [[ -z "$rex_cli" ]]; then
  for binary in /Applications/Rex.app/Contents/Resources/rex "$HOME/Applications/Rex.app/Contents/Resources/rex"; do
    if [[ -x "$binary" && -f "$binary" ]]; then rex_cli="$binary"; break; fi
  done
fi

config="${REX_CONFIG:-${XDG_CONFIG_HOME:-$HOME/.config}/rex/init.lua}"
config_dir="$(dirname "$config")"
mkdir -p "$config_dir"
config_dir="$(cd "$config_dir" && pwd)"
entry="$(basename "$config")"
cd "$config_dir"
module=rex-board-clipboard.lua
files=("$entry" "$module")
if [[ "$install_session" == yes ]]; then
  mkdir -p rex-board
  files+=(rex-board/shortcuts.lua)
fi
backup="$(mktemp -d "$config_dir/board-backup.XXXXXXXX")"
mkdir -p "$backup/rex-board"
for file in "${files[@]}"; do
  if [[ -f "$file" ]]; then cp -p "$file" "$backup/$file"; fi
done

rollback() {
  echo "安装失败，正在恢复配置 / Restoring configuration from $backup" >&2
  for file in "${files[@]}"; do
    if [[ -f "$backup/$file" ]]; then
      cp -p "$backup/$file" "$file"
    else
      rm -f "$file"
    fi
  done
}
trap rollback EXIT
if [[ "$install_session" == yes ]]; then
  write_shortcuts > rex-board/shortcuts.lua
fi
cat > "$module" <<'LUA'
-- Runs on the Mac only when Paste is pressed. Read typed file URLs, never
-- interpret clipboard text as a path. Prefer text over images in rich text.
local readPasteboard = [=[
ObjC.import("AppKit")
function run(argv) {
  const board = $.NSPasteboard.generalPasteboard
  const items = board.pasteboardItems
  const paths = []
  if (!items || !items.count) return "{}"
  for (let i = 0; i < items.count; i++) {
    const item = items.objectAtIndex(i)
    const url = ObjC.unwrap(item.stringForType("public.file-url"))
    if (url) {
      const file = $.NSURL.URLWithString(url)
      if (file.isFileURL) paths.push(ObjC.unwrap(file.path))
    }
  }
  if (paths.length) return JSON.stringify({paths: paths})
  const types = ObjC.deepUnwrap(board.types) || []
  if (types.indexOf("public.utf8-plain-text") !== -1) return "{}"
  let png
  if (types.indexOf("public.png") !== -1) {
    png = board.dataForType("public.png")
  } else if (types.indexOf("public.tiff") !== -1) {
    const bitmap = $.NSBitmapImageRep.imageRepWithData(board.dataForType("public.tiff"))
    png = bitmap.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}))
  } else {
    return "{}"
  }
  if (!png.writeToFileAtomically(argv[0], true)) throw Error("PNG")
  return JSON.stringify({paths: [argv[0]]})
}
]=]

local prepare = [=[
set -euo pipefail
source_path=$1
temp_dir=$2
if [[ -d "$source_path" ]]; then
  /usr/bin/ditto -c -k --keepParent "$source_path" "$temp_dir/folder.zip"
  source_path="$temp_dir/folder.zip"
  echo folder
elif [[ -f "$source_path" ]]; then
  echo file
else
  exit 1
fi
size=$(/usr/bin/stat -f %z "$source_path")
(( size <= 33554432 )) || exit 1
/usr/bin/base64 -i "$source_path" | /usr/bin/tr -d '\r\n' > "$temp_dir/content"
echo "$size"
]=]

local function execute(argv)
  local result = rex.exec(argv, {timeout = 60})
  if not result or not result.ok then error("Rex Board clipboard command failed") end
  return result.stdout
end

local function paste(ctx)
  local function native()
    rex.client.queue("pane.paste")
  end
  if not ctx.block_id or not ctx.session_id then return native() end
  local info = rex.session.describe_block {block_id = ctx.block_id}
  if not info or info.block.creator_name ~= "com.fzdwx.rex-board" then return native() end
  local function call(method, args)
    return rex.call("block.method", {
      session_id = ctx.session_id, block_id = ctx.block_id, method = method, args = args,
    })
  end
  local status = call("status", {})
  local task = status and status.comment_task_id
  if not task then return native() end

  local dir, input
  local ok, result = pcall(function()
    dir = execute({"/usr/bin/mktemp", "-d", "-t", "rex-board"}):gsub("\n$", "")
    local raw = execute({"/usr/bin/osascript", "-l", "JavaScript", "-e", readPasteboard, dir .. "/clipboard.png"})
    local items = assert(rex.json.decode(raw))
    if not items.paths then return "text" end
    for _, path in ipairs(items.paths) do
      local meta = execute({"/bin/bash", "-c", prepare, "rex-board", path, dir})
      local kind, size = meta:match("^(%a+)\n(%d+)")
      local name = assert(path:match("([^/]+)/?$"))
      if kind == "folder" then name = name .. ".zip" end
      local token = execute({"/usr/bin/uuidgen"}):gsub("\n$", "")
      input = assert(io.open(dir .. "/content", "rb"))
      local offset, length = 0, math.ceil(tonumber(size) / 3) * 4
      repeat
        local data = input:read(262144) or ""
        if #data == 0 and length > 0 then error("Incomplete file") end
        local reply = call("clipboard_upload", {
          task = task, token = token, name = name, size = tonumber(size), offset = offset, data = data,
        })
        if not reply then error("Rex Board upload unavailable") end
        if not reply.ok then return "rejected" end
        offset = offset + #data
      until offset >= length
      input:close()
      input = nil
    end
  end)
  if input then input:close() end
  if dir and dir:sub(1, 1) == "/" then
    for _, name in ipairs({"clipboard.png", "folder.zip", "content"}) do os.remove(dir .. "/" .. name) end
    rex.exec({"/bin/rmdir", dir})
  end
  if not ok then
    call("clipboard_upload", {task = task, failed = true})
    rex.log("Rex Board clipboard failed")
  elseif result == "text" then
    native()
  end
end

rex.action {name = "rex_board_paste", title = "Rex Board · Paste", run = paste}
rex.bind("cmd+v", "rex_board_paste")
LUA

touch "$entry"
if ! grep -Eq "^[[:space:]]*require[[:space:]]*[(]?[[:space:]]*['\"]rex-board-clipboard['\"]" "$entry"; then
  printf '\nrequire("rex-board-clipboard")\n' >> "$entry"
fi
if [[ "$install_session" == yes ]] &&
   ! grep -Eq "^[[:space:]]*require[[:space:]]*[(]?[[:space:]]*['\"]rex-board[.]shortcuts['\"]" "$entry"; then
  printf '\nrequire("rex-board.shortcuts").register({locale = "zh-CN"})\n' >> "$entry"
fi

if [[ -n "$rex_cli" ]]; then
  "$rex_cli" config check "$config_dir/$entry"
fi
trap - EXIT
printf '已写入 / Installed: %s\n备份 / Backup: %s\n' "$config_dir/$entry" "$backup"
if [[ -n "$rex_cli" ]] && "$rex_cli" --autostart=false config reload; then
  echo "已重载 / Reloaded."
else
  echo "请在 Mac 的 Rex 命令面板执行 Reload Config。 / Run Reload Config in Rex on this Mac."
fi
echo "⌘V  粘贴附件 / Paste attachments"
if [[ "$install_session" == yes ]]; then
  echo "Ctrl+Shift+J  会话任务 / Session tasks"
fi

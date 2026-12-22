#!/bin/bash
set -euo pipefail
umask 077
if [[ "$(uname -s)" != Darwin ]]; then
  echo "Run this installer on the Mac running Rex." >&2
  exit 1
fi
export PATH="/usr/local/bin:/opt/homebrew/bin:$PATH"
rex_cli="$(command -v rex || true)"
if [[ -z "$rex_cli" ]]; then
  for binary in /Applications/Rex.app/Contents/{MacOS,Resources}/rex "$HOME"/Applications/Rex.app/Contents/{MacOS,Resources}/rex; do
    if [[ -x "$binary" ]]; then rex_cli="$binary"; break; fi
  done
fi
if [[ -z "$rex_cli" ]]; then
  echo "Install the Rex CLI from Rex for Mac first." >&2
  exit 1
fi
config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/rex"
mkdir -p "$config_dir"
cd "$config_dir"
backup="$(mktemp -d "$config_dir/board-backup.XXXXXXXX")"
module=rex-board-clipboard.lua
for file in init.lua "$module"; do
  if [[ -f "$file" ]]; then cp -p "$file" "$backup/$file"; fi
done
rollback() {
  for file in init.lua "$module"; do
    if [[ -f "$backup/$file" ]]; then
      cp -p "$backup/$file" "$file"
    else
      rm -f "$file"
    fi
  done
}
trap rollback EXIT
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

if ! grep -Fqx 'require("rex-board-clipboard")' init.lua 2>/dev/null; then
  printf '\nrequire("rex-board-clipboard")\n' >> init.lua
fi
"$rex_cli" config check "$config_dir/init.lua"
"$rex_cli" config reload
trap - EXIT
printf 'Rex Board · ⌘V 已启用 / Paste enabled. Backup: %s\n' "$backup"

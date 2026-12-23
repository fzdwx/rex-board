local api = require("rex-board.api")
local attachments = {}

function attachments.size(bytes)
  if bytes >= 1048576 then return string.format("%.1f MB", bytes / 1048576) end
  if bytes >= 1024 then return string.format("%.1f KB", bytes / 1024) end
  return bytes .. " B"
end

function attachments.kind(file)
  local ext = file.name:match("%.([%w]+)$")
  return ext and ext:sub(1, 5):upper() or "FILE"
end

function attachments.image(file)
  local ext = attachments.kind(file)
  return ext == "PNG" or ext == "JPG" or ext == "JPEG" or ext == "GIF"
end

-- Only request visible images, after the text has been drawn. Keep the small
-- per-cell styles with this task so they leave memory with its thumbnails.
local function load(s, file)
  local cache = s.cache
  if cache.thumbnailTask ~= file.task_id then
    cache.thumbnailTask, cache.thumbnails = file.task_id, {}
  end
  local tiles = cache.thumbnails
  if tiles[file.id] then return tiles[file.id] end
  local tile = {}
  tiles[file.id] = tile
  s.block:after(0.05, function(b)
    local current = b.cache.selected
    if not current or current.task.id ~= file.task_id or b.cache.mode ~= "detail" then
      tiles[file.id] = nil
      return
    end
    local result = api.preview(b, file)
    if not result or result.kind ~= "image" then return end
    local rows = result.rows
    for y = 1, #rows, 2 do
      local line = {}
      for x = 1, #rows[y], 6 do
        local style = rex.tui.style {
          fg = "#" .. rows[y]:sub(x, x + 5), bg = "#" .. rows[y + 1]:sub(x, x + 5),
        }
        table.insert(line, style("▀"))
      end
      table.insert(tile, line)
    end
  end)
  return tile
end

function attachments.thumbnail(s, file, x, y, index)
  if s.cache.mode ~= "detail" then return end
  local tile = load(s, file)
  local line = tile[index - math.floor((4 - #tile) / 2)]
  if not line then return end
  local left = x + math.floor((12 - #line) / 2)
  for i, span in ipairs(line) do s.frame:print(left + i - 1, y, span) end
end

function attachments.rows(s, row, part, w, file)
  local c, t = s.colors, s.t
  local kind, size = attachments.kind(file), attachments.size(file.size)
  local thumb = attachments.image(file) and w >= 48 and s.height >= 28
  local height = thumb and 4 or 2
  local inset = thumb and 14 or 2
  local button = rex.text.width(t.preview) + 2
  local right = w - button - 4
  for i = 1, height do
    local parts = row()
    part(parts, 0, w, "", c.body, c.canvas, "preview", file)
    if thumb then
      part(parts, 1, 12, "", c.body, c.input, "preview", file, false, i)
    end
    if i == height / 2 then
      part(parts, inset, right - inset - 1, file.name, c.ink, c.canvas, "preview", file, true)
      part(parts, right, button, " " .. t.preview, c.accent, c.tint, "preview", file, true)
      part(parts, w - 3, 3, " ⋯", c.body, c.input, "fileActions", file.id, true)
    elseif i == height / 2 + 1 then
      part(parts, inset, w - inset - 1, kind .. "  ·  " .. size, c.muted, c.canvas, "preview", file)
    end
  end
end

return attachments

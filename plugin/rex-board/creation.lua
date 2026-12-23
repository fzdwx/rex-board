local api = require("rex-board.api")
local i18n = require("rex-board.i18n")
local attachments = require("rex-board.attachments")
local creation = {}

function creation.begin(block)
  local cache = block.cache
  cache.transfer = nil
  cache.creation = {
    id = block.id .. "/" .. tostring(rex.time.monotonic()),
    files = {}, index = 0,
  }
end

-- Draw the pending row before the synchronous upload. A cancelled form or
-- removed row can never send a queued upload to a later task.
local function upload(block, item)
  local cache, form = block.cache, block.cache.creation
  item.error, cache.formError = nil, nil
  block:after(0.03, function(b)
    if b.cache.creation ~= form or item.removed then return end
    local result, err = api.stage(b, item)
    if b.cache.formError == "uploading" then b.cache.formError = nil end
    if result and result.id then
      item.id, item.size, item.image = result.id, result.size, nil
    else
      item.error = err or "fileError"
    end
  end)
end

function creation.add(block, item)
  local form = block.cache.creation
  table.insert(form.files, item)
  form.index = #form.files
  upload(block, item)
end

function creation.path(block)
  local cache = block.cache
  if cache.focus == "path" then
    cache.focus, cache.path = cache.creation.previous, nil
  else
    cache.creation.previous = cache.focus
    cache.focus, cache.path = "path", rex.tui.field {}
  end
  cache.formError = nil
end

function creation.addPath(block)
  local cache = block.cache
  local path = cache.path.text
  local name = path:match("([^/]+)$")
  if path:sub(1, 1) ~= "/" or not name then
    cache.formError = "fileError"
    return
  end
  creation.path(block)
  creation.add(block, {name = name, path = path})
end

function creation.move(form, delta)
  form.index = math.min(#form.files, math.max(1, form.index + delta))
end

function creation.remove(block, index)
  local cache, form = block.cache, block.cache.creation
  local item = form.files[index]
  if not item then return end
  if item.id then
    local _, err = api.discard(block, {item.id})
    if err then cache.formError = err return end
  end
  item.removed = true
  table.remove(form.files, index)
  creation.move(form, 0)
  cache.formError = nil
end

function creation.retry(block, index)
  local item = block.cache.creation.files[index]
  if item and item.error then upload(block, item) end
end

function creation.cancel(block)
  local cache, ids = block.cache, {}
  for _, item in ipairs(cache.creation.files) do
    if item.id then table.insert(ids, item.id) end
  end
  cache.creation, cache.transfer, cache.mode, cache.path = nil, nil, "board", nil
  api.discard(block, ids)
end

function creation.submit(block)
  local cache, ids = block.cache, {}
  if cache.transfer then return nil, "uploading" end
  for index, item in ipairs(cache.creation.files) do
    if not item.id then
      cache.creation.index = index
      return nil, item.error and "retryFiles" or "uploading"
    end
    table.insert(ids, item.id)
  end
  return api.create(block, ids)
end

function creation.draw(s, x, y, w, height)
  local cache, t, c = s.cache, s.t, s.colors
  local form = cache.creation
  local count = #form.files
  if height >= 3 then
    local heading = t.files .. (count > 0 and "  " .. count or "")
    s:write(x, y, heading, c.body, c.paper, true)
    local start = rex.text.width(heading) + 3
    s:write(x + start, y, t.attachHint, c.muted, c.paper, false, w - start)
    y, height = y + 1, height - 1
    if count == 0 then return end
  end
  local first = math.max(1, math.min(form.index, count - height + 1))
  for i = first, math.min(count, first + height - 1) do
    local item = form.files[i]
    local row = y + i - first
    local bg = item.error and c.dangerTint or (i == form.index and c.tint or c.input)
    local fg = item.error and c.danger or c.body
    s:fill(x, row, w, 1, bg)
    s:hit(x, row, w, 1, "selectFile", i)
    local right = x + w - 3
    s:button(right, row, 3, 1, "×", fg, bg, "removeFile", i)
    local status = item.id and attachments.size(item.size) or t.uploading
    if item.error then
      local size = rex.text.width(t.retry) + 2
      right = right - size
      s:button(right, row, size, 1, t.retry, c.danger, c.paper, "retryFile", i)
      status = i18n.error(t, item.error)
    end
    local limit = math.min(rex.text.width(status), math.floor((right - x) / 2))
    s:write(right - limit - 1, row, status, fg, bg, false, limit)
    local prefix = count > height and (i .. "/" .. count .. " ") or (item.id and "✓ " or "")
    s:write(x + 1, row, prefix .. item.name, fg, bg, i == form.index, right - x - limit - 3)
  end
  if count == 0 then
    s:write(x, y, t.attachHint, c.muted, c.paper, false, w)
  end
end

return creation

local api = require("rex-board.api")
local model = require("rex-board.model")
local panes = require("rex-board.panes")
local clipboard = {}

local maxSize = 32 * 1024 * 1024

function clipboard.target(block)
  local cache = block.cache
  if cache.mode == "detail" and cache.selected then return cache.selected.task.id end
end

local function upload(block, name, data)
  local cache = block.cache
  local task = cache.selected.task
  local result, err = api.file(block, task, {name = name, image = data})
  cache.formError = err
  if not result then return {ok = false, error = err} end
  local notice = {task = task.id, name = name}
  cache.uploaded = notice
  block:after(5, function(b)
    if b.cache.uploaded == notice then b.cache.uploaded = nil end
  end)
  model.refresh(block)
  panes.changed(block)
  return {ok = true}
end

function clipboard.image(block, text)
  if not text:match("^data:image/png;base64,") then return false end
  local data = text:gsub("%s", ""):match("^data:image/png;base64,([%w+/=]+)$")
  if data and #data % 4 == 0 and #data / 4 * 3 - #data:match("=*$") <= maxSize then
    upload(block, "clipboard.png", data)
  else
    block.cache.formError = "fileError"
  end
  return true
end

-- One ordered transfer per pane. Commit only after checking the task and the
-- exact encoded length, including the final chunk's padding.
local function receive(block, args)
  local cache = block.cache
  if not args.task or args.task ~= clipboard.target(block) then
    return {ok = false, error = "target"}
  end
  local function reject()
    cache.formError = "fileError"
    return {ok = false, error = "fileError"}
  end
  if args.failed then
    cache.transfer = nil
    return reject()
  end
  local data = args.data
  if not data or #data > 262144 or #data % 4 ~= 0 or data:find("[^%w+/=]") then return reject() end
  local current = cache.transfer
  if args.offset == 0 then
    if not args.name or not args.token or not args.size or args.size < 0 or args.size > maxSize then
      return reject()
    end
    current = {task = args.task, name = args.name, token = args.token, size = args.size, offset = 0, parts = {}}
    cache.transfer, cache.formError = current, nil
  end
  if not current or current.task ~= args.task or current.token ~= args.token or current.offset ~= args.offset then
    return reject()
  end
  local length = math.ceil(current.size / 3) * 4
  local nextOffset = current.offset + #data
  if nextOffset > length or (nextOffset < length and (#data ~= 262144 or data:find("="))) then
    cache.transfer = nil
    return reject()
  end
  table.insert(current.parts, data)
  current.offset = nextOffset
  if nextOffset < length then
    current.updated = rex.time.monotonic()
    return {ok = true}
  end
  cache.transfer = nil
  if length / 4 * 3 - #data:match("=*$") ~= current.size then return reject() end
  return upload(block, current.name, table.concat(current.parts))
end

clipboard.method = {
  args = {
    type = "object",
    properties = {
      task = {type = "string"}, token = {type = "string"}, name = {type = "string"},
      size = {type = "integer"}, offset = {type = "integer"}, data = {type = "string"},
      failed = {type = "boolean"},
    },
  },
  run = receive,
}

return clipboard

local api = require("rex-board.api")
local model = require("rex-board.model")
local panes = require("rex-board.panes")
local menu = require("rex-board.menu")
local creation = require("rex-board.creation")
local clipboard = {}

local maxSize = 32 * 1024 * 1024

function clipboard.target(block)
  local cache = block.cache
  if cache.mode == "new" then return cache.creation.id end
  if not cache.selected then return end
  local id = cache.selected.task.id
  if cache.mode == "detail" or (cache.mode == "menu" and cache.menu.uploadTarget == id) then return id end
end

local function draft(cache, id)
  local field = cache.comments[id] or {left = "", right = ""}
  cache.comments[id] = field
  return field.original or field
end

local function ownerID(block)
  local info = rex.session.describe_block {block_id = block.id}
  local owner = info and info.block and info.block.owner
  if not owner then
    local session = rex.session.view {}
    local result = session and rex.call("client.list", {session_id = session.session_id, kinds = {"app"}})
    local clients = result and result.clients or {}
    if #clients ~= 1 then return end
    owner = clients[1].client_id
  end
  return owner
end

local function openWindow(owner, window)
  local opened = rex.exec({"rex", "--autostart=false", "-C", owner, "open", window.url}, {timeout = 12})
  if not opened or not opened.ok then return "openFailed" end
end

function clipboard.preview(block, file)
  local owner = ownerID(block)
  if not owner then return "openFailed" end
  local window, err = api.previewWindow(block, file)
  if not window then return err end
  return openWindow(owner, window)
end

function clipboard.pick(block)
  local cache = block.cache
  local owner = ownerID(block)
  if not owner then return "openFailed" end
  if cache.menu and cache.menu.uploadTarget ~= cache.selected.task.id then return "conflict" end
  local task = cache.selected.task
  local window, err = api.uploadWindow(block, task)
  if not window then return err end
  if not window.url:match("^http://127%.0%.0%.1:%d+/%w+$") then return "invalidURL" end
  err = openWindow(owner, window)
  if err then return err end
  local field = draft(cache, task.id)
  field.uploads = field.uploads or {}
  field.uploads[window.upload_id] = true
  if cache.mode == "menu" then menu.close(block) end
  cache.mode, cache.composing, cache.formError = "detail", task.id, nil
end

function clipboard.attached(block, file)
  local cache = block.cache
  local field = draft(cache, file.task_id)
  field.files = field.files or {}
  field.files[file.id] = true
  if cache.menu and cache.menu.uploadTarget == file.task_id then menu.close(block) end
end

function clipboard.pending(task, field)
  local files = {}
  if not field or field.editing then return files end
  for _, file in ipairs(task.attachments or {}) do
    if not file.comment_id and ((field.files and field.files[file.id]) or
      (field.uploads and field.uploads[file.upload_id])) then
      table.insert(files, file)
    end
  end
  return files
end

local function upload(block, name, data)
  local cache = block.cache
  if cache.mode == "new" then
    if cache.focus == "path" and cache.path.text == "" then creation.path(block) end
    creation.add(block, {name = name, image = data})
    return {ok = true}
  end
  local task = cache.selected.task
  local result, err = api.file(block, task, {name = name, image = data})
  cache.formError = err
  if not result then return {ok = false, error = err} end
  clipboard.attached(block, result)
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

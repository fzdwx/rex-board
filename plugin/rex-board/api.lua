local api = {}

local function trim(value)
  return (value:match("^%s*(.-)%s*$"))
end

function api.url(block)
  local value = trim(block.options.api_url or block.state.options.api_url or "")
  if value == "" then return "http://127.0.0.1:4318" end
  return (value:gsub("/+$", ""))
end

-- Keep user input out of the command line. Only the URL is passed to curl.
local function request(block, path, body, file)
  local base = api.url(block)
  if not base:match("^https?://[^/%s?#]+[^%s?#]*$") then
    return nil, "invalidURL"
  end

  local argv = {
    "curl", "-q", "--silent", "--globoff", "--proto", "=http,https",
    "--max-time", "3", "--write-out", "\n%{http_code}", "--url", base .. path,
  }
  local opts = { timeout = 4 }
  if file then
    opts.timeout = 35
    table.insert(argv, "--max-time")
    table.insert(argv, "30")
    if file.output then
      for _, arg in ipairs({"--fail", "--output", file.output}) do
        table.insert(argv, arg)
      end
    else
      if file.image then
        opts.stdin = file.image
        table.insert(argv, "--header")
        table.insert(argv, "Content-Transfer-Encoding: base64")
      end
      table.insert(argv, "--data-binary")
      table.insert(argv, "@" .. (file.path or "-"))
    end
  elseif body then
    opts.stdin = assert(rex.json.encode(body))
    table.insert(argv, "--header")
    table.insert(argv, "Content-Type: application/json")
    table.insert(argv, "--data-binary")
    table.insert(argv, "@-")
  end

  local response = rex.exec(argv, opts)
  if not response then return nil, "curlFailed" end
  if response.timed_out or response.code == 28 then return nil, "timeout" end
  if not response.ok and file then return nil, "fileError" end
  if not response.ok then return nil, "offline" end

  local text, code = response.stdout:match("^(.*)\n(%d%d%d)$")
  if not code then return nil, "incomplete" end
  if code:sub(1, 1) ~= "2" then return nil, tonumber(code) end
  if file and file.output then return {} end
  local data = rex.json.decode(text, { mark_arrays = true })
  if type(data) ~= "table" then return nil, "invalidData" end
  return data
end

function api.snapshot(block, all)
  local board, err = request(block, all and "/api/board?archived=all" or "/api/board")
  if not board then return nil, err end
  if type(board.tasks) ~= "table" or type(board.runtimes) ~= "table"
    or type(board.sessions) ~= "table" then
    return nil, "incompleteBoard"
  end
  return board
end

function api.create(block, ids)
  local cache = block.cache
  return request(block, "/api/tasks", {
    board_id = block.state.board_id, column_id = cache.initialStatus, request_id = cache.creation.id,
    title = trim(cache.title.text), project = trim(cache.project.text),
    description = trim(cache.description.left .. cache.description.right),
    staged_files = #ids > 0 and ids or nil,
  })
end

function api.setProject(block, id, project)
  return request(block, "/api/tasks/" .. id .. "/project", { project = trim(project) })
end

function api.decide(block, id, state)
  return request(block, "/api/tracking/drafts/" .. id, { state = state })
end

function api.accept(block, id)
  return request(block, "/api/tasks/" .. id .. "/updates", { state = "done" })
end

function api.change(block, task, action)
  action.actor = "user"
  action.revision = task.revision
  return request(block, "/api/tasks/" .. task.id .. "/actions", action)
end

function api.bind(block, session, id)
  return request(block, "/api/sessions/" .. session.id .. "/block", {block_id = id})
end

function api.board(block, board, action)
  if not board then return request(block, "/api/boards", action) end
  action.revision = board.revision
  return request(block, "/api/boards/" .. board.id .. "/actions", action)
end

function api.preview(block, file)
  return request(block, "/api/tasks/" .. file.task_id .. "/attachments/" .. file.id .. "/preview")
end

function api.previewWindow(block, file)
  local path = "/api/tasks/" .. file.task_id .. "/attachments/" .. file.id .. "/preview-link"
  local window, err = request(block, path, {locale = block.state.locale})
  if not window then return nil, err end
  if type(window.url) ~= "string" then return nil, "previewFailed" end
  if window.url:match("^/preview/%w+$") then window.url = api.url(block) .. window.url end
  if not window.url:match("^https?://[%w%.%-%[%]:]+/[%w%._%-%/]*preview/%w+$") then return nil, "invalidURL" end
  return window
end

function api.uploadWindow(block, task)
  return request(block, "/api/tasks/" .. task.id .. "/upload-window", {locale = block.state.locale})
end

local function encodeName(name)
  return (name:gsub("([^%w%._%-])", function(c) return string.format("%%%02X", c:byte()) end))
end

function api.fileSize(path)
  local stat = rex.exec({"stat", "-Lc", "%s:%f", "--", path}, {timeout = 2})
  return stat and stat.ok and tonumber(stat.stdout:match("^(%d+):8%x%x%x"))
end

function api.stage(block, file)
  if file.path then
    local size = api.fileSize(file.path)
    if not size or size > 33554432 then return nil, "fileError" end
  end
  return request(block, "/api/tasks/staged-files?name=" .. encodeName(file.name), nil, file)
end

function api.discard(block, ids)
  if #ids > 0 then return request(block, "/api/tasks/staged-files/discard", {ids = ids}) end
end

function api.file(block, task, file)
  local path = "/api/tasks/" .. task.id .. "/attachments"
  if file.id then
    path = path .. "/" .. file.id
    if file.output then
      -- Publish only complete downloads. A hard link fails if the destination exists.
      local dir = file.output:match("^(/.*/)[^/]+$") or "/"
      local tmp = rex.exec({"mktemp", dir .. ".rex-board.XXXXXXXX"}, {timeout = 2})
      if not tmp or not tmp.ok then return nil, "fileError" end
      local name = tmp.stdout:gsub("\n$", "")
      local result, err = request(block, path, nil, {output = name})
      if result then
        local link = rex.exec({"ln", "-T", "--", name, file.output}, {timeout = 2})
        if not link or not link.ok then result, err = nil, "fileError" end
      end
      rex.exec({"rm", "-f", "--", name}, {timeout = 2})
      return result, err
    end
    return request(block, path .. "/delete", { revision = task.revision })
  end
  local name = encodeName(file.name)
  return request(block, path .. "?actor=user&revision=" .. task.revision .. "&name=" .. name, nil, file)
end

return api

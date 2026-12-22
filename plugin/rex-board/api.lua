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
local function request(block, path, body)
  local base = api.url(block)
  if not base:match("^https?://[^/%s?#]+[^%s?#]*$") then
    return nil, "请检查 api_url 地址"
  end

  local argv = {
    "curl", "-q", "--silent", "--globoff", "--proto", "=http,https",
    "--max-time", "3", "--write-out", "\n%{http_code}", "--url", base .. path,
  }
  local opts = { timeout = 4 }
  if body then
    opts.stdin = assert(rex.json.encode(body))
    table.insert(argv, "--header")
    table.insert(argv, "Content-Type: application/json")
    table.insert(argv, "--data-binary")
    table.insert(argv, "@-")
  end

  local response = rex.exec(argv, opts)
  if not response then return nil, "无法启动 curl" end
  if response.timed_out or response.code == 28 then return nil, "请求超时" end
  if not response.ok then return nil, "无法连接 rex-boardd" end

  local text, code = response.stdout:match("^(.*)\n(%d%d%d)$")
  if not code then return nil, "响应不完整" end
  if code:sub(1, 1) ~= "2" then return nil, "服务返回 HTTP " .. code end
  local data = rex.json.decode(text, { mark_arrays = true })
  if type(data) ~= "table" then return nil, "服务返回的数据格式异常" end
  return data
end

function api.snapshot(block)
  local board, err = request(block, "/api/board")
  if not board then return nil, err end
  if type(board.tasks) ~= "table" or type(board.runtimes) ~= "table"
    or type(board.sessions) ~= "table" then
    return nil, "看板数据不完整"
  end
  return board
end

function api.create(block, title, description)
  return request(block, "/api/tasks", { title = trim(title), description = trim(description) })
end

function api.policy(block, row, mode)
  return request(block, "/api/tracking/policy", { scope = row.scope, id = row.id, mode = mode })
end

function api.decide(block, id, state)
  return request(block, "/api/tracking/drafts/" .. id, { state = state })
end

function api.accept(block, id)
  return request(block, "/api/tasks/" .. id .. "/updates", { state = "done" })
end

return api

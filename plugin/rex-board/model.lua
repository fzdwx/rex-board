local model = {}

-- /api/board orders each task's runs by creation time, newest first.
-- Old snapshots only carried runs. New cards have an independent workflow.
local states = {
  pending  = { lane = 1, label = "待办" },
  failed   = { lane = 1, label = "执行失败" },
  canceled = { lane = 1, label = "已取消" },
  queued   = { lane = 2, label = "排队中" },
  running  = { lane = 2, label = "执行中" },
  success  = { lane = 4, label = "已完成" },
}

model.workflow = {
  todo = { lane = 1, label = "待办" },
  in_progress = { lane = 2, label = "进行中" },
  review = { lane = 3, label = "待验收" },
  done = { lane = 4, label = "已完成" },
}

local function settings(board)
  local rows, overrides = {}, {}
  for _, p in ipairs(board.policies or {}) do
    overrides[p.scope .. ":" .. p.id] = p.mode
  end
  local function add(scope, id, label)
    local key = scope .. ":" .. id
    table.insert(rows, { scope = scope, id = id, key = key, label = label,
      mode = overrides[key] or "inherit" })
  end
  add("global", "", "全局默认")
  add("provider", "codex", "Codex")
  add("provider", "agy", "Agy")
  local providers = {}
  for _, runtime in ipairs(board.runtimes) do
    providers[runtime.id] = runtime.provider
    add("runtime", runtime.id, "环境 · " .. model.line(runtime.name))
  end
  for _, session in ipairs(board.sessions) do
    local provider = providers[session.runtime_id] or ""
    add("session", session.id, provider .. " · " .. model.line(session.provider_session_id))
  end
  return rows
end

function model.status(run)
  if not run then return states.pending end
  return states[run.status] or { lane = 1, label = "未知状态" }
end

function model.line(value)
  return ((value or ""):gsub("[%c%s]+", " "):gsub("^ ", ""):gsub(" $", ""))
end

function model.date(timestamp, format)
  local seconds = timestamp and rex.time.parse(timestamp)
  if not seconds then return "" end
  return os.date(format or "%Y-%m-%d %H:%M", math.floor(seconds))
end

local function index(items)
  local result = {}
  for _, item in ipairs(items) do result[item.id] = item end
  return result
end

function model.source(cache, run)
  local runtime = cache.runtimes[run.runtime_id]
  local session = cache.sessions[run.session_id]
  local provider = runtime and runtime.provider
  local name = ({ codex = "Codex", agy = "Agy" })[provider] or provider
  local runtimeName = runtime and runtime.name or run.runtime_id
  local sessionID = session and session.provider_session_id or run.session_id
  return name, model.line(runtimeName), model.line(sessionID)
end

function model.load(cache, board)
  cache.drafts = board.drafts or {}
  cache.settings = settings(board)
  cache.runtimes = index(board.runtimes)
  cache.sessions = index(board.sessions)
  cache.synced = model.date(board.generated_at, "%H:%M:%S")
  cache.cards = {}
  for _, task in ipairs(board.tasks) do
    local runs = task.runs or {}
    local updates = task.updates or {}
    local status = updates[1] and model.workflow[updates[1].state] or model.status(runs[1])
    local ref = "#" .. task.id:gsub("^task_", ""):sub(1, 6):upper()
    local terms = { task.id, ref, task.title, task.description or "", status.label }
    local origin
    for _, update in ipairs(updates) do
      local session = cache.sessions[update.session_id]
      if session then
        origin = session
        local runtime = cache.runtimes[session.runtime_id]
        table.insert(terms, session.provider_session_id .. " " .. session.id .. " " .. (runtime and runtime.provider or ""))
      end
    end
    for _, run in ipairs(runs) do
      local provider, runtime, session = model.source(cache, run)
      table.insert(terms, table.concat({
        provider or "", runtime, session, run.runtime_id or "", run.session_id or "",
      }, " "))
    end
    table.insert(cache.cards, {
      task = task, runs = runs, status = status, updates = updates, origin = origin,
      title = model.line(task.title), description = model.line(task.description),
      ref = ref,
      created = model.date(task.created_at, "%m/%d %H:%M"),
      search = table.concat(terms, " "):lower(),
    })
  end
end

function model.select(block, lane, row)
  local cache, state = block.cache, block.state
  local cards = cache.lanes[lane]
  state.lane = lane
  cache.row = math.max(1, math.min(row, #cards))
  cache.selected = cards[cache.row]
  state.selected = cache.selected and cache.selected.task.id
end

function model.filter(block, searching)
  local cache, state = block.cache, block.state
  local query = model.line(cache.query):lower()
  cache.lanes = { {}, {}, {}, {} }
  cache.count = 0
  local matchLane, matchRow
  for _, card in ipairs(cache.cards) do
    if query == "" or card.search:find(query, 1, true) then
      local lane = card.status.lane
      table.insert(cache.lanes[lane], card)
      cache.count = cache.count + 1
      if card.task.id == state.selected then
        matchLane, matchRow = lane, #cache.lanes[lane]
      end
    end
  end

  -- Keep the same task selected when a new run moves it to another lane.
  local lane = matchLane or state.lane
  if searching and #cache.lanes[lane] == 0 then
    for i, cards in ipairs(cache.lanes) do
      if #cards > 0 then lane = i break end
    end
  end
  model.select(block, lane, matchRow or (searching and 1) or cache.row)
  if cache.mode == "detail" and not matchLane then cache.mode = "board" end
end

return model

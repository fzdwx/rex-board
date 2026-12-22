local api = require("rex-board.api")
local i18n = require("rex-board.i18n")
local projects = require("rex-board.projects")
local model = {}

-- /api/board orders each task's runs by creation time, newest first.
-- Old snapshots only carried runs. New cards have an independent workflow.
local states = {
  pending  = { lane = 1, key = "todo" },
  failed   = { lane = 1, key = "failed" },
  canceled = { lane = 1, key = "canceled" },
  queued   = { lane = 2, key = "queued" },
  running  = { lane = 2, key = "running" },
  success  = { lane = 4, key = "done" },
}

model.workflow = {
  todo = { lane = 1, key = "todo" },
  in_progress = { lane = 2, key = "in_progress" },
  review = { lane = 3, key = "review" },
  done = { lane = 4, key = "done" },
}

function model.status(run)
  if not run then return states.pending end
  return states[run.status] or { lane = 1, key = "unknown" }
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

function model.providerName(runtime)
  local provider = runtime and runtime.provider
  return ({ codex = "Codex", agy = "Agy" })[provider] or provider
end

function model.source(cache, run)
  local runtime = cache.runtimes[run.runtime_id]
  local session = cache.sessions[run.session_id]
  local name = model.providerName(runtime)
  local runtimeName = runtime and runtime.name or run.runtime_id
  local sessionID = session and session.provider_session_id or run.session_id
  return name, model.line(runtimeName), model.line(sessionID)
end

function model.load(cache, board)
  cache.allDrafts = board.drafts or {}
  cache.runtimes = index(board.runtimes)
  cache.sessions = index(board.sessions)
  cache.synced = model.date(board.generated_at, "%H:%M:%S")
  cache.cards = {}
  for _, task in ipairs(board.tasks) do
    local runs = task.runs or {}
    local updates = task.updates or {}
    local status = updates[1] and model.workflow[updates[1].state] or model.status(runs[1])
    local ref = "#" .. task.id:gsub("^task_", ""):sub(1, 6):upper()
    local terms = { task.id, ref, task.title, task.description or "", task.project or "", i18n.searchTerms(status.key) }
    local latestSession, preview, previewKey, previewAt
    for _, update in ipairs(updates) do
      -- Newest first. Accepting a review normally adds a message-free entry.
      if not preview then
        local message = model.line(update.message)
        if message ~= "" then
          preview = message
          previewAt = update.created_at
          previewKey = update.state == "review" and "result" or "updateLabel"
          table.insert(terms, message)
        end
      end
      local session = cache.sessions[update.session_id]
      if session then
        latestSession = latestSession or session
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
      task = task, runs = runs, status = status, updates = updates, latestSession = latestSession,
      title = model.line(task.title), description = model.line(task.description),
      ref = ref, preview = preview, previewKey = previewKey,
      stamp = model.date(previewAt or task.created_at, "%m/%d %H:%M"),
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
  cache.drafts = {}
  for _, draft in ipairs(cache.allDrafts) do
    if projects.matches(draft, state.project) then table.insert(cache.drafts, draft) end
  end
  local matchLane, matchRow
  for _, card in ipairs(cache.cards) do
    if projects.matches(card.task, state.project) and (query == "" or card.search:find(query, 1, true)) then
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

function model.refresh(block)
  local cache = block.cache
  local board, err = api.snapshot(block)
  cache.lastRefresh = rex.time.monotonic()
  cache.error = err
  if board then
    model.load(cache, board)
    model.filter(block, false)
  end
end

function model.autoRefresh(block)
  -- A tab switch, a manual update and the periodic timer can coincide.
  local last = block.cache.lastRefresh
  if not last or rex.time.monotonic() - last >= 1 then
    model.refresh(block)
  end
end

return model

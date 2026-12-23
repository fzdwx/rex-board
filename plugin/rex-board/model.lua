local api = require("rex-board.api")
local i18n = require("rex-board.i18n")
local projects = require("rex-board.projects")
local panes = require("rex-board.panes")
local model = {}

-- /api/board orders each task's runs by creation time, newest first.
-- Old snapshots only carried runs. New cards have an independent workflow.
local states = {
  pending  = { lane = 1, key = "todo" },
  failed   = { lane = 4, key = "failed" },
  canceled = { lane = 1, key = "canceled" },
  queued   = { lane = 2, key = "queued" },
  running  = { lane = 2, key = "running" },
  success  = { lane = 5, key = "done" },
}

local defaults = {}
model.workflow = {}
for i, id in ipairs({"todo", "in_progress", "in_review", "blocked", "done", "backlog", "cancelled"}) do
  defaults[i] = {id = id}
  model.workflow[id] = {lane = i, key = id}
end
model.workflow.review = model.workflow.in_review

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
  return panes.providers[provider] or provider
end

function model.sessionName(cache, session)
  local runtime = cache.runtimes[session.runtime_id]
  local provider = model.providerName(runtime) or "Agent"
  local name = model.line(runtime and runtime.name)
  if runtime and runtime.host and runtime.provider and name == runtime.provider .. " · " .. runtime.host then
    return provider .. " · " .. runtime.host
  end
  if name == "" then return provider end
  if name:lower():find(provider:lower(), 1, true) then return name end
  return provider .. " · " .. name
end

-- Fetch terminal metadata only on demand. Card layout and tab refreshes stay local.
function model.sessionTitle(cache, session, refresh)
  local title = model.line(session.title)
  if title ~= "" then return title end
  local id = session.block_id
  if id then
    cache.terminalTitles = cache.terminalTitles or {}
    local entry = cache.terminalTitles[id]
    local now = rex.time.monotonic()
    if refresh and (not entry or now - entry.at > 20) then
      entry = {at = now, title = model.line(panes.title(id))}
      cache.terminalTitles[id] = entry
    end
    if entry and entry.title ~= "" then return entry.title end
  end
  return cache.sessionTitles[session.id]
end

function model.source(cache, run)
  local runtime = cache.runtimes[run.runtime_id]
  local session = cache.sessions[run.session_id]
  local name = model.providerName(runtime)
  local runtimeName = runtime and runtime.name or run.runtime_id
  local sessionID = session and session.provider_session_id or run.session_id
  return name, model.line(runtimeName), model.line(sessionID)
end

local function placement(task, updates, runs)
  if task.column_id and task.column_id ~= "" then
    return model.workflow[task.column_id] or { key = "custom", lane = 1 }, task.column_id
  end
  local status = updates[1] and model.workflow[updates[1].state] or model.status(runs[1])
  return status, defaults[status.lane].id
end

local inverse = { parent = "child", blocks = "blocked_by", related = "related" }

local function connect(card, kind, other, strict)
  local pre = kind == "blocks" and card or other
  local satisfied = pre.column == "done" or (not strict and pre.column == "in_review")
  table.insert(card.edges, {kind = kind, card = other, strict = strict, satisfied = satisfied})
  if kind == "parent" then
    table.insert(card.children, other)
    if other.column == "done" then card.completed = card.completed + 1 end
  elseif kind == "child" then
    card.parent = other
  elseif kind == "blocked_by" and not satisfied then
    table.insert(card.waiting, other)
  elseif kind == "blocks" and not satisfied then
    table.insert(card.blocks, other)
  end
end

-- Group siblings by dependency depth. A prerequisite outside the parent
-- still appears on its card, but doesn't create an empty step here.
local function orderChildren(parent)
  local degree, ready = {}, {}
  for _, child in ipairs(parent.children) do
    local incoming = 0
    for _, edge in ipairs(child.edges) do
      if edge.kind == "blocked_by" and edge.card.parent == parent then
        incoming = incoming + 1
      end
    end
    degree[child] = incoming
    if incoming == 0 then table.insert(ready, child) end
  end
  local step = 1
  while #ready > 0 do
    local nextStep = {}
    for _, child in ipairs(ready) do
      child.step = step
      for _, edge in ipairs(child.edges) do
        if edge.kind == "blocks" and degree[edge.card] then
          degree[edge.card] = degree[edge.card] - 1
          if degree[edge.card] == 0 then table.insert(nextStep, edge.card) end
        end
      end
    end
    ready, step = nextStep, step + 1
  end
  parent.steps = step - 1
  table.sort(parent.children, function(a, b)
    if a.step == b.step then return a.ref < b.ref end
    return a.step < b.step
  end)
end

function model.load(cache, board)
  cache.boards = board.boards or {}
  local boards = index(cache.boards)
  local columns = {}
  for _, boardInfo in ipairs(cache.boards) do columns[boardInfo.id] = index(boardInfo.columns) end
  cache.byID = {}
  cache.sessionList = board.sessions
  cache.sessionTitles = {}
  cache.allDrafts = board.drafts or {}
  cache.runtimes = index(board.runtimes)
  cache.sessions = index(board.sessions)
  cache.synced = model.date(board.generated_at, "%H:%M:%S")
  cache.cards = {}
  for _, task in ipairs(board.tasks) do
    local runs = task.runs or {}
    local updates = task.updates or {}
    local status, column = placement(task, updates, runs)
    local ref = "#" .. task.id:gsub("^task_", ""):sub(1, 6):upper()
    local terms = { task.id, ref, task.title, task.description or "", task.project or "", i18n.searchTerms(status.key) }
    if task.number then ref = string.format("RB-%03d", task.number) end
    table.insert(terms, table.concat({ task.priority or "", task.labels or "", task.due or "" }, " "))
    table.insert(terms, ref)
    local linked = {}
    for _, link in ipairs(task.links or {}) do
      linked[link.session_id] = true
      if not task.archived and not cache.sessionTitles[link.session_id] then
        cache.sessionTitles[link.session_id] = model.line(task.title)
      end
      local session = cache.sessions[link.session_id]
      if session then table.insert(terms, session.provider_session_id .. " " .. session.id) end
    end
    if not task.links then
      for _, records in ipairs({updates, runs}) do
        for _, record in ipairs(records) do
          if record.session_id then linked[record.session_id] = true end
        end
      end
    end
    local latestSession, preview, previewKey, previewAt
    for _, update in ipairs(updates) do
      -- Newest first. Accepting a review normally adds a message-free entry.
      if not preview then
        local message = model.line(update.message)
        if message ~= "" then
          preview = message
          previewAt = update.created_at
          previewKey = (update.state == "in_review" or update.state == "review") and "result" or "updateLabel"
          table.insert(terms, message)
        end
      end
      local session = cache.sessions[update.session_id]
      if session and (not task.links or linked[session.id]) then
        latestSession = latestSession or session
        local runtime = cache.runtimes[session.runtime_id]
        table.insert(terms, session.provider_session_id .. " " .. session.id .. " " .. (runtime and runtime.provider or ""))
      end
    end
    if not latestSession and task.links and task.links[1] then
      latestSession = cache.sessions[task.links[1].session_id]
    end
    for _, run in ipairs(runs) do
      local provider, runtime, session = model.source(cache, run)
      table.insert(terms, table.concat({
        provider or "", runtime, session, run.runtime_id or "", run.session_id or "",
      }, " "))
    end
    local boardID = task.board_id or "default"
    table.insert(cache.cards, {
      linked = linked, board = boards[boardID],
      columnInfo = (columns[boardID] or {})[column] or {id = column},
      edges = {}, children = {}, waiting = {}, blocks = {}, completed = 0,
      column = column, task = task, runs = runs, status = status, updates = updates, latestSession = latestSession,
      title = model.line(task.title), description = model.line(task.description),
      ref = ref, preview = preview, previewKey = previewKey,
      stamp = model.date(previewAt or task.created_at, "%m/%d %H:%M"),
      search = table.concat(terms, " "):lower(),
    })
    cache.byID[task.id] = cache.cards[#cache.cards]
  end
  for _, draft in ipairs(cache.allDrafts) do
    if not cache.sessionTitles[draft.session_id] then cache.sessionTitles[draft.session_id] = model.line(draft.title) end
  end
  for _, edge in ipairs(board.relations or {}) do
    local source, target = cache.byID[edge.source], cache.byID[edge.target]
    if source and target and inverse[edge.kind] then
      connect(source, edge.kind, target, edge.require_done)
      connect(target, inverse[edge.kind], source, edge.require_done)
    end
  end
  for _, card in ipairs(cache.cards) do
    if #card.children > 1 then orderChildren(card) end
    local ancestor = card.parent
    while ancestor do
      for _, edge in ipairs(ancestor.edges) do
        if edge.kind == "blocked_by" and not edge.satisfied then
          local duplicate = false
          for _, pre in ipairs(card.waiting) do
            if pre == edge.card then duplicate = true break end
          end
          if not duplicate then table.insert(card.waiting, edge.card) end
        end
      end
      ancestor = ancestor.parent
    end
  end
end

function model.select(block, lane, row)
  local cache, state = block.cache, block.state
  local cards = cache.lanes[lane]
  state.lane = lane
  cache.row = math.max(1, math.min(row, #cards))
  cache.selected = cards[cache.row]
  state.selected = cache.selected and cache.selected.task.id
  if state.session_view then
    cache.board = cache.selected and cache.selected.board
    state.board_id = cache.board and cache.board.id
    cache.columns, cache.positions = cache.board and cache.board.columns or {}, {}
    for i, column in ipairs(cache.columns) do cache.positions[column.id] = i end
  end
  if cache.composing ~= state.selected then cache.composing = nil end
  if cache.mode ~= "new" and cache.transfer and cache.transfer.task ~= state.selected then cache.transfer = nil end
  panes.publish(block)
end



function model.columnName(t, column)
  if column.name and column.name ~= "" then return column.name end
  return t[column.id] or t.custom
end

local function filterSession(block, searching)
  local cache, state = block.cache, block.state
  local session
  for _, item in ipairs(cache.sessionList) do
    if state.terminal_id and item.block_id == state.terminal_id then session = item break end
  end
  local sessionID = session and session.id
  if state.session_id ~= sessionID then
    state.session_id, state.selected, cache.query = sessionID, nil, ""
    cache.mode, cache.menu, cache.formError = "board", nil, nil
    cache.row, cache.first[1] = 1, 1
  end
  cache.sessionLabel = session and (model.sessionTitle(cache, session, true) or session.provider_session_id)
  local query = model.line(cache.query):lower()
  local cards = {}
  for _, card in ipairs(cache.cards) do
    if card.linked[sessionID] and not card.task.archived
      and (query == "" or card.search:find(query, 1, true)) then
      table.insert(cards, card)
    end
  end
  table.sort(cards, function(a, b)
    local left = a.task.updated_at or a.task.created_at or ""
    local right = b.task.updated_at or b.task.created_at or ""
    if left == right then return a.task.id < b.task.id end
    return left > right
  end)
  cache.lanes, cache.count = {cards}, #cards
  local selected
  for i, card in ipairs(cards) do
    if card.task.id == state.selected then selected = i break end
  end
  if not selected and cache.mode ~= "search" then
    cache.mode, cache.menu, cache.formError = "board", nil, nil
  end
  model.select(block, 1, selected or (searching and 1) or cache.row)
end

function model.filter(block, searching)
  if block.state.session_view then return filterSession(block, searching) end
  local cache, state = block.cache, block.state
  local query = model.line(cache.query):lower()
  cache.board = cache.boards and cache.boards[1]
  for _, board in ipairs(cache.boards or {}) do
    if board.id == state.board_id then cache.board = board end
  end
  if cache.board then state.board_id = cache.board.id end
  cache.columns = {}
  for _, col in ipairs(cache.board and cache.board.columns or defaults) do
    if state.show_done or col.id ~= "done" then table.insert(cache.columns, col) end
  end
  cache.lanes, cache.positions = {}, {}
  for lane, column in ipairs(cache.columns) do
    cache.positions[column.id] = lane
    cache.lanes[lane] = {}
    cache.first[lane] = cache.first[lane] or 1
  end
  cache.projectCounts, cache.draftCounts = {}, {}
  cache.drafts = {}
  for _, draft in ipairs(cache.allDrafts) do
    local name = draft.project or ""
    cache.draftCounts[name] = (cache.draftCounts[name] or 0) + 1
    if projects.matches(draft, state.project) then table.insert(cache.drafts, draft) end
  end
  cache.totalTasks, cache.done = 0, 0
  local matchLane, matchRow
  for _, card in ipairs(cache.cards) do
    local task = card.task
    if (task.board_id or "default") == (state.board_id or "default") and not task.archived then
      local name = task.project or ""
      local matches = query == "" or card.search:find(query, 1, true)
      cache.projectCounts[name] = (cache.projectCounts[name] or 0) + (matches and 1 or 0)
      if matches then cache.totalTasks = cache.totalTasks + 1 end
      if matches and projects.matches(task, state.project) then
        if card.column == "done" then cache.done = cache.done + 1 end
        local lane = cache.positions[card.column]
        if lane and (state.show_done or card.column ~= "cancelled") then
          table.insert(cache.lanes[lane], card)
          if task.id == state.selected then
            matchLane, matchRow = lane, #cache.lanes[lane]
          end
        end
      end
    end
  end
  cache.count = projects.taskCount(cache, state.project)

  -- Keep the same task selected when a new run moves it to another lane.
  local lane = matchLane or math.min(state.lane, #cache.lanes)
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
  local board, err = api.snapshot(block, true)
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

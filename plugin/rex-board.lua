local api = require("rex-board.api")
local model = require("rex-board.model")
local draw = require("rex-board.view")

local function refresh(block)
  local cache = block.cache
  local board, err = api.snapshot(block)
  cache.error = err
  if board then
    model.load(cache, board)
    model.filter(block, false)
  end
end

local function create(block)
  -- Keep version/options compatible with the original Go plugin's state.json.
  local state, cache = block.state, block.cache
  if state.version == 1 and state.lane == 3 then state.lane = 4 end
  state.version = 2
  state.options = state.options or {}
  state.options.api_url = api.url(block)
  state.theme = state.theme == "dark" and "dark" or "light"
  state.lane = state.lane or 1
  cache.mode = "board"
  cache.query = ""
  cache.cards = {}
  cache.lanes = { {}, {}, {}, {} }
  cache.count, cache.row, cache.pageSize = 0, 1, 1
  cache.first = { 1, 1, 1, 1 }
  cache.settings, cache.drafts = {}, {}
  block:every(5, refresh)
  refresh(block)
end

local function beginTask(cache)
  cache.mode = "new"
  cache.focus = "title"
  cache.title = rex.tui.field {}
  cache.description = rex.tui.field {}
  cache.formError = nil
end

local function saveTask(block)
  local cache = block.cache
  if cache.saving then return end
  if model.line(cache.title.text) == "" then
    cache.formError = "请填写任务标题"
    cache.focus = "title"
    return
  end

  cache.saving = true
  local task, err = api.create(block, cache.title.text, cache.description.text)
  cache.saving = false
  if err or not task.id then
    cache.formError = err or "创建结果未知，请刷新查看"
    return
  end

  cache.mode, cache.query = "board", ""
  block.state.lane, block.state.selected = 1, task.id
  cache.row = 1
  refresh(block)
  if not cache.error then
    cache.notice = "已创建任务"
    block:after(3, function(b) b.cache.notice = nil end)
  end
end

local function edit(block, event, paste)
  local cache = block.cache
  local field = cache.mode == "search" and cache.input or cache[cache.focus]
  if paste then
    field:insert((paste:gsub("%c", " ")))
  else
    field:key(event)
  end
  if cache.mode == "search" then
    cache.query = field.text
    model.filter(block, true)
  else
    cache.formError = nil
  end
end

local function search(block)
  local cache = block.cache
  cache.mode = "search"
  cache.beforeSearch = {
    query = cache.query, lane = block.state.lane, selected = block.state.selected,
  }
  cache.input = rex.tui.field { text = cache.query }
end

local function closeSearch(block, cancel)
  local cache, state = block.cache, block.state
  cache.mode = "board"
  if cancel then
    local before = cache.beforeSearch
    cache.query, state.lane, state.selected = before.query, before.lane, before.selected
    model.filter(block, false)
  end
  cache.input, cache.beforeSearch = nil, nil
end

local function scroll(cache, delta)
  cache.scroll = math.max(0, math.min(cache.scroll + delta, cache.detailMax or 0))
end

local function trackingKey(block, k)
  local cache = block.cache
  if k == "esc" then
    cache.mode = "board"
    return
  end
  local rows = cache[cache.mode]
  local index = 1
  for i, row in ipairs(rows) do
    if (row.key or row.id) == cache.trackingID then index = i break end
  end
  local row = rows[index]
  if not row then return end
  if k == "up" or k == "down" then
    local delta = k == "up" and -1 or 1
    row = rows[(index - 1 + delta) % #rows + 1]
    cache.trackingID, cache.formError = row.key or row.id, nil
    return
  end
  if (row.key or row.id) ~= cache.trackingID then
    cache.trackingID = row.key or row.id
    cache.formError = "列表已更新，请重新选择"
    return
  end
  local result, err
  if cache.mode == "settings" then
    local mode = ({ ["1"] = "auto", ["2"] = "confirm", ["3"] = "manual", ["0"] = "inherit" })[k]
    if not mode then return end
    result, err = api.policy(block, row, mode)
  elseif k == "enter" or k == "x" then
    result, err = api.decide(block, row.id, k == "enter" and "created" or "discarded")
  else
    return
  end
  cache.formError = err
  if result then
    if cache.mode == "drafts" then
      cache.mode = "board"
      if result.task_id then
        cache.query, block.state.selected = "", result.task_id
      end
    end
    refresh(block)
  end
end

local function key(block, event)
  local k = event.key
  local cache, state = block.cache, block.state
  if cache.mode == "settings" or cache.mode == "drafts" then
    trackingKey(block, k)
  elseif cache.mode == "new" then
    if cache.saving then return end
    if k == "esc" then
      cache.mode = "board"
    elseif k == "enter" then
      saveTask(block)
    elseif k == "tab" or k == "shift+tab" then
      cache.focus = cache.focus == "title" and "description" or "title"
    else
      edit(block, event)
    end
  elseif cache.mode == "search" then
    if k == "enter" or k == "esc" then
      closeSearch(block, k == "esc")
    else
      edit(block, event)
    end
  elseif cache.mode == "detail" then
    if k == "esc" or k == "enter" then
      cache.mode = "board"
    elseif k == "a" and cache.selected.status == model.workflow.review then
      local result, err = api.accept(block, cache.selected.task.id)
      cache.formError = err
      if result then
        cache.mode = "board"
        refresh(block)
      end
    elseif k == "y" then
      block:copy(cache.selected.task.id)
      cache.copied = true
    elseif k == "up" then scroll(cache, -1)
    elseif k == "down" then scroll(cache, 1)
    elseif k == "pageup" then scroll(cache, -cache.detailPage)
    elseif k == "pagedown" then scroll(cache, cache.detailPage)
    elseif k == "home" then cache.scroll = 0
    elseif k == "end" then cache.scroll = cache.detailMax end
  elseif k == "m" or k == "d" then
    refresh(block)
    local mode = k == "m" and "settings" or "drafts"
    local row = cache[mode][1]
    if row then
      cache.mode, cache.trackingID, cache.formError = mode, row.key or row.id, nil
    end
  elseif k == "n" then
    beginTask(cache)
  elseif k == "/" or k == "ctrl+f" then
    search(block)
  elseif k == "esc" then
    cache.query = ""
    model.filter(block, false)
  elseif k == "enter" and cache.selected then
    cache.mode, cache.scroll, cache.copied, cache.formError = "detail", 0, false, nil
    cache.detailPage, cache.detailMax = 1, 0
  elseif k == "t" then
    state.theme = state.theme == "dark" and "light" or "dark"
  elseif k == "r" then
    refresh(block)
  elseif k == "left" or k == "shift+tab" then
    model.select(block, (state.lane + #cache.lanes - 2) % #cache.lanes + 1, cache.row)
  elseif k == "right" or k == "tab" then
    model.select(block, state.lane % #cache.lanes + 1, cache.row)
  elseif k == "up" then model.select(block, state.lane, cache.row - 1)
  elseif k == "down" then model.select(block, state.lane, cache.row + 1)
  elseif k == "pageup" then model.select(block, state.lane, cache.row - cache.pageSize)
  elseif k == "pagedown" then model.select(block, state.lane, cache.row + cache.pageSize)
  elseif k == "home" then model.select(block, state.lane, 1)
  elseif k == "end" then model.select(block, state.lane, #cache.lanes[state.lane]) end
end

local function paste(block, event)
  local cache = block.cache
  if cache.mode == "search" or (cache.mode == "new" and not cache.saving) then
    edit(block, nil, event.text)
  end
end

local function click(block, hit)
  local cache = block.cache
  local action, value = hit.action, hit.value
  if cache.mode == "search" and action ~= "enter" and action ~= "esc" then
    if action == "/" then return end
    closeSearch(block, false)
  end
  if action == "setting" then
    cache.trackingID, cache.formError = value, nil
  elseif action == "lane" then
    model.select(block, value, cache.row)
  elseif action == "card" then
    local card = cache.lanes[value.lane][value.row]
    if card and card.task.id == value.id then
      model.select(block, value.lane, value.row)
      key(block, { key = "enter" })
    end
  elseif action == "field" then
    cache.focus = value
  else
    key(block, { key = action })
  end
end

local function mouse(block, event)
  local cache = block.cache
  if event.kind == "wheel" and event.dy and event.dy ~= 0 then
    local delta = event.dy > 0 and -1 or 1
    if cache.mode == "detail" then
      scroll(cache, delta * 3)
    elseif cache.mode == "board" then
      local lane = block.state.lane
      for i, region in ipairs(cache.regions or {}) do
        if event.x >= region.x and event.x < region.x + region.width then lane = i end
      end
      model.select(block, lane, cache.row + delta)
    end
  elseif event.kind == "press" and event.button == "left" then
    local hits = cache.hits or {}
    for i = #hits, 1, -1 do
      local hit = hits[i]
      if event.x >= hit.x and event.x < hit.x + hit.width
        and event.y >= hit.y and event.y < hit.y + hit.height then
        return click(block, hit)
      end
    end
  end
end

rex.block_type {
  name = "com.fzdwx.rex-board.board",
  title = "Rex Board",
  description = "任务看板与 Agent 执行记录",
  options = {
    type = "object",
    properties = { api_url = { type = "string" } },
    additionalProperties = false,
  },
  create = create,
  draw = draw,
  key = key,
  on = { paste = paste, mouse = mouse },
  methods = {
    ping = function() return { ok = true, version = "rex-board-lua/0.3.0" } end,
    status = function(block)
      local session = rex.session.view {}
      return {
        block_id = block.id, session_id = session and session.session_id,
        api_url = api.url(block), flavor = "board", dir = "",
      }
    end,
    snapshot = api.snapshot,
    board = api.snapshot,
  },
}

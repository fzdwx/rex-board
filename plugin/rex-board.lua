local clipboard = require("rex-board.clipboard")
local api = require("rex-board.api")
local i18n = require("rex-board.i18n")
local model = require("rex-board.model")
local drawView = require("rex-board.view")
local panes = require("rex-board.panes")
local input = require("rex-board.input")

-- Rex interrupts a timed-out draw and stops the block after three consecutive
-- timeouts. Complete one cheap frame before the next timer retries the view.
local function draw(block, frame)
  local cache = block.cache
  if cache.drawing then
    cache.hits, cache.regions = nil, nil
    frame:print(1, 1, i18n.messages(block.state.locale).redrawing)
  else
    cache.drawing = true
    drawView(block, frame)
  end
  cache.drawing = nil
end

-- Rex draws after the event handler returns. Let it present the cached board
-- before starting the synchronous HTTP request, even on a slow connection.
local function focus(block, event)
  block.cache.focused = event.focused
  if not event.focused or block.cache.refreshPending then return end
  block.cache.refreshPending = true
  block:after(0.08, function(b)
    b.cache.refreshPending = nil
    if b.cache.focused then model.autoRefresh(b) end
  end)
end

local function create(block, flavor)
  -- Keep version/options compatible with the original Go plugin's state.json.
  local state, cache = block.state, block.cache
  state.locale = i18n.initialLocale(block)
  if state.version == 1 and state.lane == 3 then state.lane = 4 end
  if state.show_done == nil then state.show_done = state.version ~= nil or state.source ~= nil end
  if state.version == 2 and state.lane == 4 then state.lane = 5 end
  state.version = 3
  state.options = state.options or {}
  state.options.api_url = api.url(block)
  state.board_id = state.board_id or block.options.board_id or "default"
  state.source = state.source or block.options.source
  state.session_view = flavor == "session"
  state.terminal_id = state.terminal_id or block.options.terminal_id
  state.selected = state.selected or block.options.task_id
  state.theme = nil
  state.lane = state.lane or 1
  cache.mode = "board"
  cache.query = ""
  cache.comments = {}
  cache.cards = {}
  cache.lanes = { {}, {}, {}, {} }
  cache.count, cache.row, cache.pageSize = 0, 1, 1
  cache.sessions, cache.sessionList = {}, {}
  cache.first = { 1, 1, 1, 1 }
  cache.allDrafts, cache.drafts = {}, {}
  cache.scroll, cache.detailPage, cache.detailMax = 0, 1, 0
  if state.session_view then
    cache.columns, cache.lanes, cache.positions = {}, {{}}, {}
    state.lane = 1
    panes.registerSession(block)
  else
    local selected = state.selected
    model.filter(block, false)
    state.selected = selected
  end
  block:every(5, model.autoRefresh)
  block:every(state.source and 0.2 or 1, function(b)
    panes.follow(b, model)
    local current = b.cache
    if current.transfer and rex.time.monotonic() - current.transfer.updated > 60 then
      current.transfer, current.formError = nil, "fileError"
    end
    if current.mode == "detail" and current.selected then
      for _, link in ipairs(current.selected.task.links or {}) do
        local session = current.sessions[link.session_id]
        if session then model.sessionTitle(current, session, true) end
      end
    end
  end)
  block:after(0.01, model.autoRefresh)
end

local function snapshot(block)
  local board, err = api.snapshot(block)
  if err then return nil, i18n.error(i18n.messages(block.state.locale), err) end
  return board
end

local function register(flavor, title)
  rex.block_type {
    name = "com.fzdwx.rex-board." .. flavor,
    title = title,
    description = i18n.messages(i18n.defaultLocale()).pluginDescription,
    options = {
      type = "object",
      properties = {
        api_url = { type = "string" },
        locale = { type = "string" },
        board_id = { type = "string" },
        source = { type = "string" },
        theme = { type = "string" }, -- Accept saved options from older splits. Rex controls the theme.
        task_id = { type = "string" },
        terminal_id = { type = "string" },
      },
      additionalProperties = false,
    },
    create = function(block) create(block, flavor) end,
    draw = draw,
    key = input.key,
    on = { paste = input.paste, mouse = input.mouse, focus = focus },
    methods = {
      ping = function() return { ok = true, version = "rex-board-lua/0.19.2" } end,
      clipboard_upload = clipboard.method,
      status = function(block)
        local session = rex.session.view {}
        return {
          comment_task_id = clipboard.target(block),
          board_session_id = block.state.session_id, terminal_id = block.state.terminal_id,
          block_id = block.id, session_id = session and session.session_id,
          api_url = api.url(block), locale = block.state.locale, project = block.state.project,
          flavor = flavor, dir = "", board_id = block.state.board_id, task_id = block.state.selected,
        }
      end,
      snapshot = snapshot,
      board = snapshot,
    },
  }
end

register("board", "Rex Board")
register("detail", "Rex Board · Task")
register("session", "Rex Board · Session")

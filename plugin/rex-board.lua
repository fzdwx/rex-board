local api = require("rex-board.api")
local i18n = require("rex-board.i18n")
local model = require("rex-board.model")
local draw = require("rex-board.view")
local input = require("rex-board.input")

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

local function create(block)
  -- Keep version/options compatible with the original Go plugin's state.json.
  local state, cache = block.state, block.cache
  state.locale = i18n.initialLocale(block)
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
  cache.allDrafts, cache.drafts = {}, {}
  block:every(5, model.autoRefresh)
  block:after(0.01, model.autoRefresh)
end

local function snapshot(block)
  local board, err = api.snapshot(block)
  if err then return nil, i18n.error(i18n.messages(block.state.locale), err) end
  return board
end

rex.block_type {
  name = "com.fzdwx.rex-board.board",
  title = "Rex Board",
  description = i18n.messages(i18n.defaultLocale()).pluginDescription,
  options = {
    type = "object",
    properties = {
      api_url = { type = "string" },
      locale = { type = "string" },
    },
    additionalProperties = false,
  },
  create = create,
  draw = draw,
  key = input.key,
  on = { paste = input.paste, mouse = input.mouse, focus = focus },
  methods = {
    ping = function() return { ok = true, version = "rex-board-lua/0.7.0" } end,
    status = function(block)
      local session = rex.session.view {}
      return {
        block_id = block.id, session_id = session and session.session_id,
        api_url = api.url(block), locale = block.state.locale, project = block.state.project,
        flavor = "board", dir = "",
      }
    end,
    snapshot = snapshot,
    board = snapshot,
  },
}

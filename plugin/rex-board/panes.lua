local shortcuts = require("rex-board.shortcuts")
local panes = {}
panes.providers = {codex = "Codex", agy = "Agy", pi = "Pi", opencode = "OpenCode"}
local selections = {}
local changes = {}

-- All board panes share a Rex plugin VM. Keep only identifiers and counters here.
function panes.publish(block)
  if not block.state.source then
    selections[block.id] = block.state.selected or false
  end
end

function panes.navigated(block)
  if block.state.source then block.cache.followed = selections[block.state.source] end
end

function panes.changed(block)
  local key = block.state.options.api_url
  changes[key] = (changes[key] or 0) + 1
  block.cache.seen = changes[key]
end

function panes.follow(block, model)
  local state, cache = block.state, block.cache
  local seq = changes[state.options.api_url]
  if cache.seen ~= seq then
    cache.seen = seq
    model.refresh(block)
  end
  if not state.source or cache.mode == "menu" or cache.mode == "editProject" then return end
  local selected = selections[state.source]
  if selected and selected == cache.followed and cache.mode == "detail" then return end
  cache.followed = nil
  if selected == nil then selected = state.selected end
  local card = cache.byID and cache.byID[selected]
  if card and not card.task.archived then
    if selected ~= state.selected or cache.mode ~= "detail" then
      state.board_id, state.selected, state.project = card.task.board_id, selected, nil
      cache.query, cache.scroll, cache.copied = "", 0, false
      model.filter(block, false)
      cache.mode = "detail"
    end
  else
    cache.mode, cache.selected, state.selected = "waiting", nil, nil
  end
end

function panes.split(block, menu)
  local state = block.state
  if state.source then
    if not rex.session.focus_block { block_id = state.source } then return "rexError" end
  elseif not state.detail or not rex.session.focus_block { block_id = state.detail } then
    local result = rex.session.new_split {
      anchor_id = block.id, direction = "horizontal", side = "after", ratio = 0.62,
      layout = { block = { flavor = "com.fzdwx.rex-board.detail", options = {
        source = block.id, api_url = state.options.api_url, locale = state.locale,
        board_id = state.board_id, task_id = state.selected,
      } } },
    }
    if not result then return "rexError" end
    state.detail = result.block_ids[1]
  end
  if block.cache.menu then menu.close(block) end
end

-- Only detach sessions that this call attached. Another board may already
-- be using the destination session in the same plugin VM.
local function withSession(id, fn)
  local args = {session_id = id}
  if rex.call("session.view", args) then return fn(args) end
  if not rex.call("session.attach", args) then return nil end
  local result = fn(args)
  rex.call("session.detach", args)
  return result
end

function panes.terminals(id)
  local result
  if id then
    result = withSession(id, function(args) return rex.call("session.list_blocks", args) end)
  else
    result = rex.session.list_blocks {}
  end
  if not result then return nil end
  local choices = {}
  for _, pane in ipairs(result.blocks or {}) do
    if pane.creator_name == "com.superlogical.terminal" and pane.window_id then
      local label = (pane.label or "") .. " · " .. pane.block_id
      table.insert(choices, {id = pane.block_id, label = label})
    end
  end
  return choices
end

local function resolve(id)
  if not id or id == "" then return end
  local result = rex.call("target.resolve", {kinds = {"block"}, scope = {session = id}, queries = {id}})
  local match = result and result.results[1]
  local target = match and match.target
  if target and target.block_id == id and target.window_id then return target end
end

-- Recheck the foreground program and paste mode immediately before submission.
-- A terminal binding can outlive the agent and return to a shell.
function panes.message(session, provider, text)
  local target = resolve(session.block_id)
  if not target or not panes.providers[provider] then return false end
  local sent = withSession(target.session_id, function(args)
    local function call(method, input)
      return rex.call("com.superlogical.terminal." .. method, {
        session_id = args.session_id, block_id = session.block_id, args = input or {},
      })
    end
    local modes = call("modes")
    local paste = false
    for _, mode in ipairs(modes and modes.modes or {}) do
      if mode.name == "bracketed_paste" and mode.set then paste = true end
    end
    if not paste then return end
    local status = call("program_status")
    for _, record in ipairs(status and status.records or {}) do
      if record.state == "blocked" then return end
    end
    local process = call("process")
    local fg = process and process.foreground
    if not fg then return end
    local path = fg.script or fg.path or fg.name or ""
    local executable = path:match("([^/]+)$")
    -- Pi can set its Node process title to "pi", hiding the script from Rex.
    local piCLI = provider == "pi" and fg.name == "node" and
      ((not fg.script and fg.argv0 == "pi") or path:match("/pi%-coding%-agent/dist/bundle/cli%.js$"))
    if executable ~= provider and executable ~= provider .. ".js" and not piCLI then return end
    return call("input", {parts = {{paste = text}, {key = "enter"}}})
  end)
  return sent and sent.bytes_written > 0
end

function panes.title(id)
  local target = resolve(id)
  if not target then return end
  local result = withSession(target.session_id, function(args)
    return rex.call("com.superlogical.terminal.title", {session_id = args.session_id, block_id = id, args = {}})
  end)
  if result and result.title then
    -- A running Codex thread prefixes the title with a rotating braille glyph.
    return (result.title:gsub("^\226\160[\128-\191] ", ""))
  end
end

function panes.jump(block, id)
  local target = resolve(id)
  if not target then return "terminalMissing" end
  local current = rex.session.view {}
  if current and target.session_id == current.session_id then
    if not rex.session.focus_block {block_id = id} then return "terminalMissing" end
    return
  end
  local info = rex.session.describe_block {block_id = block.id}
  local owner = info and info.block and info.block.owner
  if not owner then return "rexError" end
  local selected = rex.call("client.perform", {
    client_id = owner, session_id = target.session_id, action = "session.select",
    args = {session_id = target.session_id, window_id = target.window_id}, timeout_ms = 3000,
  })
  if not selected then return "rexError" end
  local focused = withSession(target.session_id, function(args)
    return rex.call("session.focus_block", {session_id = args.session_id, block_id = id})
  end)
  if not focused then return "terminalMissing" end
end

local registered = {}

function panes.registerSession(block)
  registered[block.id] = {terminal_id = block.state.terminal_id, api_url = block.state.options.api_url}
end

function panes.openSessionTasks(block, session)
  local target = resolve(session.block_id)
  if not target then return "terminalMissing" end
  local state = block.state
  local id = withSession(target.session_id, function(args)
    return shortcuts.open(args.session_id, target.block_id, {
      api_url = state.options.api_url, locale = state.locale,
    }, registered)
  end)
  if not id then return "rexError" end
  return panes.jump(block, id)
end

return panes

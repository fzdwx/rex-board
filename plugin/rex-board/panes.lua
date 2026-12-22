local panes = {}
local selections = {}
local changes = {}

-- Both flavors run inside the same Rex plugin VM. Only exchange the selection
-- and a refresh counter, so a closed pane never retains a whole board snapshot.
function panes.publish(block)
  if not block.state.source then
    selections[block.id] = block.state.selected or false
  end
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
        board_id = state.board_id, task_id = state.selected, theme = state.theme,
      } } },
    }
    if not result then return "rexError" end
    state.detail = result.block_ids[1]
  end
  if block.cache.menu then menu.close(block) end
end

function panes.terminals()
  local result = rex.session.list_blocks {}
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

function panes.jump(id)
  if not id or id == "" then return "rexError" end
  if not rex.session.focus_block {block_id = id} then return "terminalMissing" end
end

return panes

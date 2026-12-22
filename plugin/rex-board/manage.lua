local api = require("rex-board.api")
local model = require("rex-board.model")
local menu = require("rex-board.menu")
local i18n = require("rex-board.i18n")
local collaboration = require("rex-board.collaboration")
local panes = require("rex-board.panes")
local manage = {}

local function open(block, shortcut, value)
  local cache, state = block.cache, block.state
  local t = i18n.messages(state.locale)
  local board = cache.board
  if not board and state.session_view and shortcut == "j" then
    cache.formError = panes.jump(block, state.terminal_id)
  end
  if not board then return end
  local card = cache.selected
  local task = card and card.task
  local lane = state.lane
  local column = card and card.columnInfo or cache.columns[lane]

  local previous = cache.mode
  local function finish()
    cache.mode, cache.menu, cache.formError = previous, nil, nil
    model.refresh(block)
    panes.changed(block)
  end

  local function change(action, target)
    local result, err = api.change(block, target or task, action)
    if not result then return err end
    if action.action == "restore" or action.action == "move" then
      state.selected, state.board_id = result.id, result.board_id
      if action.value or action.action == "restore" then state.project, cache.query = nil, "" end
    end
    finish()
  end

  local function navigate(id)
    local target = cache.byID[id]
    if not target or target.task.archived then return "invalid" end
    if state.session_view and not target.linked[state.session_id] then
      cache.formError = "outsideSession"
      return cache.formError
    end
    state.selected, state.board_id = id, target.task.board_id
    if state.project ~= nil and state.project ~= (target.task.project or "") then state.project = nil end
    cache.query, cache.mode, cache.menu = "", "detail", nil
    cache.scroll, cache.copied, cache.formError = 0, false, nil
    model.filter(block, false)
    panes.navigated(block)
  end

  local function boardChange(action, create)
    local current = board
    if create then current = nil end
    local result, err = api.board(block, current, action)
    if not result then return err end
    if create then
      state.board_id, state.project, state.lane = result.id, nil, 1
      cache.query = ""
    end
    finish()
  end

  local function boardName(key, action, value)
    return function()
      menu.form(block, t[key], {{ key = "value", label = t[key], value = value }}, function(fields)
        fields.action, fields.id = action, column.id
        return boardChange(fields, key == "newBoard")
      end)
    end
  end

  local function boards()
    local rows = {}
    for _, b in ipairs(cache.boards) do
      table.insert(rows, {label = (b.id == board.id and "✓ " or "  ") .. b.name, run = function()
        state.board_id, state.project, state.lane, state.selected = b.id, nil, 1, nil
        cache.mode, cache.menu, cache.query = "board", nil, ""
        model.filter(block, true)
        panes.changed(block)
      end})
    end
    table.insert(rows, {label = "＋ " .. t.newBoard, run = boardName("newBoard", "create")})
    table.insert(rows, {label = t.renameBoard, run = boardName("renameBoard", "rename", board.name)})
    table.insert(rows, {label = "＋ " .. t.newColumn, run = boardName("newColumn", "add")})
    local name = model.columnName(t, column)
    table.insert(rows, {label = t.renameColumn .. " · " .. name, run = boardName("renameColumn", "column", name)})
    if lane > 1 then
      table.insert(rows, {label = t.columnLeft, run = function()
        return boardChange({action = "move", id = column.id, before = board.columns[lane - 1].id})
      end})
    end
    if lane < #board.columns then
      table.insert(rows, {label = t.columnRight, run = function()
        local nextColumn = board.columns[lane + 2]
        return boardChange({action = "move", id = column.id, before = nextColumn and nextColumn.id})
      end})
    end
    if column.id:match("^col_") then
      table.insert(rows, {label = t.removeColumn, run = function()
        menu.open(block, t.removeColumn, {{label = name .. " · " .. t.confirmAction, run = function()
          return boardChange({action = "remove", id = column.id})
        end}})
      end})
    end
    menu.open(block, t.boards, rows)
  end

  local function edit()
    local fields = {}
    for _, key in ipairs({"title", "description", "priority", "labels", "due"}) do
      table.insert(fields, {key = key, label = t[key], value = task[key]})
    end
    menu.form(block, t.edit .. " · " .. card.ref, fields, function(values)
      values.action = "edit"
      values.priority = values.priority:upper()
      for _, field in ipairs(fields) do
        if values[field.key] == (field.value or "") then values[field.key] = nil end
      end
      return change(values)
    end)
  end

  local function move()
    local rows = {}
    for _, col in ipairs(board.columns) do
      if col.id ~= card.column then
        table.insert(rows, {label = model.columnName(t, col), run = function()
          return change({action = "move", id = col.id})
        end})
      end
    end
    local list, index = cache.lanes[lane], cache.row
    if not state.session_view and index > 1 then
      local before = list[index - 1].task.id
      table.insert(rows, {label = "↑ " .. t.up, run = function()
        return change({action = "move", id = column.id, before = before})
      end})
    end
    if not state.session_view and index < #list then
      local after = list[index + 2]
      table.insert(rows, {label = "↓ " .. t.down, run = function()
        return change({action = "move", id = column.id, before = after and after.task.id})
      end})
    end
    for _, b in ipairs(cache.boards) do
      if b.id ~= board.id then
        table.insert(rows, {label = t.moveBoard .. " · " .. b.name, run = function()
          return change({action = "move", value = b.id, id = "todo"})
        end})
      end
    end
    menu.open(block, t.move .. " · " .. card.ref, rows)
  end

  local function restore()
    local rows = {}
    for _, item in ipairs(cache.cards) do
      if item.task.archived and item.task.board_id == board.id then
        table.insert(rows, {label = item.ref .. "  " .. item.title, run = function()
          return change({action = "restore"}, item.task)
        end})
      end
    end
    menu.open(block, t.restore, rows)
  end

  local actions, keys = {}, {}
  local function add(key, label, fn)
    keys[key] = fn
    table.insert(actions, {label = key:upper() .. "   " .. t[label], run = fn})
  end
  if task then
    add("e", "edit", edit)
    add("m", "move", move)
    if not state.session_view then add("v", "split", function() return panes.split(block, menu) end) end
  end
  if not state.session_view then add("b", "boards", boards) end
  collaboration.actions(block, t, task, add, change, finish, navigate)
  if task then
    add("x", "archive", function()
      menu.open(block, t.archive, {{label = card.ref .. "  " .. card.title, run = function()
        return change({action = "archive"})
      end}})
    end)
  end
  if not state.session_view then add("u", "restore", restore) end
  if shortcut == "navigate" then return navigate(value) end
  if shortcut == "?" then menu.open(block, t.actions .. " · " .. board.name, actions)
  elseif keys[shortcut] then
    local err = keys[shortcut](value)
    if err then cache.formError, cache.error = err, err end
  end
end

manage.open = open
return manage

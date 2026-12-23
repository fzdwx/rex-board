local clipboard = require("rex-board.clipboard")
local creation = require("rex-board.creation")
local multiline = require("rex-board.multiline")
local composer = require("rex-board.composer")
local api = require("rex-board.api")
local i18n = require("rex-board.i18n")
local model = require("rex-board.model")
local projects = require("rex-board.projects")

local menu = require("rex-board.menu")
local manage = require("rex-board.manage")
local panes = require("rex-board.panes")

local function beginTask(block, lane)
  local cache = block.cache
  cache.mode = "new"
  cache.initialStatus = cache.columns[lane or block.state.lane].id == "backlog" and "backlog" or "todo"
  cache.focus = "title"
  cache.title = rex.tui.field {}
  creation.begin(block)
  cache.description = {left = "", right = ""}
  cache.project = rex.tui.field { text = block.state.project or "" }
  cache.formError = nil
end

local function saveTask(block)
  local cache = block.cache
  if cache.saving then return end
  if model.line(cache.title.text) == "" then
    cache.formError = "titleRequired"
    cache.focus = "title"
    return
  end

  cache.saving = true
  local task, err = creation.submit(block)
  cache.saving = false
  if err or not task or not task.id then
    cache.formError = err or "checkCreation"
    return
  end

  cache.mode, cache.query, cache.creation = "board", "", nil
  if block.state.project ~= nil then block.state.project = task.project or "" end
  block.state.lane, block.state.selected = 1, task.id
  cache.row = 1
  model.refresh(block)
  panes.changed(block)
  if not cache.error then
    cache.notice = "created"
    block:after(3, function(b) b.cache.notice = nil end)
  end
end

local function edit(block, event, paste)
  local cache = block.cache
  local field = cache.mode == "search" and cache.input or cache[cache.focus]
  if cache.mode == "new" and cache.focus == "description" then
    if paste then multiline.insert(field, paste) else multiline.key(block, field, event) end
  elseif paste then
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

local function draftKey(block, k)
  local cache = block.cache
  if k == "esc" then
    cache.mode = "board"
    return
  end
  local rows = cache.drafts
  local index = 1
  for i, row in ipairs(rows) do
    if row.id == cache.draftID then index = i break end
  end
  local row = rows[index]
  if not row then return end
  if k == "up" or k == "down" then
    local delta = k == "up" and -1 or 1
    row = rows[(index - 1 + delta) % #rows + 1]
    cache.draftID, cache.formError = row.id, nil
    return
  end
  if row.id ~= cache.draftID then
    cache.draftID = row.id
    cache.formError = "draftChanged"
    return
  end
  if k ~= "enter" and k ~= "x" then return end
  local result, err = api.decide(block, row.id, k == "enter" and "created" or "discarded")
  cache.formError = err
  if result then
    cache.mode = "board"
    if result.task_id then
      cache.query, block.state.selected, block.state.board_id = "", result.task_id, "default"
    end
    model.refresh(block)
    panes.changed(block)
  end
end

local function newTaskKey(block, event)
  local cache, k = block.cache, event.key
  if cache.saving then return end
  if k == "ctrl+o" or (cache.focus == "path" and (k == "esc" or k == "tab" or k == "shift+tab")) then
    creation.path(block)
  elseif k == "esc" then
    creation.cancel(block)
  elseif k == "ctrl+d" then
    creation.remove(block, cache.creation.index)
  elseif k == "ctrl+r" then
    creation.retry(block, cache.creation.index)
  elseif k == "pageup" or k == "pagedown" then
    creation.move(cache.creation, k == "pageup" and -1 or 1)
  elseif k == "enter" and cache.focus == "path" then
    creation.addPath(block)
  elseif k == "ctrl+t" then
    cache.initialStatus = cache.initialStatus == "todo" and "backlog" or "todo"
  elseif k == "enter" then
    saveTask(block)
  elseif k == "tab" or k == "shift+tab" then
    local forward = { title = "description", description = "project", project = "title" }
    local backward = { title = "project", project = "description", description = "title" }
    cache.focus = (k == "tab" and forward or backward)[cache.focus]
  else
    edit(block, event)
  end
end

local function searchKey(block, event)
  local k = event.key
  if k == "enter" or k == "esc" then
    closeSearch(block, k == "esc")
  else
    edit(block, event)
  end
end

local function selectProject(block, project)
  local cache = block.cache
  cache.mode, cache.picker = "board", nil
  block.state.project = project
  model.filter(block, true)
end

local function projectKey(block, event)
  local cache, k = block.cache, event.key
  local picker = cache.picker
  if k == "up" or k == "down" then
    projects.move(cache, k == "up" and -1 or 1)
  elseif k == "esc" then
    cache.mode, cache.picker = "board", nil
  elseif k == "enter" then
    local option = picker.visible[picker.index]
    if option then selectProject(block, option.project) end
  else
    projects.search(cache, event)
  end
end

local function editProjectKey(block, event)
  local cache, state = block.cache, block.state
  if event.key == "esc" then
    cache.mode = state.selected == cache.editID and "detail" or "board"
    cache.formError = nil
  elseif event.key == "enter" then
    local result, err
    if cache.editTask.revision then
      result, err = api.change(block, cache.editTask, { action = "edit", project = cache.project.text })
    else
      result, err = api.setProject(block, cache.editID, cache.project.text)
    end
    cache.formError = err
    if result then
      cache.mode, cache.query = "board", ""
      state.selected = cache.editID
      if state.project ~= nil then state.project = result.project or "" end
      model.refresh(block)
      panes.changed(block)
    end
  else
    edit(block, event)
  end
end

local function detailKey(block, k)
  local cache = block.cache
  if k == "esc" or k == "enter" then
    cache.mode = "board"
  elseif k == "p" then
    local task = cache.selected.task
    cache.mode, cache.focus, cache.formError = "editProject", "project", nil
    cache.editID, cache.editTask = task.id, task
    cache.project = rex.tui.field { text = task.project or "" }
  elseif k == "a" and cache.selected.status == model.workflow.in_review and #cache.selected.children == 0 then
    local task = cache.selected.task
    local result, err
    if task.revision then result, err = api.change(block, task, { action = "accept" })
    else result, err = api.accept(block, task.id) end
    cache.formError = err
    if result then
      cache.mode = "board"
      model.refresh(block)
      panes.changed(block)
    end
  elseif k == "r" then
    cache.formError = nil
    model.refresh(block)
  elseif k == "y" then
    block:copy(cache.selected.task.id)
    cache.copied = true
  elseif k == "up" then scroll(cache, -1)
  elseif k == "down" then scroll(cache, 1)
  elseif k == "pageup" then scroll(cache, -cache.detailPage)
  elseif k == "pagedown" then scroll(cache, cache.detailPage)
  elseif k == "home" then cache.scroll = 0
  elseif k == "end" then cache.scroll = cache.detailMax end
end

local function boardKey(block, k)
  local cache, state = block.cache, block.state
  if state.session_view and (k == "d" or k == "n" or k == "p") then return end
  if k == "d" then
    model.refresh(block)
    if cache.drafts[1] then
      cache.mode, cache.draftID, cache.formError = "drafts", cache.drafts[1].id, nil
    end
  elseif k == "y" and not state.session_view then
    state.show_done = not state.show_done
    model.filter(block, false)
  elseif k == "n" then
    beginTask(block)
  elseif k == "p" then
    projects.open(block)
  elseif k == "/" or k == "ctrl+f" then
    search(block)
  elseif k == "esc" then
    cache.query = ""
    model.filter(block, false)
  elseif k == "enter" and cache.selected then
    cache.mode, cache.scroll, cache.copied, cache.formError = "detail", 0, false, nil
    cache.detailPage, cache.detailMax = 1, 0
  elseif k == "l" then
    state.locale = i18n.toggle(state.locale)
  elseif k == "r" then
    model.refresh(block)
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

local function key(block, event)
  local mode = block.cache.mode
  if mode == "detail" and block.cache.composing then return composer.key(block, event) end
  if block.state.source and (mode == "detail" or mode == "waiting") and (event.key == "esc" or event.key == "enter") then
    rex.session.focus_block {block_id = block.state.source}
    return
  end
  if mode == "menu" then return menu.input(block, event) end
  if mode == "waiting" then return end
  if mode == "board" or mode == "detail" then
    if mode == "detail" and event.key:match("^[1-9]$") then
      local links = block.cache.selected.task.links or {}
      local link = links[tonumber(event.key)]
      if link then return manage.open(block, "j", link.session_id) end
      return
    end
    if event.key == "h" or event.key == "shift+/" or event.text == "?" then return manage.open(block, "?") end
    if event.key == "+" and block.cache.selected then return composer.focus(block) end
    if event.key:match("^[?emvbsgcfxuzjqkiwo]$") then return manage.open(block, event.key) end
  end
  if mode == "new" then newTaskKey(block, event)
  elseif mode == "projects" then projectKey(block, event)
  elseif mode == "editProject" then editProjectKey(block, event)
  elseif mode == "search" then searchKey(block, event)
  elseif mode == "drafts" then draftKey(block, event.key)
  elseif mode == "detail" then detailKey(block, event.key)
  else boardKey(block, event.key) end
end

local function paste(block, event)
  local cache = block.cache
  if cache.mode == "menu" then
    if cache.menu.uploadTarget and not cache.menu.save and clipboard.image(block, event.text) then return end
    return menu.input(block, {}, event.text)
  end
  if cache.mode == "detail" then
    if not clipboard.image(block, event.text) then composer.insert(block, event.text) end
    return
  end
  if cache.mode == "new" and clipboard.image(block, event.text) then return end
  if cache.mode == "projects" then
    projects.search(cache, nil, event.text)
  elseif cache.mode == "search" or cache.mode == "editProject" or (cache.mode == "new" and not cache.saving) then
    edit(block, nil, event.text)
  end
end

local function click(block, hit)
  local cache = block.cache
  local action, value = hit.action, hit.value
  if action == "preview" then
    cache.formError = clipboard.preview(block, value)
    return
  end
  if action == "fileActions" then return manage.open(block, "f", value) end
  if action == "pickFile" then
    cache.formError = clipboard.pick(block)
    return
  end
  if action == "f" then return manage.open(block, "f") end
  if action == "recipient" then return composer.recipient(block) end
  if action == "y" and cache.mode == "detail" and hit.x < cache.drawerX then
    cache.mode = "board"
    return boardKey(block, "y")
  end
  if action == "compose" then return composer.focus(block) end
  if action == "sendComment" then return composer.send(block) end
  if cache.composing then
    cache.comments[cache.composing].selected = nil
    cache.composing = nil
  end
  if cache.mode == "search" and action ~= "enter" and action ~= "esc" then
    if action == "/" then return end
    closeSearch(block, false)
  end
  if action == "menuRow" then
    cache.menu.index = value
    if not cache.menu.save then menu.input(block, {key = "enter"}) end
  elseif action == "navigate" or action == "j" or action == "q" then
    manage.open(block, action, value)
  elseif action == "newInLane" then
    beginTask(block, value)
  elseif action == "initialStatus" then
    cache.initialStatus = value
  elseif action == "lane" then
    cache.mode = "board"
    model.select(block, value, cache.row)
  elseif action == "card" or action == "cardSession" then
    local card = cache.lanes[value.lane][value.row]
    if card and card.task.id == value.id then
      model.select(block, value.lane, value.row)
      boardKey(block, "enter")
      if action == "cardSession" then manage.open(block, "j") end
    end
  elseif action == "chooseProject" then
    local row = cache.picker.visible[value]
    if row then selectProject(block, row.project) end
  elseif action == "clearProjectQuery" then
    projects.resetSearch(cache)
  elseif action == "menu" then
    return
  elseif action == "clearProject" then
    selectProject(block, nil)
  elseif action == "filterProject" then
    selectProject(block, value)
  elseif action == "selectFile" then
    cache.creation.index = value
  elseif action == "retryFile" then
    creation.retry(block, value)
  elseif action == "removeFile" then
    creation.remove(block, value)
  elseif action == "field" then
    if cache.focus == "path" and cache.mode == "new" then creation.path(block) end
    cache.focus = value
  else
    if cache.mode == "detail" and hit.x < cache.drawerX then cache.mode = "board" end
    key(block, { key = action })
  end
end

local function mouse(block, event)
  local cache = block.cache
  if event.kind == "wheel" and event.dy and event.dy ~= 0 then
    local delta = event.dy > 0 and -1 or 1
    if cache.mode == "menu" then
      menu.input(block, {key = delta > 0 and "down" or "up"})
    elseif cache.mode == "detail" then
      scroll(cache, delta * 3)
    elseif cache.mode == "new" then
      creation.move(cache.creation, delta)
    elseif cache.mode == "projects" then
      projects.move(cache, delta)
    elseif cache.mode == "board" then
      local lane = block.state.lane
      for i, region in pairs(cache.regions or {}) do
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

return { key = key, paste = paste, mouse = mouse }

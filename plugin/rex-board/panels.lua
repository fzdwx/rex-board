local multiline = require("rex-board.multiline")
local creation = require("rex-board.creation")
local i18n = require("rex-board.i18n")
local model = require("rex-board.model")
local panels = {}

local function panel(s, w, h, title)
  local c = s.colors
  local x = math.floor((s.width - w) / 2) + 1
  local y = math.floor((s.height - h) / 2) + 1
  s:modal(x, y, w, h)
  local row = y + (h >= 13 and 1 or 0)
  s:fill(x, y, w, h >= 13 and 3 or 1, c.tint)
  s:write(x + 2, row, title, c.accent, c.tint, true, w - 12)
  s:button(x + w - 9, row, 8, 1, "Esc  ×", c.body, c.tint, "esc")
  return x + 2, row + (h >= 13 and 3 or 1), y + h - (h >= 13 and 2 or 1)
end

local function description(s, x, y, width, height, active, bg)
  local field, c = s.cache.description, s.colors
  local lines, row, column, caret = multiline.layout(field, width)
  local first = active and math.max(1, row - height + 1) or 1
  for i = first, math.min(#lines, first + height - 1) do
    s:write(x, y + i - first, lines[i], c.ink, bg, false, width)
  end
  if active and not field.selected then
    s:write(x + column, y + row - first, caret, c.onButton, c.button)
  end
end

local function newTask(s)
  local cache, c, t = s.cache, s.colors, s.t
  local w, h = math.min(s.width - 2, 76), math.min(math.max(10, s.height - 2), 24)
  if h == 13 then h = 12 end
  local x, y, bottom = panel(s, w, h, t.newTask)
  local inputW = w - 4
  local extra = bottom - y - 8
  local gap = extra >= 6 and 1 or 0
  local lines = 1 + math.min(3, extra - 3 * gap)
  local function field(id, label, height)
    local input, active = cache[id], cache.focus == id
    local bg = active and c.tint or c.input
    if active and id == "description" and input.selected then bg = c.activeTint end
    s:write(x, y, label, active and c.accent or c.body, c.paper, true)
    if id == "description" and inputW > rex.text.width(label) + rex.text.width(t.newline) then
      s:write(x + inputW - rex.text.width(t.newline), y, t.newline, c.muted, c.paper)
    end
    s:fill(x, y + 1, inputW, height, bg)
    s:hit(x, y, inputW, height + 1, "field", id)
    if id == "description" then
      description(s, x + 1, y + 1, inputW - 2, height, active, bg)
    elseif active then
      s:field(x + 1, y + 1, inputW - 2, input, bg)
    else
      s:write(x + 1, y + 1, input.text, c.ink, bg, false, inputW - 2)
    end
    y = y + height + 1 + gap
  end
  local titleRow = y
  field("title", t.title, 1)
  local right = x + inputW
  for _, id in ipairs({"backlog", "todo"}) do
    local active = cache.initialStatus == id
    local size = rex.text.width(t[id]) + 2
    right = right - size
    s:button(right, titleRow, size, 1, t[id], active and c.onButton or c.body, active and c.button or c.input, "initialStatus", id)
    right = right - 1
  end
  if right - x >= 15 then s:write(right - 7, titleRow, "Ctrl T", c.muted, c.paper) end
  field("description", t.description, lines)
  field("project", t.projectField, 1)
  local path = cache.focus == "path"
  if path then
    s:write(x, y, t.pathHint, c.accent, c.paper, true, inputW)
    s:fill(x, y + 1, inputW, 1, c.tint)
    s:field(x + 1, y + 1, inputW - 2, cache.path, c.tint)
  else
    creation.draw(s, x, y, inputW, bottom - y - 1)
  end
  local status = bottom - 1
  if path and status == y + 1 then status = y end
  if cache.transfer then
    local transfer = cache.transfer
    local percent = math.floor(transfer.offset * 100 / (math.ceil(transfer.size / 3) * 4))
    s:fill(x, status, inputW, 1, c.paper)
    s:write(x, status, t.uploading .. " " .. percent .. "%  " .. transfer.name, c.accent, c.paper, true, inputW)
  elseif cache.formError then
    s:fill(x, status, inputW, 1, c.paper)
    s:write(x, status, i18n.error(t, cache.formError), c.danger, c.paper, false, inputW)
  elseif not path and #cache.creation.files > 0 and inputW >= rex.text.width(t.fileKeys) then
    s:write(x, status, t.fileKeys, c.muted, c.paper)
  end
  local button = path and t.addFile or (cache.saving and t.creating or t.create)
  local label = path and t.cancel or t.pick
  local buttonW, pickW = rex.text.width(button) + 2, rex.text.width(label) + 2
  s:button(x, bottom, pickW, 1, label, c.accent, c.tint, "ctrl+o")
  s:button(x + inputW - buttonW, bottom, buttonW, 1, button, c.onButton, c.button, "enter")
  if inputW - buttonW - pickW >= rex.text.width(t.nextField) + 4 and not path then
    s:write(x + pickW + 2, bottom, t.nextField, c.muted, c.paper)
  end
end

local function editProject(s)
  local c, cache = s.colors, s.cache
  local w = math.min(s.width - 2, 62)
  local x, y, bottom = panel(s, w, math.min(s.height - 2, 10), s.t.editProject)
  s:write(x, y, s.t.clearProject, c.muted, c.paper)
  s:fill(x, y + 2, w - 4, 1, c.input)
  s:field(x + 1, y + 2, w - 6, cache.project, c.input)
  if cache.formError then
    s:write(x, bottom - 1, i18n.error(s.t, cache.formError), c.danger, c.paper, false, w - 4)
  end
  s:button(x + w - 18, bottom, 14, 1, s.t.save, c.onButton, c.button, "enter")
end

local function drafts(s)
  local cache, c = s.cache, s.colors
  local rows = cache.drafts
  local w, h = math.min(s.width - 2, 82), math.min(s.height - 2, 22)
  local x, y, bottom = panel(s, w, h, s.t.drafts)
  local selected = 1
  for i, row in ipairs(rows) do
    if row.id == cache.draftID then selected = i end
  end
  local row = rows[selected]
  if not row then
    s:write(x, y, s.t.noDrafts, c.body, c.paper)
    return
  end
  s:write(x, y, "↑↓ " .. selected .. " / " .. #rows, c.muted, c.paper)
  local session = cache.sessions[row.session_id]
  if session then
    s:write(x + 12, y, session.provider_session_id, c.muted, c.paper, false, w - 16)
  end
  s:write(x, y + 1, model.line(row.title), c.ink, c.paper, true, w - 4)
  if row.project and row.project ~= "" then
    y = y + 1
    s:write(x, y + 1, string.format(s.t.projectLabel, row.project), c.accent, c.paper, false, w - 4)
  end
  for i, line in ipairs(rex.text.wrap(model.line(row.description), w - 4)) do
    if y + i + 1 >= bottom - 1 then break end
    s:write(x, y + i + 1, line, c.body, c.paper)
  end
  local confirmW = rex.text.width(s.t.confirm) + 2
  s:button(x, bottom, rex.text.width(s.t.discard) + 2, 1, s.t.discard, c.danger, c.dangerTint, "x")
  s:button(x + w - 4 - confirmW, bottom, confirmW, 1, s.t.confirm, c.onButton, c.button, "enter")
  if cache.formError or cache.error then
    s:write(x, bottom - 1, i18n.error(s.t, cache.formError or cache.error), c.danger, c.paper, false, w - 4)
  end
end

function panels.draw(s)
  if s.cache.mode == "new" then newTask(s)
  elseif s.cache.mode == "editProject" then editProject(s)
  else drafts(s) end
end

return panels

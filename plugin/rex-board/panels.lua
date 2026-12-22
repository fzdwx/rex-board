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

local function newTask(s)
  local cache, c = s.cache, s.colors
  local w, h = math.min(s.width - 2, 72), math.min(math.max(10, s.height - 2), 22)
  local x, y, bottom = panel(s, w, h, s.t.newTask)
  local inputW = w - 4
  local available = bottom - y - 1
  local inputH = available >= 12 and 3 or 1
  local gap = available >= 3 * (inputH + 1) + 2 and 1 or 0
  local function field(id, label, input)
    local active = cache.focus == id
    local bg = active and c.tint or c.input
    s:write(x, y, label, active and c.accent or c.body, c.paper, true)
    s:fill(x, y + 1, inputW, inputH, bg)
    s:hit(x, y, inputW, inputH + 1, "field", id)
    local row = y + 1 + math.floor(inputH / 2)
    if active then
      s:field(x + 1, row, inputW - 2, input, bg)
    else
      s:write(x + 1, row, input.text, c.ink, bg, false, inputW - 2)
    end
    y = y + inputH + 1 + gap
  end
  local right = x + inputW
  for _, id in ipairs({"backlog", "todo"}) do
    local active = cache.initialStatus == id
    local size = rex.text.width(s.t[id]) + 2
    right = right - size
    s:button(right, y, size, 1, s.t[id], active and c.onButton or c.body, active and c.button or c.input, "initialStatus", id)
    right = right - 1
  end
  if right - x >= 15 then s:write(right - 7, y, "Ctrl T", c.muted, c.paper) end
  field("title", s.t.title, cache.title)
  field("description", s.t.description, cache.description)
  field("project", s.t.projectField, cache.project)
  if cache.formError then
    s:write(x, bottom - 1, i18n.error(s.t, cache.formError), c.danger, c.paper, false, inputW)
  end
  local button = cache.saving and s.t.creating or s.t.create
  local buttonW = rex.text.width(button) + 2
  s:button(x + inputW - buttonW, bottom, buttonW, 1, button, c.onButton, c.button, "enter")
  s:write(x, bottom, s.t.nextField, c.muted, c.paper)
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

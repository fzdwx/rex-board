local i18n = require("rex-board.i18n")
local model = require("rex-board.model")
local projects = require("rex-board.projects")
local collaboration = require("rex-board.collaboration")
local panels = {}

local function panel(s, w, h, title)
  local c = s.colors
  local x = math.floor((s.width - w) / 2) + 1
  local y = math.floor((s.height - h) / 2) + 1
  s:fill(1, 1, s.width, s.height, c.overlay)
  s:fill(x + 1, y + 1, w, h, c.shadow)
  s:fill(x, y, w, h, c.paper)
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

local function details(s, card, w)
  local c = s.colors
  local lines = {}
  local function text(value, color, bold)
    for _, line in ipairs(rex.text.wrap(value, w)) do
      table.insert(lines, { text = line, fg = color or c.body, bold = bold })
    end
  end
  local function space()
    table.insert(lines, { text = "", fg = c.body })
  end
  local function paragraph(value)
    if not value or value == "" then return end
    for line in (value .. "\n"):gmatch("(.-)\n") do
      if line == "" then space() else text(model.line(line)) end
    end
  end

  text(card.ref .. "  " .. card.title, c.ink, true)
  for _, key in ipairs({"priority", "labels", "assignee", "due"}) do
    local value = card.task[key]
    if value and value ~= "" then text(s.t[key] .. "  " .. model.line(value)) end
  end
  if card.blocked then text("! " .. s.t.blocked, c.danger, true) end
  for _, edge in ipairs(collaboration.edges(s.cache, card.task)) do
    text(s.t[edge.kind] .. "  " .. edge.card.ref .. "  " .. edge.card.title, c.active)
  end
  if card.description ~= "" then
    space()
    paragraph(card.task.description)
  end
  space()
  text(string.format(s.t.projectLabel, projects.label(s.t, card.task.project or "")), c.accent)
  text(string.format(s.t.taskID, card.task.id), c.muted)
  text(string.format(s.t.createdAt, model.date(card.task.created_at)), c.muted)
  space()
  for _, file in ipairs(card.task.attachments or {}) do
    text(s.t.files .. "  " .. file.name .. "  " .. file.size .. " B", c.active)
  end
  for _, link in ipairs(card.task.links or {}) do
    local session = s.cache.sessions[link.session_id]
    if session then text(s.t[link.role] .. "  " .. session.provider_session_id, c.muted) end
  end
  if card.task.activity and #card.task.activity > 0 then
    text(s.t.timeline, c.ink, true)
    for _, event in ipairs(card.task.activity) do
      local label = event.kind == "return" and s.t.feedback or s.t[event.kind]
      text(model.date(event.created_at) .. "  " .. (label or event.kind), c.accent)
      paragraph(event.text)
    end
    space()
  end
  if card.latestSession then
    local runtime = s.cache.runtimes[card.latestSession.runtime_id]
    text(string.format(s.t.latest, runtime and runtime.name or card.latestSession.runtime_id))
    text(string.format(s.t.session, card.latestSession.provider_session_id))
    space()
  end
  if #card.updates > 0 then
    text(s.t.history, c.ink, true)
    for _, update in ipairs(card.updates) do
      local state = model.workflow[update.state]
      text(model.date(update.created_at, "%m/%d %H:%M") .. "  " .. s.t[state and state.key or "unknown"], c.accent)
      local session = s.cache.sessions[update.session_id]
      if session and (not card.latestSession or session.id ~= card.latestSession.id) then
        text(string.format(s.t.session, session.provider_session_id), c.muted)
      end
      paragraph(update.message)
    end
    if #card.runs == 0 then return lines end
    space()
  end
  text(string.format(s.t.runs, #card.runs), c.ink, true)
  if #card.runs == 0 and not card.latestSession then text(s.t.noAgent, c.muted) end
  for i, run in ipairs(card.runs) do
    local status = model.status(run)
    local provider, runtime, session = model.source(s.cache, run)
    local colors = { failed = c.danger, canceled = c.muted, success = c.success }
    space()
    text(string.format("%02d  %s  ·  %s", #card.runs - i + 1,
      s.t[status.key], model.date(run.started_at or run.created_at)), colors[run.status] or c.active, true)
    local name = runtime
    if provider and not name:lower():find(provider:lower(), 1, true) then
      name = provider .. " · " .. name
    end
    text(string.format(s.t.runtime, name))
    if runtime ~= run.runtime_id then text(string.format(s.t.runtimeID, model.line(run.runtime_id)), c.muted) end
    if session ~= "" then text(string.format(s.t.session, session)) end
    if run.session_id and run.session_id ~= "" and run.session_id ~= session then
      text(string.format(s.t.internalID, model.line(run.session_id)), c.muted)
    end
    text(string.format(s.t.runID, run.id), c.muted)
    if run.prompt and run.prompt ~= "" then
      space()
      text(s.t.prompt, c.ink, true)
      paragraph(run.prompt)
    end
    if run.error_text and run.error_text ~= "" then
      space()
      text(s.t.error, c.danger, true)
      paragraph(run.error_text)
    end
    if run.result_text and run.result_text ~= "" then
      space()
      text(s.t.result, c.ink, true)
      paragraph(run.result_text)
    end
  end
  return lines
end

local function detail(s)
  local cache, c = s.cache, s.colors
  local card = cache.selected
  local w = math.min(s.width - 2, 88)
  local lines = details(s, card, w - 6)
  local h = math.min(s.height - 2, math.max(16, #lines + 7), 42)
  local x, y, bottom = panel(s, w, h, string.format(s.t.taskDetails, model.columnName(s.t, cache.columns[s.state.lane])))
  local available = bottom - y - 1
  cache.detailPage = available
  cache.detailMax = math.max(0, #lines - available)
  cache.scroll = math.min(cache.scroll, cache.detailMax)
  for i = 1, available do
    local line = lines[cache.scroll + i]
    if not line then break end
    s:write(x, y + i - 1, line.text, line.fg, c.paper, line.bold, w - 6)
  end
  if cache.detailMax > 0 then
    local thumb = math.max(1, math.floor(available * available / #lines))
    local top = math.floor((available - thumb) * cache.scroll / cache.detailMax)
    s:fill(x + w - 5, y, 1, available, c.input)
    s:fill(x + w - 5, y + top, 1, thumb, c.accent)
  end
  if cache.formError then
    s:write(x, bottom - 1, i18n.error(s.t, cache.formError), c.danger, c.paper, false, w - 4)
  end
  if w >= 55 then
    s:button(x + w - 26, y - (h >= 13 and 2 or 1), 13, 1, s.t.detailsHint, c.accent, c.tint, "?")
  end
  if card.status == model.workflow.review then
    s:button(x, bottom, 12, 1, s.t.accept, c.onButton, c.button, "a")
  end
  local projectX = x + (card.status == model.workflow.review and 13 or 0)
  local label = cache.copied and s.t.copied or s.t.copyID
  local copyW = math.min(w - 17, rex.text.width(s.t.copyID) + 2)
  local copyX = x + w - 4 - copyW
  if copyX - projectX >= 12 then
    s:button(projectX, bottom, 11, 1, s.t.projectAction, c.accent, c.tint, "p")
    if cache.detailMax > 0 and copyX - projectX >= 25 then
      s:write(projectX + 13, bottom, s.t.scroll, c.muted, c.paper)
    end
  end
  s:button(copyX, bottom, copyW, 1, label, c.accent, c.tint, "y")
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
  elseif s.cache.mode == "detail" then detail(s)
  else drafts(s) end
end

return panels

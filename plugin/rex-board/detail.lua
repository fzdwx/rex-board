local composer = require("rex-board.composer")
local i18n = require("rex-board.i18n")
local model = require("rex-board.model")
local projects = require("rex-board.projects")
local activity = require("rex-board.activity")
local attachments = require("rex-board.attachments")
local width = rex.text.width

-- Keep the action bar fixed and register click targets only for visible rows.
local function content(s, card, w)
  local task, t, c = card.task, s.t, s.colors
  local rows = {}
  local function row()
    local parts = {}
    table.insert(rows, parts)
    return parts
  end
  local function part(parts, offset, size, label, fg, bg, action, value, bold, thumbnail)
    table.insert(parts, {
      offset = offset, size = size, label = label, fg = fg, bg = bg or c.paper,
      action = action, value = value, bold = bold, thumbnail = thumbnail,
    })
  end
  local function text(label, fg, bold, indent)
    indent = indent or 0
    part(row(), indent, w - indent, label, fg, nil, nil, nil, bold)
  end
  local function paragraph(value, indent, fg, bold)
    if not value or value == "" then return end
    for line in (value .. "\n"):gmatch("(.-)\n") do
      if line == "" then row() end
      for _, wrapped in ipairs(rex.text.wrap(model.line(line), w - indent)) do
        text(wrapped, fg or c.body, bold, indent)
      end
    end
  end
  local function section(label, action, key)
    row()
    local parts = row()
    local length = action and width(action) + 2 or 0
    part(parts, 0, w - length, label, c.ink, nil, nil, nil, true)
    if action then part(parts, w - length, length, " " .. action, c.accent, c.tint, key, nil, true) end
  end
  local function actions(items)
    local parts, left = row(), 0
    for _, item in ipairs(items) do
      local size = width(item[1]) + 2
      if left + size > w then parts, left = row(), 0 end
      part(parts, left, size, " " .. item[1], c.accent, c.tint, item[2], nil, true)
      left = left + size + 1
    end
  end
  local function link(label, suffix, action, value, color, bg)
    local parts = row()
    local right = math.min(math.floor(w * 0.48), width(suffix) + 2)
    part(parts, 0, w - right, " " .. label, color or c.body, bg or c.canvas, action, value)
    part(parts, w - right, right, " " .. suffix, color or c.accent, bg or c.canvas, action, value, true)
  end
  paragraph(card.title, 0, c.ink, true)
  if #card.waiting > 0 then
    for _, other in ipairs(card.waiting) do
      link(t.waiting .. " " .. other.ref .. "  " .. other.title, "↗", "navigate", other.task.id, c.danger, c.dangerTint)
    end
  end
  row()
  local function fields(left, first, right, second, key)
    local parts = row()
    local half = math.floor(w / 2)
    local function field(offset, label, value, action)
      local size = math.min(10, math.floor(half / 2))
      part(parts, offset, size, label, c.muted, nil, action)
      part(parts, offset + size, half - size - 1, value ~= "" and value or "—", c.ink, nil, action, nil, true)
    end
    field(0, left, first, key or "e")
    field(half, right, second, "e")
  end
  fields(t.projectShort, projects.label(t, task.project or ""), t.priorityShort, task.priority or "—", "p")
  fields(t.dueShort, task.due or "—", t.labels, task.labels or "—")
  if card.description ~= "" then
    section(t.descriptionShort)
    paragraph(task.description, 0)
  end

  local files = task.attachments or {}
  section(t.files .. "  " .. #files, "F  " .. t.addAttachment, "f")
  for i, file in ipairs(files) do
    if i > 1 and s.height >= 32 then row() end
    attachments.rows(s, row, part, w, file)
  end

  local links = task.links or {}
  section(t.sessions .. "  " .. #links, "S " .. t.link, "s")
  for index, entry in ipairs(links) do
    local session = s.cache.sessions[entry.session_id]
    if session then
      local name = model.sessionName(s.cache, session)
      local ref = rex.text.truncate(session.provider_session_id, 13, "…")
      local title = model.sessionTitle(s.cache, session) or name
      local key = index <= 9 and tostring(index) .. " " or ""
      link(title, key .. (session.block_id and t.open .. " ↗" or t.bindShort), "j", session.id)
      part(row(), 1, w - 2, t[entry.role] .. " · " .. name .. "  " .. ref, c.muted, nil, "j", session.id)
    end
  end
  if #links == 0 and not card.latestSession then text(t.noAgent, c.muted) end

  if t[task.status_reason] then text(t[task.status_reason], c.danger, true) end
  local progress = card.completed .. "/" .. #card.children
  if #card.children > 0 then
    section(t.subtasks .. "  " .. progress, "G " .. t.relationsShort, "g")
    text(t.derived, c.muted)
  else
    section(t.relations, "G " .. t.actions, "g")
  end
  actions({{"＋ " .. t.newChild, "k"}, {t.existing, "i"}, {"＋ " .. t.addPrerequisite, "w"}})
  if card.parent then
    link(t.parentTask .. "  " .. card.parent.ref .. "  " .. card.parent.title, "↗", "navigate", card.parent.task.id)
  end
  local step
  for _, child in ipairs(card.children) do
    if card.steps and card.steps > 1 and step ~= child.step then
      step = child.step
      text(string.format(t.step, step), c.muted)
    end
    local label = child.ref .. "  " .. child.title
    local wait = child.waiting[1]
    local state = wait and t.waiting .. " " .. wait.ref or t[child.status.key]
    local color = wait and c.danger or (child.column == "done" and c.success or c.active)
    link(label, state, "navigate", child.task.id, color)
  end
  for _, edge in ipairs(card.edges) do
    local other = edge.card
    if not other.task.archived and edge.kind ~= "parent" and edge.kind ~= "child" then
      local kind = edge.kind
      if kind == "blocks" and edge.satisfied then kind = "nextTasks" end
      if kind == "blocked_by" and edge.satisfied then kind = "dependencies" end
      if kind ~= "blocked_by" then
        local label = t[kind] .. "  " .. other.ref .. "  " .. other.title
        link(label, t[other.status.key], "navigate", other.task.id)
      end
    end
  end

  local hasComments = false
  for _, item in ipairs(task.activity or {}) do
    if item.kind == "comment" then hasComments = true break end
  end
  local timeline = #rows
  section(t.timeline, hasComments and ("O " .. t.manageComments), "o")
  for _, event in ipairs(activity(s.cache, card, t)) do
    local entry = row()
    part(entry, 0, 3, "●", c.active)
    part(entry, 3, 13, model.date(event.at, "%m/%d %H:%M"), c.muted)
    part(entry, 16, w - 16, event.label, c.ink, nil, nil, nil, true)
    paragraph(event.body, 3)
    for _, file in ipairs(task.attachments or {}) do
      if event.id and file.comment_id == event.id then
        link("📎 " .. file.name, t.preview, "preview", file)
      end
    end
  end
  text("○  " .. model.date(task.created_at, "%m/%d %H:%M") .. "   " .. t.createdShort, c.muted)
  if #card.runs > 0 then section(string.format(t.runs, #card.runs)) end
  for _, run in ipairs(card.runs) do
    local status = model.status(run)
    local color = run.status == "failed" and c.danger or c.active
    local provider, runtime, session = model.source(s.cache, run)
    text(t[status.key] .. "  " .. model.date(run.started_at or run.created_at) .. "  " .. (provider or runtime), color, true)
    if session ~= "" and not s.cache.sessions[run.session_id] then text(session, c.muted) end
    for _, key in ipairs({"prompt", "error", "result"}) do
      local value = run[key .. "_text"] or run[key]
      if value and value ~= "" then
        text(t[key], key == "error" and c.danger or c.ink, true)
        paragraph(value, 2)
      end
    end
  end
  return rows, timeline
end

return function(s, start, size)
  local cache, c, t = s.cache, s.colors, s.t
  local card = cache.selected
  cache.drawerX = start
  s:fill(start, 1, size, s.height, c.paper)
  if start > 1 then s:fill(start, 1, 1, s.height, c.shadow) end
  local pad = size >= 54 and 3 or 1
  local x, w = start + pad, size - 2 * pad
  local tall = s.height >= 20
  local y = tall and 2 or 1
  local title = string.format(t.taskDetails, model.columnName(t, card.columnInfo))
  s:fill(start + 1, 1, size - 1, tall and 3 or 1, c.tint)
  local prefix = w >= width(title) + 17 and card.ref .. "  " or ""
  s:write(x, y, prefix .. title, c.accent, c.tint, true, w - 7)
  s:button(x + w - 6, y, 6, 1, "Esc ×", c.body, c.tint, "esc")
  local function toolbar(at, buttons)
    local left = x
    for _, item in ipairs(buttons) do
      local length = width(item[1]) + 2
      if left + length <= x + w then
        s:button(left, at, length, 1, item[1], item[3] or c.body, item[4] or c.input, item[2])
        left = left + length + 1
      end
    end
  end
  local top = tall and 7 or 3
  local jump = t.link
  if card.latestSession then
    jump = #(card.task.links or {}) == 1 and not card.latestSession.block_id and t.bindShort or t.openSession
  end
  local tools = {
    {"J " .. (s.state.session_view and t.backTerminal or jump), "j", c.onButton, c.button},
    {"E " .. t.editShort, "e"}, {"M " .. t.moveShort, "m"}, {"H " .. t.actions, "h"},
  }
  if not s.state.session_view then
    table.insert(tools, 2, {"Q " .. t.sessionTasks, "q"})
    table.insert(tools, {"V " .. t.splitShort, "v"})
  end
  toolbar(tall and 5 or 2, tools)
  local footer = tall and s.height - 2 or s.height - 1
  local bottom = composer.draw(s, x, footer - (tall and 2 or 1), w) - 1
  if tall then s:fill(start + 1, footer - 1, size - 1, 4, c.canvas) end
  if card.column == "in_review" and #card.children == 0 then
    toolbar(footer, {{t.accept, "a", c.success, c.successTint}, {"Z " .. t.feedback, "z", c.danger, c.dangerTint}})
  else
    toolbar(footer, {{"F " .. t.files, "f"}, {t.projectAction, "p"}})
  end
  local copy = cache.copied and t.copied or t.copyID
  local copyX = x + w - width(copy) - 2
  if w >= 62 then
    s:button(copyX, footer, width(copy) + 2, 1, copy, c.muted, c.canvas, "y")
  else
    s:button(copyX, footer + 1, width(copy) + 2, 1, copy, c.muted, c.paper, "y")
  end
  local err = cache.formError or cache.error
  if err then
    s:write(x, bottom, i18n.error(t, err), c.danger, c.paper, true, w)
    bottom = bottom - 1
  elseif cache.sent == card.task.id then
    s:write(x, bottom, t.sent, c.success, c.paper, true, w)
    bottom = bottom - 1
  elseif cache.transfer and cache.transfer.task == card.task.id then
    local progress = math.floor(75 * cache.transfer.offset / cache.transfer.size)
    s:write(x, bottom, t.uploading .. " " .. progress .. "%  " .. cache.transfer.name, c.active, c.paper, true, w)
    bottom = bottom - 1
  elseif cache.uploaded and cache.uploaded.task == card.task.id then
    s:write(x, bottom, "✓ " .. t.uploaded .. "  " .. cache.uploaded.name, c.success, c.paper, true, w)
    bottom = bottom - 1
  end
  local rows, timeline = content(s, card, w)
  if cache.showActivity == card.task.id then
    cache.scroll, cache.showActivity = timeline, nil
  end
  local visible = bottom - top + 1
  cache.detailPage = visible
  cache.detailMax = math.max(0, #rows - visible)
  cache.scroll = math.min(cache.scroll, cache.detailMax)
  for i = 1, math.min(visible, #rows - cache.scroll) do
    local at = top + i - 1
    for _, p in ipairs(rows[cache.scroll + i]) do
      local left = x + p.offset
      if p.bg ~= c.paper then s:fill(left, at, p.size, 1, p.bg) end
      s:write(left, at, p.label, p.fg, p.bg, p.bold, p.size)
      if p.thumbnail then attachments.thumbnail(s, p.value, left, at, p.thumbnail) end
      if p.action then s:hit(left, at, p.size, 1, p.action, p.value) end
    end
  end
  if cache.detailMax > 0 then
    local hint = t.scroll .. "  " .. (cache.scroll + 1) .. "/" .. #rows
    local limit = w >= 62 and w or copyX - x
    s:write(x, footer + 1, hint, c.muted, tall and c.canvas or c.paper, false, limit)
    local thumb = math.max(1, math.floor(visible * visible / #rows))
    local offset = math.floor((visible - thumb) * cache.scroll / cache.detailMax)
    s:fill(start + size - 1, top, 1, visible, c.input)
    s:fill(start + size - 1, top + offset, 1, thumb, c.accent)
  end
end

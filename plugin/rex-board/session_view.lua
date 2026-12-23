local model = require("rex-board.model")
local i18n = require("rex-board.i18n")
local width = rex.text.width

local function taskRow(s, card, row, y, height)
  local c, t = s.colors, s.t
  local selected = s.cache.row == row
  local bg = selected and c.tint or c.paper
  local x, w = 4, s.width - 6
  s:fill(2, y, s.width - 2, height, bg)
  s:hit(2, y, s.width - 2, height, "card", {lane = 1, row = row, id = card.task.id})
  local top = y + (height >= 6 and 1 or 0)
  local color = ({c.muted, c.active, c.review, c.danger, c.success, c.muted, c.muted})[card.status.lane]
  local status = model.columnName(t, card.columnInfo)
  local statusW = math.min(width(status), math.floor(w * 0.42))
  s:write(x + w - statusW, top, status, color, bg, true, statusW)
  local ref = card.ref
  local count = #(card.task.attachments or {})
  if count > 0 then ref = ref .. "  📎 " .. count end
  if (card.task.project or "") ~= "" then ref = ref .. "  ·  " .. card.task.project end
  s:write(x, top, ref, c.muted, bg, false, w - statusW - 2)
  if selected then s:write(x, top, card.ref, c.onButton, c.button, true, w - statusW - 2) end
  s:write(x, top + 1, card.title, c.ink, bg, true, w)
  if height >= 3 then
    local summary = card.preview or card.description
    if #card.waiting > 0 then
      local other = card.waiting[1]
      s:write(x, top + 2, t.waiting .. " " .. other.ref .. " · " .. other.title, c.danger, bg, false, w)
    else
      s:write(x, top + 2, summary, c.body, bg, false, w)
    end
  end
  if height >= 4 then
    local stamp = model.date(card.task.updated_at or card.task.created_at, "%m/%d %H:%M")
    local board = card.board and card.board.name or "Rex Board"
    if #card.children > 0 then board = board .. "  ·  " .. t.subtasks .. " " .. card.completed .. "/" .. #card.children end
    s:write(x, top + 3, board, c.muted, bg, false, w - width(stamp) - 1)
    s:write(x + w - width(stamp), top + 3, stamp, c.muted, bg)
  end
end

return function(s)
  local c, t, cache = s.colors, s.t, s.cache
  local compact = s.height < 16
  local x, w = 3, s.width - 4
  local top = compact and 1 or 2
  local session = cache.sessions[s.state.session_id]
  s:fill(1, 1, s.width, s.height, c.canvas)
  s:fill(1, 1, s.width, top + 2, c.paper)
  local back = "J " .. t.backTerminal
  local size = width(back) + 2
  s:button(x + w - size, top, size, 1, back, c.onButton, c.button, "j")
  s:write(x, top, t.sessionTasks .. "  " .. cache.count, c.accent, c.paper, true, w - size - 1)
  if session then
    local name = model.providerName(cache.runtimes[session.runtime_id]) or "Agent"
    s:write(x, top + 1, name .. "  ·  " .. cache.sessionLabel, c.ink, c.paper, true, w)
  end
  local search = top + (compact and 2 or 3)
  s:fill(x, search, w, 1, c.input)
  s:hit(x, search, w, 1, "/")
  s:write(x + 1, search, "/", c.accent, c.input, true)
  if cache.mode == "search" then
    s:field(x + 3, search, w - 4, cache.input, c.input)
  elseif cache.query ~= "" then
    s:write(x + 3, search, cache.query, c.body, c.input, false, w - 7)
    s:button(x + w - 3, search, 3, 1, "×", c.accent, c.input, "esc")
  else
    s:write(x + 3, search, t.searchTasks, c.muted, c.input, false, w - 4)
  end
  local firstY = search + (compact and 1 or 2)
  local foot = s.height - (s.height >= 20 and 1 or 0)
  local available = foot - firstY - 1
  local height = available >= 20 and 6 or (available >= 9 and 4 or 3)
  cache.pageSize = math.max(1, math.floor((available + 1) / (height + 1)))
  local first = math.max(1, math.min(cache.first[1], cache.row, cache.count - cache.pageSize + 1))
  first = math.max(first, cache.row - cache.pageSize + 1)
  cache.first[1] = first
  for row = first, math.min(cache.count, first + cache.pageSize - 1) do
    taskRow(s, cache.lanes[1][row], row, firstY + (row - first) * (height + 1), height)
  end
  if cache.count == 0 then
    local label = cache.query ~= "" and t.noMatches or t.noSessionTasks
    if not session then label = t.noTerminalSession end
    if not cache.synced then label = cache.error and t.reconnecting or t.loading end
    local y = firstY + math.floor(available / 2) - 1
    s:center(2, y, s.width - 2, label, c.muted, c.canvas)
    if cache.synced and not session then s:center(x, y + 2, w, "rex-board context", c.accent, c.canvas, true) end
  end
  s:fill(1, foot, s.width, s.height - foot + 1, c.paper)
  local err = cache.formError or cache.error
  if err then
    s:write(x, foot, i18n.error(t, err), c.danger, c.paper, true, w)
  else
    local hint = cache.mode == "search" and t.apply or t.details
    local position = cache.count > 0 and cache.row .. " / " .. cache.count or ""
    s:button(x, foot, width(hint) + 8, 1, "Enter " .. hint, c.accent, c.tint, "enter")
    s:write(x + w - width(position), foot, position, c.muted, c.paper)
    if w >= width(hint) + width(position) + width(t.refresh) + 16 then
      s:button(x + width(hint) + 10, foot, width(t.refresh) + 4, 1, "R " .. t.refresh, c.body, c.paper, "r")
    end
  end
end

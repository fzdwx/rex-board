local i18n = require("rex-board.i18n")
local projects = require("rex-board.projects")
local sessionView = require("rex-board.session_view")
local lanes = require("rex-board.lanes")
local screen = require("rex-board.screen")
local menu = require("rex-board.menu")
local detail = require("rex-board.detail")
local panels = require("rex-board.panels")

local width = rex.text.width

local function header(s, x, w, height)
  local c, cache = s.colors, s.cache
  local y = math.floor(height / 2) + 1
  local h = 1
  local top = y
  s:fill(1, 1, s.width, height, c.paper)

  local projectX = x
  if w >= 84 then
    projectX = x + 18
    s:write(x, y, " B ", c.accent, c.tint, true)
    s:write(x + 5, y, cache.board and cache.board.name or "Rex Board", c.ink, c.paper, true, 10)
    s:write(x + 16, y, "▾", c.accent, c.paper)
  elseif w >= 50 then
    projectX = x + 11
    s:write(x, y, cache.board and cache.board.name or "Rex Board", c.ink, c.paper, true, 8)
    s:write(x + 9, y, "▾", c.accent, c.paper)
  end

  if projectX > x then s:hit(x, y, projectX - x, 1, "b") end
  local editing = cache.mode == "search"
  local filtered = cache.query ~= ""
  local add = w >= 66 and "＋ " .. s.t.newTask .. "  N" or "＋ " .. s.t.newShort
  local addW = width(add) + (w >= 66 and 4 or 2)
  local addX = x + w - addW
  s:button(addX, top, addW, h, add, c.onButton, c.button, "n")

  local searchW = math.min(31, math.floor(w * 0.33))
  local searchX = addX - searchW - (w >= 66 and 2 or 1)
  local bg = (editing or filtered) and c.tint or c.input
  s:fill(searchX, top, searchW, h, bg)
  s:hit(searchX, top, searchW, h, "/")
  s:write(searchX + 1, y, "/", c.accent, bg, true)
  if editing then
    s:field(searchX + 3, y, searchW - 4, cache.input, bg)
  elseif filtered then
    s:write(searchX + 3, y, cache.query, c.ink, bg, false, searchW - 6)
    s:button(searchX + searchW - 3, y, 3, 1, "×", c.accent, bg, "esc")
  else
    local label = searchW >= width(s.t.searchTasks) + 4 and s.t.searchTasks or s.t.search
    s:write(searchX + 3, y, label, c.muted, bg, false, searchW - 3)
  end

  local projectW = projects.trigger(s, projectX, y, searchX - projectX - 1)
  local start = projectX + projectW + 3
  local done, total = cache.done, cache.count
  local progress = string.format(s.t.progress, done, total)
  local available = searchX - start - 2
  if cache.synced and available >= width(progress) then
    local toggle = "Y " .. (s.state.show_done and s.t.hideDone or s.t.showDone)
    local buttonW = width(toggle) + 2
    if available >= width(progress) + buttonW + 2 then
      s:button(searchX - buttonW - 2, y, buttonW, 1, toggle, c.accent, c.tint, "y")
      available = available - buttonW - 2
    end
    local size = math.min(12, available - width(progress) - 2)
    if size >= 5 then
      local bar = math.floor(size * done / math.max(total, 1))
      s:write(start, y, string.rep("━", size), c.line, c.paper)
      s:write(start, y, string.rep("━", bar), c.success, c.paper)
      start = start + size + 2
    end
    s:write(start, y, progress, c.body, c.paper)
    s:hit(start, y, width(progress), 1, "y")
  end
  return projectX
end

local function footer(s, x, w, h)
  local cache, c = s.cache, s.colors
  local y = s.height - math.floor(h / 2)
  s:fill(1, s.height - h + 1, s.width, h, c.paper)
  local t = s.t
  local status = cache.synced and string.format(t.synced, cache.synced) or t.syncing
  if cache.error then
    status = i18n.error(t, cache.error)
    if cache.synced then status = string.format(t.stale, status) end
  elseif cache.notice then
    status = t[cache.notice]
  end
  local show = w >= 72 or cache.error or cache.notice
  local right = x + w
  if show then
    local label = rex.text.truncate(status, w - 6, "…")
    right = x + w - width(label) - 2
    s:write(right, y, "●", cache.error and c.danger or c.success, c.paper)
    s:write(right + 2, y, label, cache.error and c.danger or c.muted, c.paper)
    s:hit(right, y, w + x - right, 1, "r")
    right = right - 2
  end

  local hints = {
    { "H", t.actions, "h" }, { "B", t.boards, "b" }, { "L", t.switchLanguage, "l" },
    { "R", t.refresh, "r" }, { "T", s.state.theme == "dark" and t.light or t.dark, "t" },
  }
  if cache.selected then
    local quick = {
      { "J", t.openSession, "j" }, { "Q", t.sessionTasks, "q" },
      { "E", t.editShort, "e" }, { "M", t.moveShort, "m" }, { "G", t.relationsShort, "g" },
      { "S", t.sessions, "s" }, { "V", t.splitShort, "v" },
    }
    for i, item in ipairs(quick) do table.insert(hints, i + 1, item) end
  end
  if #cache.drafts > 0 then
    table.insert(hints, 1, { "D", string.format(t.draftCount, #cache.drafts), "d" })
  end
  if cache.mode == "projects" then
    hints = { { "↑ ↓", t.selectProject }, { "Enter", t.apply }, { "Esc", t.cancel } }
  elseif cache.mode == "search" then
    hints = { { "Enter", t.apply, "enter" }, { "Esc", t.cancel, "esc" } }
  elseif cache.query ~= "" then
    table.insert(hints, 1, { "Esc", t.clearFilter, "esc" })
  end
  for _, hint in ipairs(hints) do
    local key, label, action = unpack(hint)
    local size = width(key) + width(label) + 3
    if x + size <= right then
      s:write(x, y, " " .. key .. " ", c.body, c.input, true)
      s:write(x + width(key) + 3, y, label, c.muted, c.paper)
      if action then s:hit(x, y, size, 1, action) end
      x = x + size + (w >= 110 and 4 or 2)
    end
  end
end

local function scene(s, drawer)
  local c = s.colors
  local full = s.width
  if s.state.session_view then
    if drawer then return detail(s, 1, full) end
    return sessionView(s)
  end
  if drawer then
    local panelWidth = math.min(82, math.max(56, math.floor(full * 0.41)))
    if s.state.source or full - panelWidth < 44 then return detail(s, 1, full) end
    s.width = full - panelWidth
  end
  s:fill(1, 1, s.width, s.height, c.canvas)
  local margin = s.width >= 120 and 3 or 1
  local w = s.width - margin * 2
  local x = math.floor((s.width - w) / 2) + 1
  local head = s.height >= 16 and 3 or 1
  local gap = s.height >= 16 and 1 or 0
  local foot = s.height >= 28 and 3 or 1
  local anchor = header(s, x, w, head)
  footer(s, x, w, foot)
  lanes(s, x, head + gap + 1, w, s.height - head - foot - gap * 2)
  if drawer then
    local start = s.width + 1
    s.width = full
    detail(s, start, full - start + 1)
  end
  if s.cache.mode == "projects" then projects.draw(s, anchor, head + 1) end
end

return function(block, frame)
  local s = screen.new(frame, block)
  local c, cache = s.colors, s.cache
  if s.width < 34 or s.height < 10 then
    s:fill(1, 1, s.width, s.height, c.canvas)
    s:center(1, math.max(1, math.floor(s.height / 2)), s.width,
      s.t.resize, c.body, c.canvas)
    return
  end
  if s.cache.mode == "waiting" then
    s:fill(1, 1, s.width, s.height, c.paper)
    s:center(1, math.floor(s.height / 2), s.width, s.t.noSelection, c.muted, c.paper)
    return
  end
  local mode = cache.mode
  local drawer = mode == "detail" or mode == "editProject" or (mode == "menu" and cache.previousMode == "detail")
  if mode == "menu" or mode == "new" or mode == "editProject" or mode == "drafts" then
    s:backdrop()
  end
  scene(s, drawer and cache.selected ~= nil)
  s.colors = c
  if mode == "menu" then
    menu.draw(s)
  elseif mode == "new" or mode == "editProject" or mode == "drafts" then
    panels.draw(s)
  end
end

local i18n = require("rex-board.i18n")
local menu = {}

function menu.open(block, title, rows)
  local cache = block.cache
  if cache.mode ~= "menu" then cache.previousMode = cache.mode end
  cache.mode = "menu"
  cache.menu = { title = title, rows = rows, index = 1, query = rex.tui.field {} }
end

function menu.form(block, title, fields, save)
  menu.open(block, title, {})
  local m = block.cache.menu
  m.save = save
  for _, field in ipairs(fields) do
    field.input = rex.tui.field { text = field.value or "" }
    table.insert(m.rows, field)
  end
end

function menu.close(block)
  local cache = block.cache
  cache.mode = cache.selected and cache.previousMode or "board"
  cache.menu = nil
end

local function matches(m)
  local query = m.query.text:lower()
  if m.save or query == "" then return m.rows end
  local rows = {}
  for _, item in ipairs(m.rows) do
    if (item.search or item.label):lower():find(query, 1, true) then table.insert(rows, item) end
  end
  return rows
end

function menu.input(block, event, paste)
  local m, key = block.cache.menu, event.key
  if key == "esc" then return menu.close(block) end
  if paste and m.pasteImage and paste:match("^data:image/png;base64,") then
    m.error = m.pasteImage(paste:gsub("%s", ""))
    return
  end
  local rows = matches(m)
  local item = rows[m.index]
  if key == "up" or key == "down" or key == "tab" or key == "shift+tab" then
    local delta = (key == "up" or key == "shift+tab") and -1 or 1
    m.index = (m.index - 1 + delta) % math.max(1, #rows) + 1
  elseif key == "enter" then
    if m.save then
      local values = {}
      for _, f in ipairs(rows) do values[f.key] = f.input.text end
      m.error = m.save(values)
    elseif item then
      m.error = item.run()
    end
  else
    local field = m.save and item.input or m.query
    if paste then field:insert((paste:gsub("[%c]", " "))) else field:key(event) end
    if not m.save then m.index = 1 end
    m.error = nil
  end
end

function menu.draw(s)
  local m, c, t = s.cache.menu, s.colors, s.t
  local rows = matches(m)
  local sessions = m.rows[1] and m.rows[1].subtitle
  local w = math.min(s.width - 2, sessions and 76 or 72)
  local step = m.save and 3 or (sessions and s.height >= 14 and 2 or 1)
  local roomy = sessions and s.height >= 20
  local h = math.min(s.height, math.max(10, #rows * step + (roomy and 10 or 7)))
  local x, y = math.floor((s.width - w) / 2) + 1, math.floor((s.height - h) / 2) + 1
  s:modal(x, y, w, h)
  s:fill(x, y, w, roomy and 3 or 2, c.tint)
  s:write(x + 2, y + 1, m.title, c.accent, c.tint, true, w - 12)
  s:button(x + w - 9, y + 1, 8, 1, "Esc ×", c.body, c.tint, "esc")
  local top = y + (roomy and 4 or 3)
  if not m.save then
    s:fill(x + 2, top, w - 4, 1, c.input)
    s:write(x + 3, top, "/", c.accent, c.input, true)
    if m.query.text == "" then
      s:write(x + 5, top, t.menuSearch, c.muted, c.input, false, w - 6)
    else
      s:field(x + 5, top, w - 6, m.query, c.input)
    end
    top = top + (roomy and 2 or 1)
  end
  local available = math.max(1, math.floor((y + h - top - (roomy and 3 or 2)) / step))
  local first = math.max(1, m.index - available + 1)
  if #rows == 0 then s:write(x + 3, top, t.empty, c.muted, c.paper) end
  for i = first, math.min(#rows, first + available - 1) do
    local row, at = rows[i], top + (i - first) * step
    local active = m.index == i
    local bg = active and c.tint or c.paper
    local label = row.label
    if row.toggle then label = (row.checked and "✓ " or "○ ") .. label end
    s:fill(x + 2, at, w - 4, 1, bg)
    if row.subtitle then
      if step > 1 then
        s:fill(x + 2, at + 1, w - 4, 1, bg)
        s:write(x + 4, at + 1, row.subtitle, c.muted, bg, false, w - 7)
      end
      local side = (step == 1 and row.provider or row.role) or ""
      local sideW = rex.text.width(side)
      s:write(x + 4, at, label, active and c.accent or c.ink, bg, true, w - 8 - sideW)
      s:write(x + w - 3 - sideW, at, side, c.active, bg, true)
    else
      s:write(x + 3, at, label, active and c.accent or c.ink, bg, active, w - 6)
    end
    if m.save then
      s:fill(x + 2, at + 1, w - 4, 1, c.input)
      if active then s:field(x + 3, at + 1, w - 6, row.input, c.input)
      else s:write(x + 3, at + 1, row.input.text, c.body, c.input, false, w - 6) end
    end
    s:hit(x + 2, at, w - 4, step, "menuRow", i)
  end
  local bottom = y + h - (roomy and 2 or 1)
  if m.error then
    s:write(x + 2, bottom - 1, i18n.error(t, m.error), c.danger, c.paper, true, w - 4)
  end
  local label = m.save and t.save or t.choose
  s:write(x + 2, bottom, "↑↓  " .. math.min(m.index, #rows) .. " / " .. #rows, c.muted, c.paper)
  s:button(x + w - 17, bottom, 15, 1, label, c.onButton, c.button, "enter")
end

return menu

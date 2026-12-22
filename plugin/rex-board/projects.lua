local projects = {}

local function filter(cache)
  local picker = cache.picker
  local query = picker.field.text:lower()
  picker.visible = {}
  for _, row in ipairs(picker.items) do
    if query == "" or (row.project and row.project:lower():find(query, 1, true)) then
      table.insert(picker.visible, row)
    end
  end
  picker.index = 1
end

function projects.resetSearch(cache)
  cache.picker.field = rex.tui.field {}
  filter(cache)
end

function projects.search(cache, event, paste)
  local field = cache.picker.field
  if paste then field:insert((paste:gsub("%c", " ")))
  else field:key(event) end
  filter(cache)
end

function projects.move(cache, delta)
  local picker = cache.picker
  local count = #picker.visible
  if count > 0 then picker.index = (picker.index - 1 + delta) % count + 1 end
end

-- nil means all projects. An empty string selects only ungrouped items.
function projects.label(t, project)
  if project == nil then return t.allProjects end
  if project == "" then return t.ungrouped end
  return project
end

function projects.matches(item, project)
  return project == nil or (item.project or "") == project
end

-- Snapshot the options when the picker opens. A refresh must not change
-- which project Enter will select while the user is navigating the list.
function projects.open(block)
  local cache, current = block.cache, block.state.project
  local names, counts = {}, {}
  local function add(name)
    name = name or ""
    if counts[name] == nil then table.insert(names, name) end
    counts[name] = (counts[name] or 0) + 1
  end
  local total = #cache.allDrafts
  for _, card in ipairs(cache.cards) do
    if not card.task.archived and (card.task.board_id or "default") == (block.state.board_id or "default") then
      add(card.task.project)
      total = total + 1
    end
  end
  for _, draft in ipairs(cache.allDrafts) do add(draft.project) end
  local choices = { { count = total }, { project = "", count = counts[""] or 0 } }
  if current and current ~= "" and not counts[current] then table.insert(names, current) end
  table.sort(names)
  for _, name in ipairs(names) do
    if name ~= "" then
      table.insert(choices, { project = name, count = counts[name] or 0 })
    end
  end
  cache.picker = { items = choices }
  projects.resetSearch(cache)
  for index, option in ipairs(choices) do
    if option.project == current then cache.picker.index = index end
  end
  cache.mode = "projects"
end

function projects.trigger(s, x, y, w)
  local c, current = s.colors, s.state.project
  local open = s.cache.mode == "projects"
  local name = projects.label(s.t, current)
  if rex.text.width(name) + 6 > w then
    if current == nil then name = s.t.allShort
    elseif current == "" then name = s.t.ungroupedShort end
  end
  local clear = current ~= nil and not open
  local suffix = clear and w >= 14 and 6 or 3
  local size = math.min(32, w, rex.text.width(name) + 3 + suffix)
  local bg = (current ~= nil or open) and c.tint or c.input
  s:fill(x, y, size, 1, bg)
  s:hit(x, y, size, 1, "p")
  s:write(x + 1, y, "P", c.accent, bg, true)
  s:write(x + 3, y, name, c.ink, bg, true, size - 3 - suffix)
  if not clear or suffix == 6 then
    s:write(x + size - suffix + 1, y, open and "▴" or "▾", c.body, bg)
  end
  if clear then s:button(x + size - 3, y, 3, 1, "×", c.accent, bg, "clearProject") end
  return size
end

-- Overlay the board and intercept clicks until the picker closes.
function projects.draw(s, anchor, top)
  local picker, c = s.cache.picker, s.colors
  local w = math.min(s.width - 2, 42)
  local x = math.min(anchor, s.width - w)
  local limit = math.min(9, s.height - top - 4)
  local rows = math.min(limit, math.max(1, #picker.visible))
  local h = rows + 4
  local first = math.max(1, math.min(picker.index - math.floor(rows / 2), #picker.visible - rows + 1))
  s:hit(1, 1, s.width, s.height, "esc")
  s:hit(x, top, w, h, "menu")
  s:fill(x + 1, top + 1, w, h, c.shadow)
  s:fill(x, top, w, h, c.paper)
  s:fill(x + 1, top + 1, w - 2, 1, c.input)
  s:write(x + 2, top + 1, "/", c.accent, c.input, true)
  if picker.field.text == "" then
    s:write(x + 4, top + 1, s.t.filterProject, c.muted, c.input)
  else
    s:field(x + 4, top + 1, w - 9, picker.field, c.input)
    s:button(x + w - 4, top + 1, 3, 1, "×", c.accent, c.input, "clearProjectQuery")
  end
  if #picker.visible == 0 then
    s:center(x, top + 3, w, s.t.noProjects, c.muted, c.paper)
    return
  end
  for i = first, first + rows - 1 do
    local row = picker.visible[i]
    local y = top + 3 + i - first
    local active = picker.index == i
    local bg = active and c.tint or c.paper
    local count = tostring(row.count)
    local right = x + w - 3 - rex.text.width(count)
    s:fill(x + 1, y, w - 2, 1, bg)
    s:hit(x + 1, y, w - 2, 1, "chooseProject", i)
    if row.project == s.state.project then s:write(x + 2, y, "✓", c.accent, bg, true) end
    s:write(x + 5, y, projects.label(s.t, row.project), active and c.accent or c.ink, bg, active, right - x - 6)
    s:write(right, y, count, c.muted, bg)
  end
  if #picker.visible > rows then
    local offset = math.floor((first - 1) * (rows - 1) / (#picker.visible - rows))
    s:fill(x + w - 1, top + 3 + offset, 1, 1, c.accent)
  end
end

return projects

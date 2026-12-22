local projects = {}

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
  for _, card in ipairs(cache.cards) do add(card.task.project) end
  for _, draft in ipairs(cache.allDrafts) do add(draft.project) end
  local total = #cache.cards + #cache.allDrafts
  local choices = { { count = total }, { project = "", count = counts[""] or 0 } }
  if current and current ~= "" and not counts[current] then table.insert(names, current) end
  table.sort(names)
  for _, name in ipairs(names) do
    if name ~= "" then
      table.insert(choices, { project = name, count = counts[name] or 0 })
    end
  end
  cache.choices = choices
  cache.choice = 1
  for index, option in ipairs(choices) do
    if option.project == current then cache.choice = index end
  end
  cache.mode = "projects"
end

function projects.draw(s, panel)
  local cache, c = s.cache, s.colors
  local w = math.min(s.width - 2, 60)
  local h = math.min(s.height - 2, math.max(10, #cache.choices + 7))
  local x, top, bottom = panel(s, w, h, s.t.filterProject)
  local visible = bottom - top
  local first = math.max(1, math.min(cache.choice - math.floor(visible / 2), #cache.choices - visible + 1))
  for i = first, math.min(#cache.choices, first + visible - 1) do
    local row = cache.choices[i]
    local y = top + i - first
    local active = cache.choice == i
    local bg = active and c.tint or c.paper
    local count = tostring(row.count)
    local right = x + w - 5 - rex.text.width(count)
    s:fill(x, y, w - 4, 1, bg)
    s:hit(x, y, w - 4, 1, "chooseProject", i)
    if row.project == s.state.project then s:write(x + 1, y, "✓", c.accent, bg, true) end
    s:write(x + 4, y, projects.label(s.t, row.project), active and c.accent or c.body, bg, active, right - x - 5)
    s:write(right, y, count, c.muted, bg)
  end
  s:write(x, bottom, "↑ ↓  " .. cache.choice .. " / " .. #cache.choices, c.muted, c.paper)
  s:button(x + w - 18, bottom, 14, 1, "Enter " .. s.t.apply, c.onButton, c.button, "enter")
end

return projects

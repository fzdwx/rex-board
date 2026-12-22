local model = require("rex-board.model")
local width = rex.text.width
local shortNames = { "todo", "activeShort", "reviewShort", "blocked", "done", "backlog", "cancelled" }
local emptyLabels = { "emptyTodo", "emptyActive", "emptyReview", "emptyBlocked", "emptyDone", "emptyBacklog", "emptyCancelled" }
local icons = { "○", "◐", "◇", "!", "✓", "◌", "×" }

local function laneColors(c, lane)
  if lane == 2 then return c.active, c.activeTint end
  if lane == 3 then return c.review, c.reviewTint end
  if lane == 4 then return c.danger, c.dangerTint end
  if lane == 5 then return c.success, c.successTint end
  if lane >= 6 then return c.muted, c.input end
  return c.accent, c.tint
end

local function laneKind(s, lane)
  local column = s.cache.columns[lane]
  local state = model.workflow[column.id]
  return state and state.lane or 1
end

local function laneHeader(s, x, y, w, h, lane, compact)
  local c, cache = s.colors, s.cache
  local active = s.state.lane == lane
  local count = #cache.lanes[lane]
  local kind = laneKind(s, lane)
  local fg, tint = laneColors(c, kind)
  local bg = active and cache.focused ~= false and tint or c.lane
  local row = y + math.floor(h / 2)
  s:fill(x, y, w, h, bg)
  s:hit(x, y, w, h, "lane", lane)
  local column = cache.columns[lane]
  local name = model.columnName(s.t, column)
  if compact then
    if width(name) + 2 > w and (column.name or "") == "" then name = s.t[shortNames[kind]] end
    name = rex.text.truncate(name, w, "…")
    local title = name .. " " .. count
    if width(title) > w then title = name end
    s:center(x, row, w, title, active and fg or c.body, bg, true)
    return
  end

  name = rex.text.truncate(name, w - 14, "…")
  s:write(x + 2, row, icons[kind], fg, bg, true)
  s:write(x + 5, row, name, active and fg or c.ink, bg, true)
  local countLabel = " " .. count .. " "
  s:write(x + 7 + width(name), row, countLabel, fg, active and c.paper or tint, true)
  s:button(x + w - 4, row, 3, 1, "+", fg, bg, "newInLane", lane)
  if active and count > cache.pageSize then
    local position = cache.row .. " / " .. count
    local offset = w - 5 - width(position)
    if offset > 7 + width(name) + width(countLabel) then
      s:write(x + offset, row, position, c.muted, bg)
    end
  end
end

local function emptyLane(s, x, y, w, h, lane)
  local c, cache = s.colors, s.cache
  local kind = laneKind(s, lane)
  local fg, tint = laneColors(c, kind)
  local label = model.workflow[cache.columns[lane].id] and s.t[emptyLabels[kind]] or s.t.empty
  if cache.query ~= "" then label = s.t.noMatches end
  if not cache.synced then label = cache.error and s.t.reconnecting or s.t.loading end
  if h >= 7 then
    local top = y + math.min(3, math.floor((h - 6) / 2))
    local center = x + math.floor((w - 5) / 2)
    s:fill(center, top, 5, 3, tint)
    s:center(center, top + 1, 5, icons[kind], fg, tint, true)
    y = top + 4
  end
  s:center(x, y, w, label, c.muted, c.lane)
  if (kind == 1 or kind == 6) and cache.query == "" and cache.synced and h >= 10 then
    s:button(x + math.floor((w - 14) / 2), y + 2, 14, 1, "＋ " .. s.t.newTask, c.accent, c.lane, "newInLane", lane)
  end
end

local function cardFooter(s, card, x, y, w, location)
  local c, run = s.colors, card.runs[1]
  if card.latestSession and (not run or (run.status ~= "running" and run.status ~= "queued")) then
    local runtime = s.cache.runtimes[card.latestSession.runtime_id]
    local label = model.providerName(runtime) or "Agent"
    local color, tint = laneColors(c, card.status.lane)
    local badge = " " .. label .. " "
    s:write(x, y, badge, color, tint, true, w)
    local space = w - width(badge) - 1
    local jump = s.t.open .. " ↗"
    if card.latestSession.block_id and #(card.task.links or {}) == 1 and space >= width(jump) + 2 then
      local size = width(jump) + 2
      s:button(x + w - size, y, size, 1, jump, c.accent, c.tint, "cardSession", location)
    elseif space >= 6 then
      local ref = card.latestSession.provider_session_id
      if width(ref) > math.min(space, 14) then
        if not s.state.project and (card.task.project or "") ~= "" then ref = card.stamp:sub(-5)
        else ref = rex.text.truncate(ref, math.min(space, 12), "…") end
      end
      s:write(x + w - width(ref), y, ref, c.muted, c.paper, false, space)
    end
    return
  end
  if not run then
    s:write(x, y, s.t.noAgent, c.muted, c.paper)
    return
  end

  local provider, runtime, session = model.source(s.cache, run)
  local label = provider or runtime
  local color, tint = laneColors(c, card.status.lane)
  if run.status == "failed" then color, tint = c.danger, c.dangerTint end
  if run.status == "canceled" then color, tint = c.body, c.input end
  local badge = " " .. s.t[model.status(run).key] .. " "
  s:write(x, y, badge, color, tint, true)
  local space = w - width(badge) - 2
  if session ~= "" and space >= width(label) + 8 then
    label = label .. " · " .. rex.text.truncate(session, 12, "…")
  elseif runtime ~= "" and runtime ~= label and space >= width(label) + 6 then
    label = label .. " · " .. runtime
  end
  s:write(x + width(badge) + 2, y, label, c.body, c.paper, false, space)
end

local function badges(s, card, x, y, w, available)
  local c, t = s.colors, s.t
  local count, used = 0, w
  local function badge(label, fg, bg, target)
    local size = math.min(width(label) + 2, w)
    if size + used > w then
      if count >= available then return end
      count, used = count + 1, 0
    end
    local row, left = y + count - 1, x + used
    s:fill(left, row, size, 1, bg)
    s:write(left + 1, row, label, fg, bg, true, size - 2)
    if target then s:hit(left, row, size, 1, "navigate", target.task.id) end
    used = used + size + 1
    return used - 1
  end
  local function dependency(cards, label, fg, bg)
    if not cards[1] then return end
    local suffix = #cards > 1 and " +" .. (#cards - 1) or ""
    badge(label .. " " .. cards[1].ref .. suffix, fg, bg, cards[1])
  end
  dependency(card.waiting, t.waiting, c.danger, c.dangerTint)
  if #card.children > 0 and count < available then
    local size = badge(t.subtasks .. " " .. card.completed .. "/" .. #card.children, c.accent, c.tint)
    used = w
    local length = math.min(18, w - size - 1)
    local n = math.min(#card.children, math.floor((length + 1) / 2))
    for i = 1, n do
      local offset = math.floor((i - 1) * (length + 1) / n)
      local span = math.floor(i * (length + 1) / n) - offset - 1
      local child = card.children[i]
      local color = laneColors(c, child.status.lane)
      if #child.waiting > 0 then color = c.danger end
      s:write(x + size + 1 + offset, y + count - 1, string.rep("━", span), color, c.paper, true)
    end
  end
  dependency(card.blocks, t.blocking, c.review, c.reviewTint)
  if card.parent then badge(t.parentTask .. " " .. card.parent.ref, c.active, c.activeTint, card.parent) end
  return count
end

local function taskCard(s, x, y, w, h, lane, row)
  local cache, c = s.cache, s.colors
  local card = cache.lanes[lane][row]
  local active = cache.selected == card
  local color = laneColors(c, laneKind(s, lane))
  local pad = w >= 38 and 3 or 2
  local left, inner = x + pad, w - pad * 2
  local location = {lane = lane, row = row, id = card.task.id}
  s:hit(x, y, w, h, "card", location)
  s:fill(x, y, w, h, c.paper)
  if active or #card.waiting > 0 then
    s:fill(x, y, 1, h, #card.waiting > 0 and c.danger or color)
  end

  local line = y + (h >= 6 and 1 or 0)
  if h >= 6 then
    s:write(left, line, card.ref, active and color or c.muted, c.paper, true)
    local priority = card.task.priority or ""
    local metaWidth = width(card.ref)
    if priority ~= "" then
      s:write(left + metaWidth + 1, line, priority, c.danger, c.paper, true)
      metaWidth = metaWidth + 1 + width(priority)
    end
    if s.state.project == nil and card.task.project and card.task.project ~= "" then
      local name = rex.text.truncate(card.task.project, inner - metaWidth - 4, "…")
      s:button(left + inner - width(name) - 2, line, width(name) + 2, 1, name, c.accent, c.tint, "filterProject", card.task.project)
    else
      local stamp = card.stamp
      if inner - metaWidth < 13 then stamp = stamp:sub(-5) end
      s:write(left + inner - width(stamp), line, stamp, c.muted, c.paper)
    end
    line = line + (h >= 9 and 2 or 1)
  end

  local last = y + h - (h >= 6 and 2 or 1)
  local hasEdges = #card.waiting > 0 or #card.blocks > 0 or card.parent or #card.children > 0
  local title = card.title
  if h >= 8 and not hasEdges and width(title) > inner then
    local lines = rex.text.wrap(title, inner)
    s:write(left, line, lines[1], c.ink, c.paper, true, inner)
    title = table.concat(lines, " ", 2)
    line = line + 1
  end
  s:write(left, line, title, c.ink, c.paper, true, inner)
  if hasEdges then
    line = line + badges(s, card, left, line + 1, inner, last - line - 1)
  end
  local body = card.description
  if card.preview then
    body = s.t[card.previewKey] .. " · " .. card.preview
    if hasEdges and width(body) > inner then body = card.preview end
  end
  if line + 1 < last and body ~= "" then
    if line + 2 < last and width(body) <= inner then line = line + 1 end
    if h >= 9 and inner >= 23 and width(body) > inner + 5 and line + 2 < last then
      local lines = rex.text.wrap(body, inner)
      -- Word wrapping can leave just the label above a long CJK sentence.
      local first = lines[1]
      if card.preview and width(first) <= width(s.t[card.previewKey]) + 2 then
        first = rex.text.truncate(body, inner, "")
        body = body:sub(#first + 1)
      else
        body = table.concat(lines, " ", 2)
      end
      s:write(left, line + 1, first, c.body, c.paper, false, inner)
      line = line + 1
    end
    s:write(left, line + 1, body, c.body, c.paper, false, inner)
  end
  if h >= 2 then cardFooter(s, card, left, last, inner, location) end
end

local function laneBody(s, x, y, w, h, lane, cardHeight)
  local cache, c = s.cache, s.colors
  local count = #cache.lanes[lane]
  s:fill(x, y, w, h, c.lane)
  if count == 0 then
    emptyLane(s, x, y, w, h, lane)
    return
  end

  local first = cache.first[lane]
  if lane == s.state.lane then
    first = math.min(first, cache.row)
    first = math.max(first, cache.row - cache.pageSize + 1)
  end
  first = math.max(1, math.min(first, count - cache.pageSize + 1))
  cache.first[lane] = first
  local last = math.min(count, first + cache.pageSize - 1)
  local pad = w >= 34 and 2 or 1
  for row = first, last do
    taskCard(s, x + pad, y, w - 2 * pad, cardHeight, lane, row)
    y = y + cardHeight + 1
  end
end

return function(s, x, y, w, h)
  local compact = w < 72
  local gap = w >= 126 and 3 or 1
  local headerH = h >= 10 and 3 or 1
  local padding = h >= 12 and 1 or 0
  local available = h - headerH - padding
  local list = s.cache.lanes
  local maxCount = 1
  for _, cards in ipairs(list) do maxCount = math.max(maxCount, #cards) end
  local minHeight = available >= 17 and 8 or 6
  local rows = math.max(1, math.floor((available + 1) / (minHeight + 1)))
  s.cache.pageSize = math.min(rows, maxCount)
  local cardH = math.min(9, math.floor((available + 1) / s.cache.pageSize) - 1)
  local bodyH = math.min(available, maxCount * (cardH + 1))
  local bodyY = y + headerH + padding
  s.cache.regions = {}
  if compact then gap = 0 end
  local visible = math.min(#list, math.floor(w / (compact and 8 or 26)))
  local first = math.max(1, math.min(s.state.lane - math.floor(visible / 2), #list - visible + 1))
  for lane = first, first + visible - 1 do
    local start = math.floor((w + gap) * (lane - first) / visible)
    local finish = math.floor((w + gap) * (lane - first + 1) / visible) - gap
    local laneX, laneW = x + start, finish - start
    laneHeader(s, laneX, y, laneW, headerH, lane, compact)
    if not compact and lane == first and first > 1 then
      s:button(laneX, y + math.floor(headerH / 2), 2, 1, "‹", s.colors.accent, s.colors.tint, "lane", first - 1)
    end
    if not compact and lane == first + visible - 1 and lane < #list then
      s:button(laneX + laneW - 1, y + math.floor(headerH / 2), 1, 1, "›", s.colors.accent, s.colors.tint, "lane", lane + 1)
    end
    if not compact then
      s:fill(laneX, y + headerH, laneW, padding, s.colors.lane)
      laneBody(s, laneX, bodyY, laneW, bodyH, lane, cardH)
      s.cache.regions[lane] = { x = laneX, width = laneW }
    end
  end
  if compact then
    s:fill(x, y + headerH, w, padding, s.colors.lane)
    laneBody(s, x, bodyY, w, bodyH, s.state.lane, cardH)
  end
end

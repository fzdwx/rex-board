local model = require("rex-board.model")
local width = rex.text.width
local shortNames = { "todo", "activeShort", "reviewShort", "blocked", "done", "backlog", "cancelled" }
local emptyLabels = { "emptyTodo", "emptyActive", "emptyReview", "emptyBlocked", "emptyDone", "emptyBacklog", "emptyCancelled" }
local icons = { "○", "◐", "◇", "!", "✓", "◌", "×" }

local function laneColor(c, lane)
  return ({c.accent, c.active, c.review, c.danger, c.success, c.muted, c.muted})[lane]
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
  local fg = laneColor(c, kind)
  local bg = active and cache.focused ~= false and c.tint or c.lane
  local row = y + math.floor(h / 2)
  s:fill(x, y, w, h, bg)
  s:hit(x, y, w, h, "lane", lane)
  local column = cache.columns[lane]
  local name = model.columnName(s.t, column)
  if compact then
    if (column.name or "") == "" then name = s.t[shortNames[kind]] end
    name = rex.text.truncate(name, w, "…")
    local title = name .. " " .. count
    if width(title) > w then title = name end
    s:center(x, row, w, title, active and fg or c.body, bg, true)
    return
  end

  local countLabel = tostring(count)
  if active and count > cache.pageSize then
    local position = cache.row .. " / " .. count
    if width(name) + width(position) + 10 <= w then countLabel = position end
  end
  name = rex.text.truncate(name, w - width(countLabel) - 10, "…")
  s:write(x + 2, row, icons[kind], fg, bg, true)
  s:write(x + 4, row, name, c.ink, bg, true)
  s:write(x + 6 + width(name), row, countLabel, active and c.accent or c.muted, bg)
  s:button(x + w - 4, row, 3, 1, "+", c.body, bg, "newInLane", lane)
end

local function emptyLane(s, x, y, w, lane)
  local c, cache = s.colors, s.cache
  local kind = laneKind(s, lane)
  local label = model.workflow[cache.columns[lane].id] and s.t[emptyLabels[kind]] or s.t.empty
  if cache.query ~= "" then label = s.t.noMatches end
  if not cache.synced then label = cache.error and s.t.reconnecting or s.t.loading end
  s:write(x + 2, y, label, c.muted, c.lane, false, w - 4)
end

local function cardMeta(s, card, x, y, w, bg, selected)
  local c = s.colors
  local ref = card.ref
  s:write(x, y, ref, selected and c.onButton or c.muted, selected and c.button or bg, selected)
  local left, right = x + width(ref) + 2, x + w
  local count = #(card.task.attachments or {})
  if count > 0 then
    local files = "📎 " .. count
    s:write(left, y, files, c.body, bg, false, right - left)
    left = left + width(files) + 2
  end
  local priority = card.task.priority or ""
  if priority ~= "" and left + width(priority) <= right then
    s:write(left, y, priority, c.danger, bg, true)
    left = left + width(priority) + 2
  end
  local project = card.task.project
  if not s.state.project and project and project ~= "" and right - left >= 3 then
    local name = rex.text.truncate(project, right - left, "…")
    local size = width(name)
    s:write(right - size, y, name, c.accent, bg)
    s:hit(right - size, y, size, 1, "filterProject", project)
  end
end

local function cardFooter(s, card, x, y, w, bg, location)
  local c, run = s.colors, card.runs[1]
  local session = card.latestSession
  local right = x + w
  local sessionRef
  if session and (not run or (run.status ~= "running" and run.status ~= "queued")) then
    local provider = model.providerName(s.cache.runtimes[session.runtime_id]) or "Agent"
    local jump = session.block_id and #(card.task.links or {}) == 1
    local suffix = jump and " ↗" or ""
    local label = rex.text.truncate(provider, math.floor(w / 2) - width(suffix), "…") .. suffix
    right = right - width(label)
    s:write(right, y, label, jump and c.accent or c.muted, bg)
    if jump then
      s:hit(right, y, width(label), 1, "cardSession", location)
    else
      sessionRef = session.provider_session_id
    end
  elseif run then
    local provider, runtime = model.source(s.cache, run)
    local status = model.status(run)
    local label = s.t[status.key]
    local name = provider or runtime
    if width(name) + width(label) + 2 <= math.floor(w / 2) then label = name .. "  " .. label end
    right = right - width(label)
    s:write(right, y, label, laneColor(c, status.lane), bg, true)
  elseif not card.parent then
    local label = s.t.noAgent
    if width(label) + 7 <= w then
      right = right - width(label)
      s:write(right, y, label, c.muted, bg)
    end
  end

  local space = right - x - 2
  if card.parent then
    local parent = s.t.parentTask .. " " .. card.parent.ref
    if width(parent) > space then parent = "↑ " .. card.parent.ref end
    s:write(x, y, parent, c.active, bg, false, space)
    s:hit(x, y, math.min(space, width(parent)), 1, "navigate", card.parent.task.id)
  elseif sessionRef then
    s:write(x, y, sessionRef, c.muted, bg, false, space)
  else
    local stamp = space >= width(card.stamp) and card.stamp or card.stamp:sub(-5)
    s:write(x, y, stamp, c.muted, bg, false, space)
  end
end

local function childProgress(s, card, x, y, w, bg)
  local c = s.colors
  local label = s.t.subtasks .. " " .. card.completed .. "/" .. #card.children
  s:write(x, y, label, c.body, bg, false, w)
  local start = width(label) + 2
  local length = w - start
  if length < 1 then return end
  local count = #card.children
  if count > length then
    -- A partial set of subtasks can give a misleading picture of completion.
    local done = math.floor(length * card.completed / count)
    s:write(x + start, y, string.rep("━", length), c.line, bg)
    s:write(x + start, y, string.rep("━", done), c.success, bg)
    return
  end
  local gap = length >= 2 * count - 1 and 1 or 0
  for i, child in ipairs(card.children) do
    local offset = math.floor((i - 1) * (length + gap) / count)
    local span = math.floor(i * (length + gap) / count) - offset - gap
    local color = #child.waiting > 0 and c.danger or laneColor(c, child.status.lane)
    s:write(x + start + offset, y, string.rep("━", span), color, bg)
  end
end

local function cardSummary(s, card, x, y, w, bottom, bg)
  local c, used = s.colors, 0
  local function dependency(cards, label, color)
    if not cards[1] then return end
    local text = label .. " " .. cards[1].ref
    if #cards > 1 then text = text .. " +" .. (#cards - 1) end
    if used > 0 and used + width(text) > w then
      if y == bottom then return end
      used, y = 0, y + 1
    end
    s:write(x + used, y, text, color, bg, false, w - used)
    s:hit(x + used, y, math.min(width(text), w - used), 1, "navigate", cards[1].task.id)
    used = used + width(text) + 3
  end
  dependency(card.waiting, s.t.waiting, c.danger)
  dependency(card.blocks, s.t.blocking, c.review)
  if used > 0 then y = y + 1 end
  if y > bottom then return end
  if #card.children > 0 then
    childProgress(s, card, x, y, w, bg)
  elseif card.preview and (used == 0 or not card.parent) then
    local text = s.t[card.previewKey] .. " · " .. card.preview
    if used > 0 and width(text) > w then text = card.preview end
    s:write(x, y, text, c.muted, bg, false, w)
  elseif used == 0 and card.description ~= "" and card.description ~= card.title then
    s:write(x, y, card.description, c.muted, bg, false, w)
  end
end

-- Rex wraps at spaces first, which can leave a short Latin prefix alone above a CJK title.
local function splitTitle(title, w)
  -- Balance short continuations instead of leaving a single character on line two.
  local size = width(title)
  local limit = size - w < 8 and math.ceil(size / 2) or w
  local first = rex.text.truncate(title, limit, "")
  local rest = title:sub(#first + 1)
  -- Keep a closing CJK punctuation mark with the character before it.
  local mark = rest:sub(1, 3)
  if #mark == 3 and ("，。、：；！？）》】」』”"):find(mark, 1, true) then
    if width(first) + width(mark) <= w then
      first = first .. mark
    else
      first = rex.text.truncate(first, width(first) - 1, "")
    end
  elseif first:match("%w$") and rest:match("^%w") then
    local prefix = first:match("^(.* )%w+$")
    if prefix and width(prefix) >= w / 2 then first = prefix end
  end
  return first, (title:sub(#first + 1):gsub("^ +", ""))
end

local function taskCard(s, x, y, w, h, lane, row)
  local cache, c = s.cache, s.colors
  local card = cache.lanes[lane][row]
  local selected = cache.selected == card
  local bg = selected and c.tint or c.paper
  local left, inner = x + 2, w - 4
  local location = {lane = lane, row = row, id = card.task.id}
  s:hit(x, y, w, h, "card", location)
  s:fill(x, y, w, h, bg)
  local line = y
  local last = y + h - 1
  local title = card.title
  if h >= 6 then
    cardMeta(s, card, left, y + 1, inner, bg, selected)
    line, last = y + (h >= 10 and 3 or 2), last - 1
  elseif #(card.task.attachments or {}) > 0 then
    title = "📎 " .. #card.task.attachments .. " " .. title
  end
  if line + 2 < last and width(title) > inner then
    local first
    first, title = splitTitle(title, inner)
    s:write(left, line, first, c.ink, bg, true)
    line = line + 1
  end
  s:write(left, line, title, c.ink, bg, true, inner)
  if line + 1 < last then
    local summary = math.max(line + 1, last - 2)
    cardSummary(s, card, left, summary, inner, last - 1, bg)
  end
  if h >= 2 then cardFooter(s, card, left, last, inner, bg, location) end
end

local function laneBody(s, x, y, w, h, lane, cardHeight)
  local cache, c = s.cache, s.colors
  local count = #cache.lanes[lane]
  if count == 0 then
    s:fill(x, y, w, math.min(2, h), c.lane)
    emptyLane(s, x, y, w, lane)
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
  s:fill(x, y, w, math.min(h, (last - first + 1) * (cardHeight + 1)), c.lane)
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
  local cardH = math.min(10, math.floor((available + 1) / s.cache.pageSize) - 1)
  local bodyH = math.min(available, maxCount * (cardH + 1))
  local bodyY = y + headerH + padding
  s.cache.regions = {}
  if compact then gap = 0 end
  local visible = math.min(#list, math.floor(w / (compact and 9 or 26)))
  local first = math.max(1, math.min(s.state.lane - math.floor(visible / 2), #list - visible + 1))
  -- Share spare width from empty lanes only when the entire workflow fits.
  local total = w - (visible - 1) * gap
  local normal = total / visible
  local empty = normal
  if not compact and visible == #list then
    local used = 0
    for _, cards in ipairs(list) do
      if #cards > 0 then used = used + 1 end
    end
    if used > 0 and used < visible then
      empty = math.min(normal, math.max(22, (total - used * 48) / (visible - used)))
      normal = (total - (visible - used) * empty) / used
    end
  end
  local offset = 0
  for lane = first, first + visible - 1 do
    local start = math.floor(offset + 0.5)
    offset = offset + (#list[lane] == 0 and empty or normal)
    local laneX = x + start + gap * (lane - first)
    local laneW = math.floor(offset + 0.5) - start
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

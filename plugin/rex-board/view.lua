local model = require("rex-board.model")
local screen = require("rex-board.screen")
local panels = require("rex-board.panels")

local width = rex.text.width
local names = { "待办", "进行中", "待验收", "已完成" }
local icons = { "○", "◐", "◇", "✓" }

local function laneColors(c, lane)
  if lane == 2 then return c.active, c.activeTint end
  if lane == 4 then return c.success, c.successTint end
  return c.accent, c.tint
end

local function header(s, x, w, height)
  local c, cache = s.colors, s.cache
  local y = math.floor(height / 2) + 1
  local h = height == 5 and 3 or 1
  local top = y - math.floor(h / 2)
  s:fill(1, 1, s.width, height, c.paper)

  if w >= 52 then
    s:fill(x, top, 7, h, c.button)
    s:write(x + 1, y, "▅ ▇ ▃", c.onButton, c.button, true)
    s:write(x + 9, y, "Rex Board", c.ink, c.paper, true)
  else
    s:write(x, y, "Rex Board", c.ink, c.paper, true)
  end

  local editing = cache.mode == "search"
  local filtered = cache.query ~= ""
  local add = w >= 66 and "＋ 新建任务  N" or "＋ 新建"
  local addW = width(add) + (w >= 66 and 4 or 2)
  local addX = x + w - addW
  s:button(addX, top, addW, h, add, c.onButton, c.button, "n")

  local searchW = math.min(38, math.floor(w * 0.33))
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
    local label = searchW >= 14 and "搜索任务" or "搜索"
    s:write(searchX + 3, y, label, c.muted, bg, false, searchW - 3)
  end

  if searchX - x >= 48 and cache.synced then
    local done, total = #cache.lanes[4], cache.count
    local bar = math.max(0, math.floor(12 * done / math.max(total, 1)))
    s:write(x + 21, y, string.rep("━", 12), c.line, c.paper)
    s:write(x + 21, y, string.rep("━", bar), c.success, c.paper)
    local progress = string.format("%d / %d 完成", done, total)
    s:write(x + 35, y, progress, c.body, c.paper, false, searchX - x - 36)
  end
end

local function footer(s, x, w, h)
  local cache, c = s.cache, s.colors
  local y = s.height - math.floor(h / 2)
  s:fill(1, s.height - h + 1, s.width, h, c.paper)
  local status = cache.synced and ("已同步 " .. cache.synced) or "正在同步"
  if cache.error then status = cache.error .. (cache.synced and " · 显示上次数据" or "") end
  if cache.notice then status = cache.notice end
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
    { "← →", "切列" }, { "↑ ↓", "选任务" }, { "Enter", "详情", "enter" },
    { "M", "建卡模式", "m" }, { "R", "刷新", "r" }, { "T", s.state.theme == "dark" and "浅色" or "深色", "t" },
  }
  if #cache.drafts > 0 then
    table.insert(hints, 1, { "D", "待确认 " .. #cache.drafts, "d" })
  elseif w < 58 then
    table.insert(hints, 1, table.remove(hints, 4))
  end
  if cache.mode == "search" then
    hints = { { "Enter", "筛选", "enter" }, { "Esc", "取消", "esc" } }
  elseif cache.query ~= "" then
    table.insert(hints, 1, { "Esc", "清除筛选", "esc" })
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

local function laneHeader(s, x, y, w, h, lane, compact)
  local c, cache = s.colors, s.cache
  local active = s.state.lane == lane
  local count = #cache.lanes[lane]
  local fg, tint = laneColors(c, lane)
  local bg = active and tint or c.lane
  local row = y + math.floor(h / 2)
  s:fill(x, y, w, h, bg)
  s:hit(x, y, w, h, "lane", lane)
  if compact then
    local title = names[lane] .. " " .. count
    if width(title) > w then title = names[lane] end
    s:center(x, row, w, title, active and fg or c.body, bg, true)
    return
  end

  s:write(x + 2, row, icons[lane], fg, bg, true)
  s:write(x + 5, row, names[lane], active and fg or c.ink, bg, true)
  local countLabel = " " .. count .. " "
  s:write(x + 7 + width(names[lane]), row, countLabel, fg, active and c.paper or tint, true)
  if active and count > cache.pageSize then
    local position = cache.row .. " / " .. count
    s:write(x + w - 2 - width(position), row, position, c.muted, bg)
  end
end

local function emptyLane(s, x, y, w, h, lane)
  local c, cache = s.colors, s.cache
  local fg, tint = laneColors(c, lane)
  local label = ({ "暂无待办任务", "暂无执行中的任务", "暂无待验收任务", "还没有已完成的任务" })[lane]
  if cache.query ~= "" then label = "没有匹配的任务" end
  if not cache.synced then label = cache.error and "等待重新连接" or "正在读取任务" end
  if h >= 7 then
    local top = y + math.min(3, math.floor((h - 6) / 2))
    local center = x + math.floor((w - 5) / 2)
    s:fill(center, top, 5, 3, tint)
    s:center(center, top + 1, 5, icons[lane], fg, tint, true)
    y = top + 4
  end
  s:center(x, y, w, label, c.muted, c.lane)
  if lane == 1 and cache.query == "" and cache.synced and h >= 10 then
    s:button(x + math.floor((w - 14) / 2), y + 2, 14, 1, "＋ 新建任务", c.accent, c.lane, "n")
  end
end

local function cardFooter(s, card, x, y, w)
  local c, run = s.colors, card.runs[1]
  if card.origin and not run then
    local runtime = s.cache.runtimes[card.origin.runtime_id]
    local label = runtime and runtime.provider or "Agent"
    local color = laneColors(c, card.status.lane)
    s:write(x, y, label .. " · " .. card.origin.provider_session_id, color, c.paper, false, w)
    return
  end
  if not run then
    s:write(x, y, "未分配 Agent", c.muted, c.paper)
    return
  end

  local provider, runtime, session = model.source(s.cache, run)
  local label = provider or runtime
  local color, tint = laneColors(c, card.status.lane)
  if run.status == "failed" then color, tint = c.danger, c.dangerTint end
  if run.status == "canceled" then color, tint = c.body, c.input end
  local badge = " " .. card.status.label .. " "
  s:write(x, y, badge, color, tint, true)
  local space = w - width(badge) - 2
  if session ~= "" and space >= width(label) + 8 then
    label = label .. " · " .. rex.text.truncate(session, 12, "…")
  elseif runtime ~= "" and runtime ~= label and space >= width(label) + 6 then
    label = label .. " · " .. runtime
  end
  s:write(x + width(badge) + 2, y, label, c.body, c.paper, false, space)
end

local function taskCard(s, x, y, w, h, lane, row)
  local cache, c = s.cache, s.colors
  local card = cache.lanes[lane][row]
  local active = cache.selected == card
  local color = laneColors(c, lane)
  local pad = w >= 38 and 3 or 2
  local left, inner = x + pad, w - pad * 2
  s:hit(x, y, w, h, "card", { lane = lane, row = row, id = card.task.id })
  s:fill(x, y, w, h, c.paper)
  if active then s:fill(x, y, 1, h, color) end

  local line = y + (h >= 6 and 1 or 0)
  if h >= 6 then
    s:write(left, line, card.ref, active and color or c.muted, c.paper, true)
    local stamp = card.created
    if inner < 22 then stamp = stamp:sub(1, 5) end
    s:write(left + inner - width(stamp), line, stamp, c.muted, c.paper)
    line = line + (h >= 9 and 2 or 1)
  end

  local last = y + h - (h >= 6 and 2 or 1)
  local title = card.title
  if h >= 8 and width(title) > inner then
    local lines = rex.text.wrap(title, inner)
    s:write(left, line, lines[1], c.ink, c.paper, true, inner)
    title = table.concat(lines, " ", 2)
    line = line + 1
  end
  s:write(left, line, title, c.ink, c.paper, true, inner)
  if line + 1 < last and card.description ~= "" then
    local body = card.description
    if line + 2 < last and width(body) <= inner then line = line + 1 end
    if h >= 9 and width(body) > inner and line + 2 < last then
      local lines = rex.text.wrap(body, inner)
      s:write(left, line + 1, lines[1], c.body, c.paper, false, inner)
      body, line = table.concat(lines, " ", 2), line + 1
    end
    s:write(left, line + 1, body, c.body, c.paper, false, inner)
  end
  if h >= 2 then cardFooter(s, card, left, last, inner) end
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

local function lanes(s, x, y, w, h)
  local compact = w < 112
  local gap = w >= 126 and 3 or 1
  local headerH = h >= 10 and 3 or 1
  local padding = h >= 12 and 1 or 0
  local available = h - headerH - padding
  local list = s.cache.lanes
  local maxCount = math.max(1, #list[1], #list[2], #list[3], #list[4])
  local minHeight = available >= 17 and 8 or 6
  local rows = math.max(1, math.floor((available + 1) / (minHeight + 1)))
  s.cache.pageSize = math.min(rows, maxCount)
  local cardH = math.min(9, math.floor((available + 1) / s.cache.pageSize) - 1)
  local bodyH = math.min(available, maxCount * (cardH + 1))
  local bodyY = y + headerH + padding
  s.cache.regions = {}
  if compact then gap = 0 end
  for lane = 1, #list do
    local start = math.floor((w + gap) * (lane - 1) / #list)
    local finish = math.floor((w + gap) * lane / #list) - gap
    local laneX, laneW = x + start, finish - start
    laneHeader(s, laneX, y, laneW, headerH, lane, compact)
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

return function(block, frame)
  local s = screen.new(frame, block)
  local c = s.colors
  if s.width < 34 or s.height < 10 then
    s:fill(1, 1, s.width, s.height, c.canvas)
    s:center(1, math.max(1, math.floor(s.height / 2)), s.width,
      "请放大窗口至 34 × 10", c.body, c.canvas)
    return
  end
  if s.cache.mode ~= "board" and s.cache.mode ~= "search" then
    panels.draw(s)
    return
  end
  s:fill(1, 1, s.width, s.height, c.canvas)
  local margin = s.width >= 120 and 5 or 1
  local w = math.min(186, s.width - margin * 2)
  local x = math.floor((s.width - w) / 2) + 1
  local head = s.height >= 32 and 5 or (s.height >= 16 and 3 or 1)
  local gap = s.height >= 32 and 2 or (s.height >= 16 and 1 or 0)
  local foot = s.height >= 28 and 3 or 1
  header(s, x, w, head)
  footer(s, x, w, foot)
  lanes(s, x, head + gap + 1, w, s.height - head - foot - gap * 2)
end

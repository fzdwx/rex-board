local model = require("rex-board.model")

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
  s:write(x + 2, row, title, c.accent, c.tint, true)
  s:button(x + w - 9, row, 8, 1, "Esc  ×", c.body, c.tint, "esc")
  return x + 2, row + (h >= 13 and 3 or 1), y + h - (h >= 13 and 2 or 1)
end

local function newTask(s)
  local cache, c = s.cache, s.colors
  local w, h = math.min(s.width - 2, 72), math.min(s.height - 2, 19)
  local x, y, bottom = panel(s, w, h, "新建任务")
  local inputW = w - 4
  local inputH = h >= 17 and 3 or 1
  local gap = h >= 14 and 1 or 0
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
  field("title", "标题", cache.title)
  field("description", "描述（可选）", cache.description)
  if cache.formError then
    s:write(x, bottom - 1, cache.formError, c.danger, c.paper, false, inputW)
  end
  local button = cache.saving and "正在创建…" or "Enter  创建"
  s:button(x + inputW - 14, bottom, 14, 1, button, c.onButton, c.button, "enter")
  s:write(x, bottom, "Tab 切换", c.muted, c.paper)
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

  text(card.title, c.ink, true)
  if card.description ~= "" then
    space()
    paragraph(card.task.description)
  end
  space()
  text("任务 ID   " .. card.task.id, c.muted)
  text("创建时间  " .. model.date(card.task.created_at), c.muted)
  space()
  if card.origin then
    local runtime = s.cache.runtimes[card.origin.runtime_id]
    text("来源  " .. (runtime and runtime.name or card.origin.runtime_id))
    text("Session   " .. card.origin.provider_session_id)
    space()
    text("任务进度", c.ink, true)
    for _, update in ipairs(card.updates) do
      local state = model.workflow[update.state]
      text(model.date(update.created_at, "%m/%d %H:%M") .. "  " .. state.label, c.accent)
      paragraph(update.message)
    end
    if #card.runs == 0 then return lines end
    space()
  end
  text("执行记录  " .. #card.runs, c.ink, true)
  if #card.runs == 0 then text("尚未分配 Agent", c.muted) end
  for i, run in ipairs(card.runs) do
    local status = model.status(run)
    local provider, runtime, session = model.source(s.cache, run)
    local colors = { failed = c.danger, canceled = c.muted, success = c.success }
    space()
    text(string.format("%02d  %s  ·  %s", #card.runs - i + 1,
      status.label, model.date(run.started_at or run.created_at)), colors[run.status] or c.active, true)
    local name = runtime
    if provider and not name:lower():find(provider:lower(), 1, true) then
      name = provider .. " · " .. name
    end
    text("Runtime   " .. name)
    if runtime ~= run.runtime_id then text("环境 ID   " .. model.line(run.runtime_id), c.muted) end
    if session ~= "" then text("Session   " .. session) end
    if run.session_id and run.session_id ~= "" and run.session_id ~= session then
      text("内部 ID   " .. model.line(run.session_id), c.muted)
    end
    text("Run ID    " .. run.id, c.muted)
    if run.prompt and run.prompt ~= "" then
      space()
      text("执行指令", c.ink, true)
      paragraph(run.prompt)
    end
    if run.error_text and run.error_text ~= "" then
      space()
      text("错误信息", c.danger, true)
      paragraph(run.error_text)
    end
    if run.result_text and run.result_text ~= "" then
      space()
      text("执行结果", c.ink, true)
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
  local x, y, bottom = panel(s, w, h, "任务详情 · " .. card.status.label)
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
    s:write(x, bottom, "↑ ↓ 滚动", c.muted, c.paper)
  end
  if cache.formError then
    s:write(x, bottom - 1, cache.formError, c.danger, c.paper, false, w - 4)
  end
  if card.status == model.workflow.review then
    s:button(x, bottom, 12, 1, "A 验收通过", c.onButton, c.button, "a")
  end
  if card.status == model.workflow.review and w < 36 then return end
  local label = cache.copied and "已复制" or "Y 复制任务 ID"
  s:button(x + w - 19, bottom, 15, 1, label, c.accent, c.tint, "y")
end

local function tracking(s)
  local cache, c = s.cache, s.colors
  local settings = cache.mode == "settings"
  local rows = cache[cache.mode]
  local w, h = math.min(s.width - 2, 82), math.min(s.height - 2, 22)
  local x, y, bottom = panel(s, w, h, settings and "建卡模式" or "待确认草稿")
  local selected = 1
  for i, row in ipairs(rows) do
    if (row.key or row.id) == cache.trackingID then selected = i end
  end
  local row = rows[selected]
  if not row then
    s:write(x, y, "暂无待确认草稿", c.body, c.paper)
    return
  end
  if settings then
    local labels = { auto = "自动", confirm = "先确认", manual = "手动", inherit = "继承" }
    local available = bottom - y - 2
    local first = math.max(1, selected - available + 1)
    for i = first, math.min(#rows, first + available - 1) do
      local entry = rows[i]
      local bg = i == selected and c.tint or c.paper
      s:fill(x, y, w - 4, 1, bg)
      s:write(x, y, entry.label, c.ink, bg, i == selected, w - 12)
      s:write(x + w - 10, y, labels[entry.mode], c.accent, bg, true)
      s:hit(x, y, w - 4, 1, "setting", entry.key)
      y = y + 1
    end
    s:write(x, bottom - 2, "↑↓ 选择 · 数字键立即保存", c.muted, c.paper, false, w - 4)
    local step = math.floor((w - 4) / 4)
    for i, item in ipairs({ "1自动", "2确认", "3手动", "0继承" }) do
      s:button(x + (i-1)*step, bottom, step - 1, 1, item, c.accent, c.tint, item:sub(1,1))
    end
  else
    s:write(x, y, "↑↓ " .. selected .. " / " .. #rows, c.muted, c.paper)
    local session = cache.sessions[row.session_id]
    if session then
      s:write(x + 12, y, session.provider_session_id, c.muted, c.paper, false, w - 16)
    end
    s:write(x, y + 1, model.line(row.title), c.ink, c.paper, true, w - 4)
    for i, line in ipairs(rex.text.wrap(model.line(row.description), w - 4)) do
      if y + i + 1 >= bottom - 1 then break end
      s:write(x, y + i + 1, line, c.body, c.paper)
    end
    s:button(x, bottom, 10, 1, "X 放弃", c.danger, c.dangerTint, "x")
    s:button(x + w - 18, bottom, 14, 1, "Enter 确认", c.onButton, c.button, "enter")
  end
  if cache.formError or cache.error then
    s:write(x, bottom - 1, cache.formError or cache.error, c.danger, c.paper, false, w - 4)
  end
end

function panels.draw(s)
  if s.cache.mode == "new" then newTask(s)
  elseif s.cache.mode == "detail" then detail(s)
  else tracking(s) end
end

return panels

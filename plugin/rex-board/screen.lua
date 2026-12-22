local i18n = require("rex-board.i18n")
local screen = {}
screen.__index = screen

local palettes = {
  light = {
    canvas = "#f6f7fb", paper = "#ffffff", lane = "#edf0f6", input = "#f1f3f8",
    ink = "#20263b", body = "#48536b", muted = "#657089", line = "#d6dce9",
    accent = "#554ad8", button = "#574bd7", onButton = "#ffffff", tint = "#e6e4ff",
    danger = "#b33247", dangerTint = "#ffe5ea",
    active = "#985300", activeTint = "#ffebcb",
    success = "#067659", successTint = "#d6f3e8",
    shadow = "#e1e5ef", overlay = "#e3e7ef",
  },
  dark = {
    canvas = "#151720", paper = "#262a39", lane = "#1d202d", input = "#191c29",
    ink = "#f2f3fb", body = "#c7cde0", muted = "#a2acc6", line = "#41485d",
    accent = "#b0a7ff", button = "#6757e4", onButton = "#ffffff", tint = "#38335f",
    danger = "#ffa0ac", dangerTint = "#532936",
    active = "#ffca80", activeTint = "#493623",
    success = "#75e2bc", successTint = "#153f36",
    shadow = "#10121a", overlay = "#10121a",
  },
}

local styles = {}
local function style(fg, bg, bold)
  local key = fg .. bg .. tostring(bold)
  if not styles[key] then
    styles[key] = rex.tui.style { fg = fg, bg = bg, bold = bold or false }
  end
  return styles[key]
end

function screen.new(frame, block)
  local hits = {}
  block.cache.hits = hits
  return setmetatable({
    t = i18n.messages(block.state.locale),
    frame = frame, width = frame.width, height = frame.height, hits = hits,
    colors = palettes[block.state.theme], cache = block.cache, state = block.state,
  }, screen)
end

-- Rex frames and input events use 1-based terminal cells.
function screen:region(x, y, w, h)
  local _, right = self.frame:cut_left(x - 1)
  local _, bottom = right:cut_top(y - 1)
  local columns = bottom:cut_left(w)
  local box = columns:cut_top(h)
  return box
end

function screen:fill(x, y, w, h, bg)
  w, h = math.min(w, self.width - x + 1), math.min(h, self.height - y + 1)
  if x < 1 or y < 1 or w < 1 or h < 1 then return end
  self:region(x, y, w, h):fill(style(self.colors.ink, bg))
end

function screen:write(x, y, text, fg, bg, bold, limit)
  if x < 1 or y < 1 or x > self.width or y > self.height then return end
  if limit then text = rex.text.truncate(text, math.max(0, limit), "…") end
  self.frame:print(x, y, style(fg, bg, bold)(text))
end

function screen:center(x, y, width, text, fg, bg, bold)
  local offset = math.max(0, math.floor((width - rex.text.width(text)) / 2))
  self:write(x + offset, y, text, fg, bg, bold, width)
end

function screen:field(x, y, width, input, bg)
  local row = self:region(x, y, width, 1)
  row:field(input)
  row:apply(style(self.colors.ink, bg))
end

function screen:hit(x, y, width, height, action, value)
  table.insert(self.hits, {
    x = x, y = y, width = width, height = height, action = action, value = value,
  })
end

function screen:button(x, y, w, h, text, fg, bg, action)
  self:fill(x, y, w, h, bg)
  self:center(x, y + math.floor(h / 2), w, text, fg, bg, true)
  self:hit(x, y, w, h, action)
end

return screen

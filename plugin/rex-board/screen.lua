local i18n = require("rex-board.i18n")
local screen = {}
screen.__index = screen

-- Rex ramps from background (232) toward foreground (255) in both schemes.
-- Keep light surfaces near the background. Rex resolves cached styles on draw.
local surfaces = {
  lane = { light = 232, dark = 234 },
  input = { light = 233, dark = 235 },
  tint = { light = 234, dark = 237 },
  selection = { light = 236, dark = 239 },
  shadow = { light = 238, dark = 240 },
}

local colors = {
  canvas = "default", paper = "default", lane = "lane", input = "input",
  ink = "default", body = "default", muted = "muted", line = "bright_black",
  accent = "blue", button = "button", onButton = "default", tint = "tint",
  danger = "red", dangerTint = "tint",
  active = "cyan", activeTint = "selection",
  review = "yellow", reviewTint = "tint",
  success = "green", successTint = "tint",
  shadow = "shadow", overlay = "shadow",
}

local styles = {}
local function style(fg, bg, bold, backdrop)
  local key = fg .. ":" .. bg .. (bold and ":bold" or "") .. (backdrop and ":dim" or "")
  if styles[key] then return styles[key] end

  local dim = backdrop or fg == colors.muted
  local reverse = bg == colors.button
  if fg == colors.muted then fg = "default" end
  if bg == colors.muted then bg = colors.line end
  if backdrop and bg == "default" then bg = colors.input end
  -- Reverse the accent against the terminal background for both label and padding.
  if reverse then fg, bg = colors.accent, "default" end
  styles[key] = rex.tui.style {
    fg = fg, bg = surfaces[bg] or bg, bold = bold or false, dim = dim, reverse = reverse,
  }
  return styles[key]
end

function screen.new(frame, block)
  local hits = {}
  block.cache.hits = hits
  return setmetatable({
    t = i18n.messages(block.state.locale),
    block = block, frame = frame, width = frame.width, height = frame.height, hits = hits,
    colors = colors, cache = block.cache, state = block.state,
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
  self:region(x, y, w, h):fill(style(self.colors.ink, bg, false, self.dimmed))
end

function screen:write(x, y, text, fg, bg, bold, limit)
  if x < 1 or y < 1 or x > self.width or y > self.height then return end
  if limit then text = rex.text.truncate(text, math.max(0, limit), "…") end
  self.frame:print(x, y, style(fg, bg, bold, self.dimmed)(text))
end

function screen:center(x, y, width, text, fg, bg, bold)
  local offset = math.max(0, math.floor((width - rex.text.width(text)) / 2))
  self:write(x + offset, y, text, fg, bg, bold, width)
end

function screen:field(x, y, width, input, bg)
  local row = self:region(x, y, width, 1)
  row:field(input)
  row:apply(style(self.colors.ink, bg, false, self.dimmed))
end

function screen:hit(x, y, width, height, action, value)
  table.insert(self.hits, {
    x = x, y = y, width = width, height = height, action = action, value = value,
  })
end

function screen:button(x, y, w, h, text, fg, bg, action, value)
  self:fill(x, y, w, h, bg)
  self:center(x, y + math.floor(h / 2), w, text, fg, bg, true)
  self:hit(x, y, w, h, action, value)
end

function screen:modal(x, y, w, h)
  local c = self.colors
  self:hit(1, 1, self.width, self.height, "esc")
  self:hit(x, y, w, h, "menu")
  self:fill(x + 1, y + 1, w, h, c.overlay)
  self:fill(x, y, w, h, c.paper)
end

return screen

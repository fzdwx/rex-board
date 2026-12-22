local i18n = require("rex-board.i18n")
local screen = {}
screen.__index = screen

local palettes = {
  light = {
    canvas = "#f9fafc", paper = "#ffffff", lane = "#eef1f5", input = "#eff2f7",
    ink = "#192235", body = "#495569", muted = "#58667d", line = "#c5ccda",
    accent = "#5347ca", button = "#5145ce", onButton = "#ffffff", tint = "#e8e6fc",
    danger = "#b33247", dangerTint = "#ffe5ea",
    active = "#155ab0", activeTint = "#d9e9ff",
    review = "#915207", reviewTint = "#ffebcb",
    success = "#067659", successTint = "#d6f3e8",
    shadow = "#e1e5ef", overlay = "#9aa5ba",
  },
  dark = {
    canvas = "#101219", paper = "#222631", lane = "#181c25", input = "#161922",
    ink = "#f2f3fb", body = "#c7cde0", muted = "#aeb7cd", line = "#41485d",
    accent = "#b0a7ff", button = "#594bd3", onButton = "#ffffff", tint = "#38335f",
    danger = "#ffa0ac", dangerTint = "#532936",
    active = "#92beff", activeTint = "#223959",
    review = "#ffca80", reviewTint = "#493623",
    success = "#75e2bc", successTint = "#153f36",
    shadow = "#10121a", overlay = "#080a10",
  },
}

-- Bake the translucent backdrop into both palettes once. Rex cells have
-- opaque colors, so applying a single background would erase the card edges.
local dimmed = {}
for name, palette in pairs(palettes) do
  dimmed[name] = {}
  for key, color in pairs(palette) do
    local mixed = "#"
    for i = 2, 6, 2 do
      local channel = tonumber(color:sub(i, i + 1), 16)
      local overlay = tonumber(palette.overlay:sub(i, i + 1), 16)
      mixed = mixed .. string.format("%02x", math.floor(channel * 0.44 + overlay * 0.56))
    end
    dimmed[name][key] = mixed
  end
end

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

function screen:button(x, y, w, h, text, fg, bg, action, value)
  self:fill(x, y, w, h, bg)
  self:center(x, y + math.floor(h / 2), w, text, fg, bg, true)
  self:hit(x, y, w, h, action, value)
end

-- Keep the original scene visible, but route all pointer events to the dialog.
function screen:backdrop()
  self.colors = dimmed[self.state.theme]
end

function screen:modal(x, y, w, h)
  local c = self.colors
  self:hit(1, 1, self.width, self.height, "esc")
  self:hit(x, y, w, h, "menu")
  self:fill(x + 1, y + 1, w, h, c.overlay)
  self:fill(x, y, w, h, c.paper)
end

return screen

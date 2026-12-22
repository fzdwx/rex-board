local api = require("rex-board.api")
local model = require("rex-board.model")
local panes = require("rex-board.panes")
local clipboard = require("rex-board.clipboard")
local menu = require("rex-board.menu")
local i18n = require("rex-board.i18n")
local composer = {}

local function draft(cache)
  return cache.comments[cache.selected.task.id]
end

function composer.focus(block)
  local cache = block.cache
  local id = cache.selected.task.id
  if cache.mode == "board" then cache.scroll = 0 end
  cache.mode, cache.menu, cache.composing, cache.formError = "detail", nil, id, nil
  cache.comments[id] = draft(cache) or {left = "", right = ""}
end

function composer.edit(block, item)
  composer.focus(block)
  local cache = block.cache
  local id = cache.selected.task.id
  local original = draft(cache)
  cache.comments[id] = {
    left = item.text, right = "", editing = item.id, original = original.original or original,
  }
end

function composer.recipient(block)
  composer.focus(block)
  local cache, t = block.cache, i18n.messages(block.state.locale)
  local field = draft(cache)
  if field.editing then return end
  local function select(session)
    field.recipient = session
    menu.close(block)
  end
  local rows = {{label = t.justComment, run = function() select(nil) end}}
  for _, link in ipairs(cache.selected.task.links or {}) do
    local session = cache.sessions[link.session_id]
    if session and session.block_id then
      local title = model.sessionTitle(cache, session, true) or session.provider_session_id
      table.insert(rows, {
        label = model.sessionName(cache, session) .. " · " .. title,
        subtitle = session.provider_session_id, role = t[link.role],
        provider = model.providerName(cache.runtimes[session.runtime_id]),
        search = title .. " " .. model.sessionName(cache, session) .. " " .. session.provider_session_id,
        run = function() select(session) end,
      })
    end
  end
  if #rows == 1 then cache.formError = "terminalMissing" return end
  rows[1].subtitle = t.justCommentHint
  menu.open(block, t.recipient, rows)
end

local function notify(cache, task, recipient, value, ref, locale)
  local card, session = cache.byID[task.id], cache.sessions[recipient.id]
  if cache.error or not card or not card.linked[recipient.id] or not session
    or session.block_id ~= recipient.block_id then return false end
  local runtime = cache.runtimes[session.runtime_id]
  local t = i18n.messages(locale)
  local message = string.format(t.promptComment, ref, task.title, task.id, value)
  return panes.message(session, runtime and runtime.provider, message)
end

function composer.send(block)
  local cache = block.cache
  local task, field = cache.selected.task, draft(cache)
  if not field then return composer.focus(block) end
  local value = field.left .. field.right
  if field.uploads then
    model.refresh(block)
    if cache.error or not cache.selected or cache.selected.task.id ~= task.id then return end
    task = cache.selected.task
  end
  local ids = {}
  for _, file in ipairs(clipboard.pending(task, field)) do table.insert(ids, file.id) end
  if not value:find("%S") and #ids == 0 then return composer.focus(block) end
  local ref = cache.selected.ref
  local action = field.editing and "edit_comment" or "comment"
  local result, err = api.change(block, task, {action = action, id = field.editing, value = value, attachments = #ids > 0 and ids or nil})
  cache.formError = err
  if not result then return end
  cache.comments[task.id], cache.composing = field.original, nil
  cache.showActivity = task.id
  model.refresh(block)
  panes.changed(block)
  if field.recipient then
    if notify(cache, task, field.recipient, value, ref, block.state.locale) then
      cache.sent = task.id
      block:after(5, function(b) b.cache.sent = nil end)
    else
      cache.formError = "unsent"
    end
  end
end

local char = "[%z\1-\127\194-\244][\128-\191]*"

function composer.insert(block, value)
  composer.focus(block)
  local field = draft(block.cache)
  if field.selected then field.left, field.right, field.selected = "", "", nil end
  value = value:gsub("\r\n?", "\n"):gsub("[%z\1-\8\11-\31\127]", "")
  field.left = field.left .. value
end

function composer.key(block, event)
  local cache, k = block.cache, event.key
  local f = draft(cache)
  if k == "esc" then
    if f.editing then cache.comments[cache.composing] = f.original end
    cache.composing, f.selected = nil, nil
  elseif k == "ctrl+g" then
    composer.recipient(block)
  elseif k == "ctrl+o" then
    cache.formError = clipboard.pick(block)
  elseif k == "enter" then
    composer.send(block)
  elseif k == "shift+enter" or k == "ctrl+j" then
    composer.insert(block, "\n")
  elseif k == "ctrl+a" or k == "cmd+a" then
    f.selected = true
  elseif k == "ctrl+c" or k == "cmd+c" then
    block:copy(f.left .. f.right)
  elseif k == "ctrl+u" or (f.selected and (k == "backspace" or k == "delete")) then
    f.left, f.right, f.selected = "", "", nil
  elseif k == "left" or k == "backspace" then
    local last = f.left:match("(" .. char .. ")$") or ""
    f.left, f.selected = f.left:sub(1, #f.left - #last), nil
    if k == "left" then f.right = last .. f.right end
  elseif k == "right" or k == "delete" then
    local first = f.right:match("^" .. char) or ""
    f.right, f.selected = f.right:sub(#first + 1), nil
    if k == "right" then f.left = f.left .. first end
  elseif k == "home" or k == "end" then
    local all = f.left .. f.right
    f.left, f.right, f.selected = k == "home" and "" or all, k == "end" and "" or all, nil
  elseif event.text and event.text ~= "" then
    composer.insert(block, event.text)
  elseif k == "space" then
    composer.insert(block, " ")
  elseif #k == 1 then
    composer.insert(block, k)
  end
end

-- Track the caret in terminal cells, retaining literal newlines and whitespace.
local function layout(field, width)
  local value = field.left .. field.right
  local lines, start, used = {}, 1, 0
  local row, column, caret
  local function finish(i)
    table.insert(lines, (value:sub(start, i - 1):gsub("\t", "    ")))
    start, used = i, 0
  end
  for i, ch in (value .. " "):gmatch("()(" .. char .. ")") do
    local cells = ch == "\t" and 4 or rex.text.width(ch)
    if ch ~= "\n" and used + cells > width then finish(i) end
    if i == #field.left + 1 then
      row, column, caret = #lines + 1, used, ch:match("%c") and " " or ch
    end
    if ch == "\n" then
      finish(i)
      start = i + 1
    else
      used = used + cells
    end
  end
  finish(#value + 1)
  return lines, row, column, caret
end

function composer.draw(s, x, bottom, w)
  local cache, t, c = s.cache, s.t, s.colors
  local field = draft(cache)
  local focused = cache.composing == cache.selected.task.id
  local label = field and field.editing and t.save or t.send
  local send = rex.text.width(label) + 4
  local buttons = field and field.editing and 0 or (w >= 46 and 13 or 7)
  local textWidth = w - send - buttons - 4
  local files = clipboard.pending(cache.selected.task, field)
  local filled = field and (field.left ~= "" or field.right ~= "")
  local lines, row, column, caret = {""}, 1, 0, " "
  if filled then lines, row, column, caret = layout(field, textWidth) end
  local count = math.min(#lines, s.height >= 20 and 4 or 1)
  local first = math.max(1, row - count + 1)
  local pad = s.height >= 20 and 1 or 0
  local top = bottom - count - 2 * pad + 1
  local bg = focused and c.tint or c.input
  if focused and field.selected then bg = c.activeTint end
  s:fill(x, top, w, bottom - top + 1, bg)
  s:hit(x, top, w, bottom - top + 1, "compose")
  if focused then s:fill(x, top, 1, bottom - top + 1, c.accent) end
  for i = first, first + count - 1 do
    local y = top + pad + i - first
    if filled then
      s:write(x + 2, y, lines[i], c.ink, bg, false, textWidth)
    else
      s:write(x + 2, y, focused and t.pasteHint or t.commentHint, c.muted, bg, false, textWidth)
    end
    if focused and i == row and not field.selected then
      s:write(x + 2 + column, y, caret, c.onButton, c.button)
    end
  end
  if buttons > 0 then
    local left = x + w - send - buttons
    s:button(left, bottom - pad, buttons - 4, 1, w >= 46 and t.pick or "+", c.accent, c.tint, "pickFile")
    s:button(left + buttons - 4, bottom - pad, 3, 1, "@", c.accent, c.tint, "recipient")
  end
  filled = filled or #files > 0
  s:button(x + w - send, bottom - pad, send - 1, 1, label,
    filled and c.onButton or c.accent, filled and c.button or bg, "sendComment")
  if #files > 0 then
    top = top - 1
    s:button(x, top, w, 1, string.format(t.pendingFiles, #files, files[1].name), c.accent, c.tint, "f")
  end
  if field and field.recipient then
    top = top - 1
    local session = field.recipient
    local target = model.sessionName(cache, session) .. " · " .. session.provider_session_id:sub(1, 8)
    s:button(x, top, w, 1, "@ " .. t.alsoSend .. "  " .. target, c.accent, c.tint, "recipient")
  end
  return top
end

return composer

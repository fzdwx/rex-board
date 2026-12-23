local multiline = {}
local char = "[%z\1-\127\194-\244][\128-\191]*"

function multiline.insert(field, value)
  if field.selected then field.left, field.right, field.selected = "", "", nil end
  value = value:gsub("\r\n?", "\n"):gsub("[%z\1-\8\11-\31\127]", "")
  field.left = field.left .. value
end

function multiline.key(block, f, event)
  local k = event.key
  if k == "shift+enter" or k == "ctrl+j" then
    multiline.insert(f, "\n")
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
    multiline.insert(f, event.text)
  elseif k == "space" then
    multiline.insert(f, " ")
  elseif #k == 1 then
    multiline.insert(f, k)
  end
end

-- Track the caret in terminal cells, retaining literal newlines and whitespace.
function multiline.layout(field, width)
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

return multiline

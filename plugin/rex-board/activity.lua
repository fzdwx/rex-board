local model = require("rex-board.model")

local function describe(cache, t, event)
  local kind, body = event.kind, event.text or ""
  local label = t[kind]
  if kind == "return" then return t.feedback, body end
  if kind == "accept" then return t.acceptEvent end
  if kind == "relate" or kind == "unrelate" then
    local other = cache.byID[body:match("(%S+)$")]
    if other then label = label .. " · " .. other.ref end
    return label
  end
  if kind == "link" or kind == "unlink" then
    local session = cache.sessions[body:match("(%S+)$")]
    if session then label = label .. " · " .. model.sessionName(cache, session) end
    return label
  end
  if kind == "move" then
    local index = cache.positions[body]
    if index then label = label .. " · " .. model.columnName(t, cache.columns[index]) end
    return label
  end
  return label, body
end

-- A review decision writes both an activity item and a status update.
local function decisionKey(at, state, message)
  return at:sub(1, 19) .. state .. (message or "")
end

return function(cache, card, t)
  local events, decisions = {}, {}
  for _, event in ipairs(card.task.activity or {}) do
    local label, body = describe(cache, t, event)
    if label then table.insert(events, {at = event.created_at, label = label, body = body}) end
    if event.kind == "accept" or event.kind == "return" then
      local state = event.kind == "accept" and "done" or "in_progress"
      decisions[decisionKey(event.created_at, state, event.text)] = true
    end
  end
  for _, update in ipairs(card.updates) do
    local session = cache.sessions[update.session_id]
    local key = decisionKey(update.created_at, update.state, update.message)
    if session or not decisions[key] then
      local label = t[update.state] or t.updateLabel
      if session then label = label .. " · " .. model.sessionName(cache, session) end
      table.insert(events, {at = update.created_at, label = label, body = update.message})
    end
  end
  table.sort(events, function(a, b) return a.at > b.at end)
  return events
end

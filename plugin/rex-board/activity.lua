local model = require("rex-board.model")

local function describe(cache, t, event)
  local kind, body = event.kind, event.text or ""
  local label = t[kind]
  if kind == "upload" then return t.uploaded end
  if kind == "status" then return t[body] end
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
    local state = model.workflow[body]
    if state then label = label .. " · " .. t[state.key] end
    return label
  end
  return label, body
end

-- A review decision writes both an activity item and a status update.
local function decisionKey(at, state, message)
  return at:sub(1, 19) .. state .. (message or "")
end

local function author(cache, t, id, actor)
  local session = cache.sessions[id]
  if session then
    local runtime = cache.runtimes[session.runtime_id]
    return (model.providerName(runtime) or "Agent") .. " · " .. session.provider_session_id:sub(1, 8)
  end
  if actor == "user" then return t.actorUser end
  if actor == "system" then return t.actorSystem end
  if actor == "api" then return t.actorAPI end
  return t.actorUnknown
end

return function(cache, card, t)
  local events, decisions, uploads = {}, {}, {}
  for _, event in ipairs(card.task.activity or {}) do
    local label, body = describe(cache, t, event)
    if label then
      label = label .. " · " .. author(cache, t, event.session_id, event.actor)
      local key
      if event.kind == "upload" then
        key = event.created_at:sub(1, 16) .. "/" .. (event.session_id or event.actor or "")
      end
      local batch = uploads[key]
      if batch then
        batch.count = batch.count + 1
        batch.label = label .. "  ×" .. batch.count
      else
        local item = {at = event.created_at, label = label, body = body, id = event.id}
        table.insert(events, item)
        if key then
          item.count = 1
          uploads[key] = item
        end
      end
    end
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
      label = label .. " · " .. author(cache, t, update.session_id, "api")
      table.insert(events, {at = update.created_at, label = label, body = update.message})
    end
  end
  table.sort(events, function(a, b) return a.at > b.at end)
  return events
end

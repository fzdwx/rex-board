local api = require("rex-board.api")
local model = require("rex-board.model")
local menu = require("rex-board.menu")
local panes = require("rex-board.panes")
local collaboration = {}

local function roleOf(task, id)
  for _, link in ipairs(task and task.links or {}) do
    if link.session_id == id then return link.role end
  end
end

local function bind(block, t, session, finish)
  local terminals = panes.terminals()
  if not terminals then return "rexError" end
  local rows = {}
  for _, pane in ipairs(terminals) do
    table.insert(rows, {label = pane.label, run = function()
      local result, err = api.bind(block, session, pane.id)
      if not result then return err end
      finish()
    end})
  end
  menu.open(block, t.bindBlock, rows)
end

local function sessions(block, t, task, change, navigate, finish)
  local cache, rows = block.cache, {}
  for _, session in ipairs(cache.sessionList) do
    local runtime = cache.runtimes[session.runtime_id]
    local name = runtime and runtime.name or session.runtime_id
    local provider = model.providerName(runtime)
    if provider and not name:lower():find(provider:lower(), 1, true) then name = provider .. " · " .. name end
    local role = roleOf(task, session.id)
    local label = (role and t[role] .. " · " or "") .. name .. "  " .. session.provider_session_id
    table.insert(rows, {label = label, linked = role ~= nil, run = function()
      local options = {}
      if session.block_id then
        table.insert(options, {label = t.jump, run = function()
          local err = panes.jump(session.block_id)
          if not err then menu.close(block) end
          return err
        end})
      end
      table.insert(options, {label = t.copySession, run = function()
        block:copy(session.provider_session_id)
        menu.close(block)
      end})
      if task then
        table.insert(options, {label = role and t.editRole or t.link, run = function()
          local roles = {}
          for _, kind in ipairs({"origin", "executor", "reviewer", "related"}) do
            table.insert(roles, {label = t[kind], run = function()
              return change({action = "link", id = session.id, kind = kind})
            end})
          end
          menu.open(block, t.link .. " · " .. task.title, roles)
        end})
        if role then
          table.insert(options, {label = t.unlink, run = function()
            return change({action = "unlink", id = session.id})
          end})
        end
      end
      table.insert(options, {label = t.bindBlock, run = function()
        return bind(block, t, session, finish)
      end})
      for _, card in ipairs(cache.cards) do
        if roleOf(card.task, session.id) and not card.task.archived then
          table.insert(options, {label = card.ref .. "  " .. card.title, run = function()
            return navigate(card.task.id)
          end})
        end
      end
      menu.open(block, name .. " · " .. model.date(session.last_seen_at), options)
    end})
  end
  table.sort(rows, function(a, b)
    if a.linked ~= b.linked then return a.linked end
    return a.label < b.label
  end)
  menu.open(block, t.sessions, rows)
end

local inverse = { parent = "child", blocks = "blocked_by", related = "related" }

function collaboration.edges(cache, task)
  local edges = {}
  for _, edge in ipairs(cache.relations or {}) do
    local kind, id
    if edge.source == task.id then kind, id = edge.kind, edge.target
    elseif edge.target == task.id then kind, id = inverse[edge.kind], edge.source end
    if id and cache.byID[id] then table.insert(edges, {kind = kind, card = cache.byID[id]}) end
  end
  return edges
end

local function relations(block, t, task, change, navigate)
  local rows = {}
  for _, kind in ipairs({"parent", "child", "blocks", "blocked_by", "related"}) do
    table.insert(rows, {label = "＋ " .. t[kind], run = function()
      local choices = {}
      for _, card in ipairs(block.cache.cards) do
        if card.task.id ~= task.id and not card.task.archived then
          table.insert(choices, {label = card.ref .. "  " .. card.title, run = function()
            return change({action = "relate", kind = kind, id = card.task.id})
          end})
        end
      end
      menu.open(block, t[kind], choices)
    end})
  end
  for _, edge in ipairs(collaboration.edges(block.cache, task)) do
    local card = edge.card
    local label = t[edge.kind] .. " · " .. card.ref .. "  " .. card.title
    table.insert(rows, {label = label, run = function()
      menu.open(block, label, {
        {label = t.details, run = function() return navigate(card.task.id) end},
        {label = t.unrelate, run = function()
          return change({action = "unrelate", kind = edge.kind, id = card.task.id})
        end},
      })
    end})
  end
  menu.open(block, t.relations, rows)
end

local function comments(block, t, task, change)
  local function compose(action, item)
    return function()
      menu.form(block, t[action], {{key = "value", label = t.comment, value = item and item.text}}, function(fields)
        return change({action = action, id = item and item.id, value = fields.value})
      end)
    end
  end
  local rows = {{label = "＋ " .. t.newComment, run = compose("comment")}}
  for _, item in ipairs(task.activity or {}) do
    if item.kind == "comment" then
      local label = model.date(item.created_at) .. "  " .. model.line(item.text)
      table.insert(rows, {label = label, run = function()
        menu.open(block, label, {
          {label = t.edit_comment, run = compose("edit_comment", item)},
          {label = t.delete_comment, run = function()
            menu.open(block, t.delete_comment, {{label = t.confirmAction, run = function()
              return change({action = "delete_comment", id = item.id})
            end}})
          end},
        })
      end})
    end
  end
  menu.open(block, t.comment, rows)
end

local function files(block, t, task, finish)
  local function submit(file)
    local result, err = api.file(block, task, file)
    if not result then return err end
    finish()
  end
  local function upload()
    local function prepare(values)
      local path = values.path
      local image = path:match("^data:image/png;base64,([%w+/=]+)$")
      local file, size
      if image then
        file, size = {image = image, name = "clipboard.png"}, math.floor(#image * 3 / 4) - #image:match("=*$")
      elseif path:sub(1, 1) == "/" then
        local stat = rex.exec({"stat", "-Lc", "%s:%f", "--", path}, {timeout = 2})
        if not stat or not stat.ok then return "fileError" end
        size = tonumber(stat.stdout:match("^(%d+):8%x%x%x"))
        file = {path = path, name = path:match("([^/]+)$")}
      end
      if not size or size > 33554432 then return "fileError" end
      menu.open(block, t.upload, {{label = size .. " B · " .. file.name, run = function()
        return submit(file)
      end}})
    end
    menu.form(block, t.upload, {{key = "path", label = t.filePath}}, prepare)
    block.cache.menu.pasteImage = function(image) return prepare({path = image}) end
  end
  local rows = {{label = "＋ " .. t.upload, run = upload}}
  for _, file in ipairs(task.attachments or {}) do
    table.insert(rows, {label = file.name .. "  ·  " .. file.size .. " B", run = function()
      menu.open(block, file.name, {
        {label = t.download, run = function()
          menu.form(block, t.download, {{key = "path", label = t.download}}, function(values)
            if values.path:sub(1, 1) ~= "/" then return "fileError" end
            return submit({id = file.id, output = values.path})
          end)
        end},
        {label = t.remove_file, run = function()
          menu.open(block, t.remove_file, {{label = file.name .. " · " .. t.confirmAction, run = function()
            return submit({id = file.id})
          end}})
        end},
      })
    end})
  end
  menu.open(block, t.files, rows)
end

function collaboration.actions(block, t, task, add, change, finish, navigate)
  add("s", "sessions", function() sessions(block, t, task, change, navigate, finish) end)
  if not task then return end
  add("g", "relations", function() relations(block, t, task, change, navigate) end)
  add("c", "comment", function() comments(block, t, task, change) end)
  add("f", "files", function() files(block, t, task, finish) end)
  if task.column_id == "review" then
    add("z", "feedback", function()
      menu.form(block, t.feedback, {{key = "value", label = t.reason}}, function(fields)
        return change({action = "return", value = fields.value})
      end)
    end)
  end
end

return collaboration

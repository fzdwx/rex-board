local composer = require("rex-board.composer")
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

local function bind(block, t, session, finish, sid)
  local terminals = panes.terminals(sid)
  if not terminals then return "rexError" end
  local rows = {}
  for _, pane in ipairs(terminals) do
    table.insert(rows, {label = pane.label, run = function()
      local result, err = api.bind(block, session, pane.id)
      if not result then return err end
      finish()
    end})
  end
  if not sid then
    local current = rex.session.view {}
    local list = rex.call("session.list", {})
    for _, other in ipairs(list and list.sessions or {}) do
      if current and other.session_id ~= current.session_id then
        table.insert(rows, {label = "↗ " .. other.label, run = function()
          return bind(block, t, session, finish, other.session_id)
        end})
      end
    end
  end
  menu.open(block, session.block_id and t.rebind or t.bindBlock, rows)
end

local function sessionRow(cache, t, session, role)
  local runtime = cache.runtimes[session.runtime_id]
  local provider = model.providerName(runtime) or "Agent"
  local title = model.sessionTitle(cache, session, true)
  local workspace = (session.workspace or ""):match("([^/]+)/?$")
  if not title or title == "" then
    title = provider .. " · " .. (workspace or t.untitled) .. " · " .. model.date(session.started_at, "%m/%d %H:%M")
  end
  local id = session.provider_session_id
  local short = #id > 16 and id:sub(1, 8) .. "…" .. id:sub(-4) or id
  local subtitle = model.sessionName(cache, session) .. "  ·  " .. short .. "  ·  " .. model.date(session.last_seen_at, "%m/%d %H:%M")
  local badge = role and t[role] or ""
  return {
    label = title, role = badge, subtitle = subtitle, provider = provider, linked = role ~= nil,
    search = table.concat({title, badge, provider, subtitle, id, session.workspace or ""}, " "),
  }
end

local function sessions(block, t, task, change, navigate, finish)
  local cache, rows = block.cache, {}
  for _, session in ipairs(cache.sessionList) do
    local role = roleOf(task, session.id)
    local row = sessionRow(cache, t, session, role)
    row.run = function()
      local options = {}
      if session.block_id then
        table.insert(options, {label = t.jump, run = function()
          local err = panes.jump(block, session.block_id)
          if not err then menu.close(block) end
          return err
        end})
        table.insert(options, {label = t.sessionTasks, run = function()
          local err = panes.openSessionTasks(block, session)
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
      menu.open(block, row.label, options)
    end
    table.insert(rows, row)
  end
  table.sort(rows, function(a, b)
    if a.linked ~= b.linked then return a.linked end
    return a.label < b.label
  end)
  menu.open(block, t.sessions, rows)
end

local function openSession(block, t, task, change, navigate, finish, id, sidebar)
  local cache, rows = block.cache, {}
  local function open(session)
    local err
    if sidebar then err = panes.openSessionTasks(block, session)
    else err = panes.jump(block, session.block_id) end
    if err == "terminalMissing" then return bind(block, t, session, finish) end
    if not err and cache.menu then menu.close(block) end
    return err
  end
  for _, link in ipairs(task.links or {}) do
    local session = cache.sessions[link.session_id]
    if session then
      if id == session.id then return open(session) end
      local row = sessionRow(cache, t, session, link.role)
      row.run = function() return open(session) end
      table.insert(rows, row)
    end
  end
  if #rows == 0 then return sessions(block, t, task, change, navigate, finish) end
  if #rows == 1 then return rows[1].run() end
  menu.open(block, sidebar and t.sessionTasks or t.openSession, rows)
end

local function choose(block, t, task, change, kind, strict)
  local choices = {}
  for _, card in ipairs(block.cache.cards) do
    if (kind ~= "blocked_by" or card.column ~= "cancelled") and card.task.id ~= task.id and not card.task.archived and (kind ~= "parent" or not card.parent) then
      table.insert(choices, {label = card.ref .. "  " .. card.title, run = function()
        return change({action = "relate", kind = kind, id = card.task.id, require_done = strict})
      end})
    end
  end
  menu.open(block, t[kind], choices)
end

local function subtask(block, t, task, change)
  menu.form(block, t.newChild .. " · " .. block.cache.selected.ref, {
    {key = "value", label = t.title},
    {key = "description", label = t.description},
    {key = "before", label = t.prerequisite},
  }, function(fields)
    local ref = model.line(fields.before):upper():gsub("^RB%-", "")
    local id
    if ref ~= "" then
      local number = tonumber(ref)
      for _, card in ipairs(block.cache.cards) do
        if number and card.task.number == number and card.task.id ~= task.id and not card.task.archived then
          id = card.task.id
          break
        end
      end
      if not id then return "badPrerequisite" end
    end
    if model.line(fields.value) == "" then return "titleRequired" end
    return change({action = "subtask", value = fields.value, description = fields.description, id = id})
  end)
end

local function relations(block, t, task, change, navigate)
  local rows = {}
  for _, kind in ipairs({"parent", "child", "blocks", "blocked_by", "related"}) do
    table.insert(rows, {label = "＋ " .. t[kind], run = function()
      choose(block, t, task, change, kind)
    end})
  end
  table.insert(rows, {label = "＋ " .. t.strict, run = function()
    choose(block, t, task, change, "blocked_by", true)
  end})
  for _, edge in ipairs(block.cache.selected.edges) do
    local card = edge.card
    local label = t[edge.kind] .. (edge.strict and " ✓" or "") .. " · " .. card.ref .. "  " .. card.title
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
  local rows = {}
  for _, item in ipairs(task.activity or {}) do
    if item.kind == "comment" then
      local label = model.date(item.created_at) .. "  " .. model.line(item.text)
      table.insert(rows, {label = label, run = function()
        menu.open(block, label, {
          {label = t.edit_comment, run = function() composer.edit(block, item) end},
          {label = t.copyComment, run = function()
            block:copy(item.text)
            menu.close(block)
          end},
          {label = t.delete_comment, run = function()
            menu.open(block, t.delete_comment, {{label = t.confirmAction, run = function()
              return change({action = "delete_comment", id = item.id})
            end}})
          end},
        })
      end})
    end
  end
  menu.open(block, t.manageComments, rows)
end

local clipboard = require("rex-board.clipboard")

local attachments = require("rex-board.attachments")

local function files(block, t, task, finish, selected)
  local function submit(file)
    local result, err = api.file(block, task, file)
    if not result then return err end
    if not file.id then clipboard.attached(block, result) end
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
        size = api.fileSize(path)
        file = {path = path, name = path:match("([^/]+)$")}
      end
      if not size or size > 33554432 then return "fileError" end
      menu.open(block, t.upload, {{label = attachments.size(size) .. " · " .. file.name, run = function()
        return submit(file)
      end}})
    end
    menu.form(block, t.upload, {{key = "path", label = t.filePath}}, prepare)
    block.cache.menu.uploadTarget = task.id
    block.cache.menu.pasteImage = function(image) return prepare({path = image}) end
  end
  local rows = {
    {label = "＋ " .. t.localFiles, run = function() return clipboard.pick(block) end},
    {label = "＋ " .. t.upload, run = upload},
  }
  for _, file in ipairs(task.attachments or {}) do
    local function actions()
      menu.open(block, file.name, {
        {label = t.download, run = function()
          menu.form(block, t.download, {{key = "path", label = t.download}}, function(values)
            if values.path:sub(1, 1) ~= "/" then return "fileError" end
            return submit({id = file.id, output = values.path})
          end)
        end},
        {label = t.preview, run = function()
          local err = clipboard.preview(block, file)
          if not err then menu.close(block) end
          return err
        end},
        {label = t.remove_file, run = function()
          menu.open(block, t.remove_file, {{label = file.name .. " · " .. t.confirmAction, run = function()
            return submit({id = file.id})
          end}})
        end},
      })
    end
    if file.id == selected then return actions() end
    table.insert(rows, {label = file.name .. "  ·  " .. attachments.size(file.size), run = actions})
  end
  menu.open(block, t.files, rows)
  block.cache.menu.uploadTarget = task.id
end

function collaboration.actions(block, t, task, add, change, finish, navigate)
  add("s", "sessions", function() sessions(block, t, task, change, navigate, finish) end)
  if not task then return end
  if block.state.session_view then
    add("j", "backTerminal", function(id)
      if id then return openSession(block, t, task, change, navigate, finish, id) end
      local err = panes.jump(block, block.state.terminal_id)
      if not err and block.cache.menu then menu.close(block) end
      return err
    end)
  else
    add("j", "openSession", function(id) return openSession(block, t, task, change, navigate, finish, id) end)
    add("q", "sessionTasks", function() return openSession(block, t, task, change, navigate, finish, nil, true) end)
  end
  add("k", "newChild", function() subtask(block, t, task, change) end)
  add("i", "existing", function() choose(block, t, task, change, "parent") end)
  add("w", "addPrerequisite", function() choose(block, t, task, change, "blocked_by") end)
  add("c", "newComment", function() composer.focus(block) end)
  add("g", "relations", function() relations(block, t, task, change, navigate) end)
  add("o", "manageComments", function() comments(block, t, task, change) end)
  add("f", "files", function(id) files(block, t, task, finish, id) end)
  if task.column_id == "in_review" and #block.cache.selected.children == 0 then
    add("z", "feedback", function()
      menu.form(block, t.feedback, {{key = "value", label = t.reason}}, function(fields)
        return change({action = "return", value = fields.value})
      end)
    end)
  end
end

return collaboration

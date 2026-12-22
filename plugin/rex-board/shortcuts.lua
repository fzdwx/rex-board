-- Used from both the Rex configuration and the board plugin.
local shortcuts = {}
local flavor = "com.fzdwx.rex-board.session"

function shortcuts.open(sessionID, terminalID, options, registered)
  local result = rex.call("session.list_blocks", {session_id = sessionID})
  if not result then return end
  local window
  for _, pane in ipairs(result.blocks) do
    if pane.block_id == terminalID and pane.creator_name == "com.superlogical.terminal" then
      window = pane.window_id
      break
    end
  end
  if not window then return end
  for _, pane in ipairs(result.blocks) do
    if pane.window_id == window and pane.flavor == flavor then
      -- A plugin callback must not call back into its own VM.
      local status
      if registered then
        status = registered[pane.block_id]
      else
        status = rex.call("block.method", {
          session_id = sessionID, block_id = pane.block_id, method = "status", args = {},
        })
      end
      if status and status.terminal_id == terminalID and status.api_url == options.api_url then
        return pane.block_id
      end
    end
  end
  options.terminal_id = terminalID
  local split = rex.call("session.new_split", {
    session_id = sessionID, anchor_id = terminalID, direction = "horizontal",
    side = "after", ratio = 0.62, focus = false,
    layout = {block = {flavor = flavor, options = options}},
  })
  return split and split.block_ids[1]
end

function shortcuts.register(options)
  options = options or {}
  rex.action {
    name = "rex_board_session_tasks", title = "Rex Board · Session tasks",
    run = function(ctx)
      if not ctx.session_id or not ctx.block_id then return end
      local id = shortcuts.open(ctx.session_id, ctx.block_id, {
        locale = options.locale, theme = options.theme,
        api_url = (options.api_url or "http://127.0.0.1:4318"):gsub("/+$", ""),
      })
      if id then return rex.session.focus_block {block_id = id} end
    end,
  }
  rex.bind("ctrl+shift+j", "rex_board_session_tasks")
end

return shortcuts

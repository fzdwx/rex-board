local en = require("rex-board.en")
local zh = require("rex-board.zh_cn")
local i18n = {}

local catalogs = {
  en = en,
  ["zh-CN"] = setmetatable(zh, { __index = en }),
}

local function normalize(value)
  if not value or value == "" then return nil end
  local language = value:lower():match("^[^_.@-]+")
  return language == "zh" and "zh-CN" or "en"
end

function i18n.defaultLocale()
  for _, key in ipairs({ "REX_BOARD_LOCALE", "LC_ALL", "LC_MESSAGES", "LANG" }) do
    local locale = normalize(os.getenv(key))
    if locale then return locale end
  end
  return "en"
end

function i18n.initialLocale(block)
  local state = block.state
  -- Pre-i18n boards always displayed Chinese. Preserve this on upgrade.
  return normalize(state.locale) or normalize(block.options.locale)
    or (state.version and "zh-CN") or i18n.defaultLocale()
end

function i18n.toggle(locale)
  return locale == "zh-CN" and "en" or "zh-CN"
end

function i18n.messages(locale)
  return catalogs[locale] or en
end

-- HTTP codes and error keys stay language independent until the next draw.
function i18n.error(messages, err)
  if err == 409 then return messages.conflict end
  if err == 400 then return messages.invalid end
  if type(err) == "number" then return string.format(messages.httpError, err) end
  return messages[err]
end

function i18n.searchTerms(key)
  return en[key] .. " " .. catalogs["zh-CN"][key]
end

return i18n

-- Azeroth Digest: the bot's price history (AzerothDigest_Data/Data.lua, see
-- docs/addon-data.md in the bot's repo) read for the game, and the public
-- AzerothDigest API other addons can call. History and trends only: what an
-- item costs right now is the auction house window's job.

local ADDON, ns = ...

local AzerothDigest = {}
_G.AzerothDigest = AzerothDigest
ns.AD = AzerothDigest

-- The format this reader understands (docs/addon-data.md). A newer one is
-- left alone and said so, not misread.
local FORMAT = 1

-- The least median, in copper, a trend is worked out against (1 silver).
local TREND_FLOOR = 100

-- What GetStats returns, by data field name. Values are numbers; the parts of
-- the day are 0 night, 1 morning, 2 afternoon, 3 evening (New York time).
local NUMBER_FIELDS = {
	"day", "week", "month", "mean", "supply", "supplyMonth", "sold",
	"cheapPart", "cheapChange", "dearPart", "dearChange", "days", "cost",
}

-- Hooks for the other files: WhenSaved runs once the saved settings are
-- loaded (groups, the chosen market), WhenData each time the market in use
-- is picked again (at login, or /azdg market).
local savedHooks, dataHooks = {}, {}
function ns.WhenSaved(fn) savedHooks[#savedHooks + 1] = fn end
function ns.WhenData(fn) dataHooks[#dataHooks + 1] = fn end
local function run(list) for _, fn in ipairs(list) do fn() end end
ns.DataChanged = function() run(dataHooks) end

-- Chat ------------------------------------------------------------------------

function ns.Print(text)
	local frame = DEFAULT_CHAT_FRAME
	if frame then frame:AddMessage("|cff66bbffAzeroth Digest|r: " .. text) end
end

-- Data ------------------------------------------------------------------------

local market        -- the market in use (a table from AzerothDigestData.markets)
local fieldIndex    -- field name -> position in an item's string, for market
local decoded = {}  -- item ID -> stats table or false (no data), for market
local dailies = {}  -- item ID -> daily price points or false (none), for market

local function data()
	local d = _G.AzerothDigestData
	if type(d) ~= "table" or type(d.markets) ~= "table" then return nil end
	if d.format ~= FORMAT then return nil end
	return d
end

-- Why there's nothing to show, for /azdg and the tooltip: nil when there is data.
function ns.DataProblem()
	local d = _G.AzerothDigestData
	if type(d) ~= "table" then return "no data yet: run `azeroth-digest addon sync`, then /reload" end
	if d.format ~= FORMAT then
		return "the data file is format " .. tostring(d.format) .. ", this addon reads " .. FORMAT .. ": update the addon"
	end
	if not market then
		local faction = UnitFactionGroup and UnitFactionGroup("player") or "?"
		return "no market for " .. tostring(faction) .. " in the data (/azdg market lists them)"
	end
	return nil
end

-- The markets in the data, in its order.
function ns.Markets()
	local d = data()
	return d and d.markets or {}
end

local function useMarket(m)
	market, fieldIndex, decoded, dailies = m, nil, {}, {}
	if not m then return end
	fieldIndex = {}
	if type(m.fields) == "table" then
		for i, name in ipairs(m.fields) do fieldIndex[name] = i end
	end
end

-- Picks the market: the one saved with /azdg market if it's still in the data,
-- else the first for the player's faction.
function ns.PickMarket()
	local wanted = AzerothDigestDB and AzerothDigestDB.market
	local faction = UnitFactionGroup and UnitFactionGroup("player")
	local byName, byFaction
	for _, m in ipairs(ns.Markets()) do
		if wanted and m.name == wanted then byName = m end
		if not byFaction and faction and m.faction == faction then byFaction = m end
	end
	useMarket(byName or byFaction)
	return market
end

-- An item's string split into its fields, the first time it's asked for.
local function split(s)
	local values, i = {}, 1
	for v in (s .. ","):gmatch("([^,]*),") do
		values[i] = v
		i = i + 1
	end
	return values
end

local function decode(itemID)
	local cached = decoded[itemID]
	if cached ~= nil then return cached or nil end
	local s = market and type(market.items) == "table" and market.items[itemID]
	if type(s) ~= "string" then
		decoded[itemID] = false
		return nil
	end
	local values = split(s)
	local stats, any = {}, false
	for _, name in ipairs(NUMBER_FIELDS) do
		local pos = fieldIndex[name]
		local n = pos and tonumber(values[pos])
		if n then stats[name], any = n, true end
	end
	-- No trend against a median under TREND_FLOOR: a few copper's swing on a few-copper item is hundreds of
	-- percent, and means nothing.
	if stats.day and stats.week and stats.week >= TREND_FLOOR then
		stats.trendWeek = (stats.day - stats.week) / stats.week
	end
	if stats.day and stats.month and stats.month >= TREND_FLOOR then
		stats.trendMonth = (stats.day - stats.month) / stats.month
	end
	if not any then stats = false end
	decoded[itemID] = stats
	return stats or nil
end

local DAY = 24 * 3600

-- An item's daily field ("1200;;1250", oldest first from the market's
-- dailyFrom) as points, the first time it's asked for.
local function decodeDaily(itemID)
	local cached = dailies[itemID]
	if cached ~= nil then return cached or nil end
	local s = market and type(market.items) == "table" and market.items[itemID]
	local pos = fieldIndex and fieldIndex.daily
	local from = market and tonumber(market.dailyFrom)
	local points = {}
	if type(s) == "string" and pos and from then
		local field = split(s)[pos] or ""
		local day = 0
		for v in (field .. ";"):gmatch("([^;]*);") do
			local price = tonumber(v)
			if price then points[#points + 1] = { time = from + day * DAY, price = price } end
			day = day + 1
		end
	end
	if #points == 0 then points = false end
	dailies[itemID] = points
	return points or nil
end

-- An item ID from an ID, an item link or an item string ("item:2589:...").
function ns.ItemID(item)
	if type(item) == "number" then return item end
	if type(item) == "string" then
		if issecretvalue and issecretvalue(item) then return nil end
		return tonumber(item:match("item:(%d+)")) or tonumber(item)
	end
	return nil
end

-- Public API -------------------------------------------------------------------

-- An item's history on the market in use, or nil when the data doesn't have
-- it. The table is shared: read it, don't change it.
--   day, week, month, mean   copper (24 hours, 7 days, 30 days, 30-day mean)
--   supply, supplyMonth      units listed (24 hours, 30 days)
--   sold                     units sold a day (an estimate, a lower bound)
--   cheapPart, dearPart      0 night, 1 morning, 2 afternoon, 3 evening (New York)
--   cheapChange, dearChange  whole percent against the day's usual price
--   days                     days of time-of-day history
--   trendWeek, trendMonth    day against week or month, as a fraction (0.12 = 12% up); none
--                            when that median is under 1 silver
function AzerothDigest.GetStats(item)
	local id = ns.ItemID(item)
	if not id or not market then return nil end
	return decode(id)
end

-- One number of an item's history, "month" (the 30-day median) by default.
function AzerothDigest.GetPrice(item, field)
	local stats = AzerothDigest.GetStats(item)
	return stats and stats[field or "month"]
end

-- An item's price each day over the 30 days before today (UTC), oldest
-- first, for charts: the daily prices the 7- and 30-day medians come from.
-- A list of { time = Unix time the day starts, price = copper }, only the
-- days with a price; nil when there are none. Shared: read it, don't change it.
function AzerothDigest.GetDailyPrices(item)
	local id = ns.ItemID(item)
	if not id or not market then return nil end
	return decodeDaily(id)
end

-- Every item ID the market in use has data for.
function ns.ItemIDs()
	local ids = {}
	if market and type(market.items) == "table" then
		for id in pairs(market.items) do ids[#ids + 1] = id end
	end
	return ids
end

-- When the first of the daily prices' 30 days starts (Unix time), or nil
-- when the data has no daily prices.
function ns.DailyFrom()
	return market and fieldIndex and fieldIndex.daily and tonumber(market.dailyFrom)
end

-- Your digest (docs/addon-data.md, "The digest"): what /digest would send
-- you, from the data your /addon token downloaded. Nil without one: no data,
-- or a file from a token that belongs to no Discord user.
function AzerothDigest.GetDigest()
	local d = data()
	return d and type(d.digest) == "table" and d.digest or nil
end

-- The bot's starter groups (docs/addon-data.md, "Starter groups"), each
-- { name = ..., items = { itemID, ... } }, in its order; none without them.
function ns.StarterGroups()
	local d, out = data(), {}
	if not d or type(d.groups) ~= "table" then return out end
	for _, g in ipairs(d.groups) do
		if type(g) == "table" and type(g.name) == "string" and type(g.items) == "table" then out[#out + 1] = g end
	end
	return out
end

-- Seconds since the bot built the data, or nil without data.
function AzerothDigest.DataAge()
	local d = data()
	if not d or type(d.generated) ~= "number" then return nil end
	return math.max(0, time() - d.generated)
end

-- The market in use, e.g. "PvP Horde", or nil.
function AzerothDigest.MarketName()
	return market and market.name
end

-- Slash commands ---------------------------------------------------------------

-- Other files add commands: ns.commands[word] = { fn = fn(rest), help = "..." }.
ns.commands = {}

local function help()
	ns.Print("commands:")
	local words = {}
	for word in pairs(ns.commands) do words[#words + 1] = word end
	table.sort(words)
	for _, word in ipairs(words) do
		print("  /azdg " .. ns.commands[word].help)
	end
end

ns.commands.help = { fn = help, help = "help - this list" }

ns.commands.status = {
	help = "status - the market in use and how old the data is",
	fn = function()
		local problem = ns.DataProblem()
		if problem then return ns.Print(problem) end
		ns.Print(string.format("%s, data %s old. /azdg help for commands.",
			AzerothDigest.MarketName(), ns.FormatAge(AzerothDigest.DataAge())))
	end,
}

ns.commands.market = {
	help = "market [name] - the market in use, or use another",
	fn = function(rest)
		local markets = ns.Markets()
		if rest == "" then
			if #markets == 0 then
				ns.Print(ns.DataProblem() or "no markets in the data")
				return
			end
			for _, m in ipairs(markets) do
				local mark = (m == market) and " |cff66ff66(in use)|r" or ""
				print("  " .. tostring(m.name) .. " - " .. tostring(m.faction) .. mark)
			end
			return
		end
		for _, m in ipairs(markets) do
			if type(m.name) == "string" and m.name:lower() == rest:lower() then
				AzerothDigestDB.market = m.name
				ns.PickMarket()
				ns.Print("using " .. m.name)
				ns.DataChanged()
				return
			end
		end
		ns.Print("no market called " .. rest .. " (/azdg market lists them)")
	end,
}

local function slash(msg)
	msg = (msg or ""):gsub("^%s+", ""):gsub("%s+$", "")
	local word, rest = msg:match("^(%S+)%s*(.*)$")
	if not word then
		if ns.ToggleWindow then return ns.ToggleWindow() end
		return ns.commands.status.fn("")
	end
	local cmd = ns.commands[word:lower()]
	if not cmd then
		ns.Print("no command " .. word .. ". /azdg help lists them.")
		return
	end
	cmd.fn(rest)
end

SLASH_AZEROTHDIGEST1 = "/azdg"
SLASH_AZEROTHDIGEST2 = "/azerothdigest"
SlashCmdList.AZEROTHDIGEST = slash

-- Formatting -------------------------------------------------------------------

function ns.FormatAge(seconds)
	if not seconds then return "?" end
	if seconds < 3600 then return math.floor(seconds / 60) .. " min" end
	if seconds < 172800 then return math.floor(seconds / 3600) .. " h" end
	return math.floor(seconds / 86400) .. " days"
end

function ns.FormatMoney(copper)
	copper = math.floor(copper or 0)
	return C_CurrencyInfo.GetCoinTextureString(copper)
end

-- 3402 -> "3,402"
function ns.FormatCount(n)
	local s = tostring(math.floor((n or 0) + 0.5))
	local out = s:reverse():gsub("(%d%d%d)", "%1,"):reverse()
	return (out:gsub("^,", ""))
end

-- 0.123 -> "+12%", -0.05 -> "-5%"
function ns.FormatTrend(f)
	local pct = f * 100
	pct = pct >= 0 and math.floor(pct + 0.5) or -math.floor(-pct + 0.5)
	return (pct > 0 and "+" or "") .. pct .. "%"
end

ns.PART_NAMES = { [0] = "night", [1] = "morning", [2] = "afternoon", [3] = "evening" }

-- Loading ----------------------------------------------------------------------

local loader = CreateFrame("Frame")
loader:RegisterEvent("ADDON_LOADED")
loader:RegisterEvent("PLAYER_LOGIN")
loader:SetScript("OnEvent", function(_, event, name)
	if event == "ADDON_LOADED" and name == ADDON then
		AzerothDigestDB = AzerothDigestDB or {}
		AzerothDigestDB.groups = AzerothDigestDB.groups or {}
		run(savedHooks)
	elseif event == "PLAYER_LOGIN" then
		-- the faction is surely known by now
		ns.PickMarket()
		ns.DataChanged()
	end
end)

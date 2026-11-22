-- Offline checks of the addon against fake WoW and Daylight UI APIs.
-- Run from addon/: lua tests/test_addon.lua (or make test).
local root = (arg and arg[0] or ""):match("^(.*)tests/[^/]*$") or "./"
local FILES = { "Core.lua", "Groups.lua", "Tooltip.lua", "Daylight.lua" }

local DATA = {
	format = 1,
	generated = 1000000,
	region = "us",
	markets = {
		{
			name = "PvP Alliance", ruleset = 1, faction = "Alliance", auctionHouse = 110, latest = 999000,
			fields = { "day", "week" }, items = { [2589] = "1,2" },
		},
		{
			name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113, latest = 999000,
			fields = { "day", "week", "month", "mean", "supply", "supplyMonth", "sold",
				"cheapPart", "cheapChange", "dearPart", "dearChange", "days", "futureField" },
			items = {
				[2589] = "112,100,140,124,3402,3150,840.5,0,-14,3,11,27,99",
				[2592] = ",412,430,441,,820,,,,,,",
				[3820] = ",,,,,,,,,,,",
			},
		},
	},
}

local env -- what a boot recorded
local function boot(opts)
	opts = opts or {}
	env = { chat = {}, printed = {}, events = {}, postCalls = {}, slash = nil, now = opts.now or 1000600 }
	_G.AzerothDigest, _G.AzerothDigestDB, _G.AzerothDigestData = nil, opts.saved, opts.data
	DEFAULT_CHAT_FRAME = { AddMessage = function(_, t) env.chat[#env.chat + 1] = t end }
	print = function(t) env.printed[#env.printed + 1] = t end
	UnitFactionGroup = function() return opts.faction or "Horde", opts.faction or "Horde" end
	time = function() return env.now end
	issecretvalue = function(v) return type(v) == "table" and v.secret == true end
	SlashCmdList = {}
	CreateFrame = function()
		local f = {}
		function f:RegisterEvent(e) env.events[e] = true end
		function f:SetScript(_, fn) env.fire = function(...) fn(f, ...) end end
		return f
	end
	C_CurrencyInfo = { GetCoinTextureString = function(c) assert(c == math.floor(c)); return "$" .. c end }
	C_Item = { GetItemNameByID = function(id) return id == 2589 and "Linen Cloth" or nil end,
		RequestLoadItemDataByID = function() end }
	Enum = { TooltipDataType = { Item = 0 } }
	TooltipDataProcessor = { AddTooltipPostCall = function(kind, fn) env.postCalls[kind] = fn end }
	local function tooltip()
		local t = { lines = {} }
		function t:AddLine(a) self.lines[#self.lines + 1] = a end
		function t:AddDoubleLine(a, b) self.lines[#self.lines + 1] = a .. "=" .. b end
		return t
	end
	GameTooltip, ItemRefTooltip, ShoppingTooltip1 = tooltip(), tooltip(), tooltip()
	DaylightUI = nil
	if opts.dui then
		env.bag, env.tips, env.refreshed, env.removed = {}, {}, 0, {}
		local me = {
			AddTooltipLines = function(kind, fn) env.tips[kind] = fn; return {} end,
			AddBagGroup = function(key, spec) env.bag[key] = spec; return true end,
			RemoveBagGroup = function(key) env.bag[key] = nil; env.removed[#env.removed + 1] = key; return true end,
		}
		DaylightUI = { API = {
			major = 1, minor = opts.dui,
			For = function(n) assert(n == "AzerothDigest"); return me end,
			RefreshBags = function() env.refreshed = env.refreshed + 1 end,
			TooltipStyle = opts.duiTooltips ~= nil and function() return opts.duiTooltips or nil end or nil,
		} }
	end
	if opts.data ~= nil or opts.placeholder then
		if opts.placeholder then assert(loadfile(root .. "AzerothDigest_Data/Data.lua"))() end
	end
	local ns = {}
	for _, f in ipairs(FILES) do assert(loadfile(root .. "AzerothDigest/" .. f))("AzerothDigest", ns) end
	env.slash = SlashCmdList.AZEROTHDIGEST
	env.fire("ADDON_LOADED", "AzerothDigest")
	env.fire("PLAYER_LOGIN")
	return ns
end
local function slash(msg) env.chat, env.printed = {}, {}; env.slash(msg) end
local function said(p)
	for _, l in ipairs(env.chat) do if l:find(p, 1, true) then return l end end
	for _, l in ipairs(env.printed) do if l:find(p, 1, true) then return l end end
end
local function tipLines(tt, id)
	tt.lines = {}
	env.postCalls[0](tt, { id = id })
	return table.concat(tt.lines, " | ")
end

-- 1. the placeholder Data.lua: no data, no errors, says why
boot({ placeholder = true })
assert(AzerothDigestData == nil, "placeholder sets nothing")
assert(AzerothDigest.GetStats(2589) == nil and AzerothDigest.DataAge() == nil and AzerothDigest.MarketName() == nil)
slash("")
assert(said("no data yet"), "says there's no data")
assert(tipLines(GameTooltip, 2589) == "", "no tooltip lines without data")

-- 2. decode, fields by name, missing values, trends, faction pick
boot({ data = DATA })
local AD = AzerothDigest
assert(AD.MarketName() == "PvP Horde", "picked by faction")
local s = AD.GetStats(2589)
assert(s.day == 112 and s.week == 100 and s.month == 140 and s.mean == 124 and s.sold == 840.5)
assert(s.cheapPart == 0 and s.cheapChange == -14 and s.dearPart == 3 and s.dearChange == 11 and s.days == 27)
assert(math.abs(s.trendWeek - 0.12) < 1e-9 and math.abs(s.trendMonth - (-0.2)) < 1e-9)
assert(s.futureField == nil, "unknown fields are ignored")
assert(AD.GetStats("|cffffffff|Hitem:2589::::::::1:::::|h[Linen Cloth]|h|r") == s, "by link, cached")
local s2 = AD.GetStats(2592)
assert(s2.day == nil and s2.week == 412 and s2.supply == nil and s2.supplyMonth == 820 and s2.trendWeek == nil)
assert(AD.GetStats(3820) == nil, "all empty is no data")
assert(AD.GetStats(1) == nil and AD.GetStats("junk") == nil and AD.GetStats(nil) == nil)
assert(AD.GetPrice(2589) == 140 and AD.GetPrice(2589, "week") == 100 and AD.GetPrice(1) == nil)
assert(AD.DataAge() == 600)
boot({ data = DATA, faction = "Alliance" })
assert(AzerothDigest.MarketName() == "PvP Alliance" and AzerothDigest.GetPrice(2589, "day") == 1)
assert(AzerothDigest.GetStats(2589).month == nil)
boot({ data = DATA, faction = "Neutral" })
assert(AzerothDigest.MarketName() == nil and AzerothDigest.GetStats(2589) == nil)
slash(""); assert(said("no market for Neutral"))
-- a newer format is left alone
boot({ data = { format = 2, markets = DATA.markets, generated = 1 } })
assert(AzerothDigest.GetStats(2589) == nil); slash(""); assert(said("format 2"))

-- 3. /azdg market
boot({ data = DATA, saved = { groups = {} } })
slash("market"); assert(said("PvP Horde - Horde") and said("(in use)"))
slash("market pvp alliance"); assert(said("using PvP Alliance"))
assert(AzerothDigest.MarketName() == "PvP Alliance" and AzerothDigestDB.market == "PvP Alliance")
local saved = AzerothDigestDB
boot({ data = DATA, saved = saved })
assert(AzerothDigest.MarketName() == "PvP Alliance", "the chosen market survives a reload")
slash("market nope"); assert(said("no market called nope"))
slash("market PvP Horde")

-- 4. the game's tooltip (no Daylight UI)
boot({ data = DATA })
local t = tipLines(GameTooltip, 2589)
io.write("game tooltip: ", t, "\n")
assert(t == "Azeroth Digest | 30-day median=$140 | 7-day median=$100 | Trend=+12% vs 7 days, -20% vs 30 days"
	.. " | Sold a day=~841, 3,402 listed | Cheapest=night ET, -14% | Dearest=evening ET, +11%")
assert(tipLines(ItemRefTooltip, 2589) ~= "", "item links get them too")
assert(tipLines(ShoppingTooltip1, 2589) == "", "not the compare tooltips")
assert(tipLines(GameTooltip, 3820) == "", "nothing to say")
assert(tipLines(GameTooltip, { secret = true }) == "", "a secret id is left alone")
assert(tipLines(GameTooltip, 2592) == "Azeroth Digest | 30-day median=$430 | 7-day median=$412", tipLines(GameTooltip, 2592))
env.now = 1000000 + 4 * 3600
assert(tipLines(GameTooltip, 2592):find("data is 4 h old", 1, true), "stale hint")

-- 5. groups
boot({ data = DATA })
slash("groups"); assert(said("no groups yet"))
slash("group new Herbs"); assert(said("made group Herbs"))
slash("group new herbs"); assert(said("already a group called Herbs"))
slash("group new add"); assert(said("can't be called add"))
slash("group add herbs |cff1eff00|Hitem:2589::::::::1:::::|h[Linen Cloth]|h|r|cffffffff|Hitem:2592::::::::1:::::|h[Wool Cloth]|h|r |Hitem:2589:|h")
assert(said("added 2 items to Herbs (2 in it)"), table.concat(env.chat, "\n"))
slash("group add Herbs junk"); assert(said("shift-click"))
slash("group add Nope |Hitem:1|h"); assert(said("no group called Nope"))
slash("group Herbs"); assert(said("Linen Cloth - $140  -20%") and said("item 2592 - $430"))
slash("groups"); assert(said("Herbs - 2 items"))
assert(tipLines(GameTooltip, 2589):find("Group=Herbs", 1, true))
slash("group new Cloth"); slash("group add Cloth |Hitem:2589|h")
assert(tipLines(GameTooltip, 2589):find("Groups=Cloth, Herbs", 1, true))
assert(tipLines(GameTooltip, 9999) == "", "no stats, no groups: nothing")
slash("group remove Herbs |Hitem:2589|h"); assert(said("took 1 item from Herbs (1 in it)"))
slash("group delete cloth"); assert(said("deleted group Cloth"))
assert(AzerothDigest.GroupsOf(2589)[1] == nil and AzerothDigest.GroupItems("herbs")[1] == 2592)
local keep = AzerothDigestDB
boot({ data = DATA, saved = keep })
assert(AzerothDigest.GroupItems("Herbs")[1] == 2592, "groups survive a reload")
slash("help"); assert(said("/azdg group new|add|remove|delete"))
slash("bogus"); assert(said("no command bogus"))

-- 6. Daylight UI: tooltip lines, bag groups
local function duiLines(id, data)
	local out = {}
	local lines = {
		Line = function(a, b) out[#out + 1] = a .. "=" .. b end,
		Hint = function(h) out[#out + 1] = "hint:" .. h end,
		Section = function(h) out[#out + 1] = "section:" .. h end,
	}
	env.tips.item(lines, data or { itemID = id })
	return table.concat(out, " | ")
end
boot({ data = DATA, dui = 13, duiTooltips = "rich", saved = { groups = { Herbs = { items = { [2589] = true } } } } })
assert(env.bag["g:Herbs"] and env.bag["g:Herbs"].label == "Herbs", "saved groups become bag groups")
assert(env.bag["g:Herbs"].match({ itemID = 2589 }) and not env.bag["g:Herbs"].match({ itemID = 2592 }))
local d = duiLines(2589)
io.write("daylight tooltip: ", d, "\n")
assert(d:find("^section:Azeroth Digest | 30%-day median=%$140") and d:find("Group=Herbs", 1, true))
assert(duiLines(nil, { link = "|Hitem:2592:|h" }):find("7-day median=$412", 1, true), "by link")
assert(duiLines(nil, { itemID = { secret = true } }) == "", "secret id")
assert(tipLines(GameTooltip, 2589) == "", "no double lines on the game tooltip")
slash("group new Cloth"); assert(env.bag["g:Cloth"])
local before = env.refreshed
slash("group add Cloth |Hitem:2592|h"); assert(env.refreshed == before + 1 and env.bag["g:Cloth"].match({ itemID = 2592 }))
slash("group add Cloth |Hitem:2592|h"); assert(env.refreshed == before + 1, "no change, no re-sort")
slash("group delete Cloth"); assert(env.bag["g:Cloth"] == nil and env.removed[1] == "g:Cloth")
-- Daylight UI's tooltips off: the game's tooltip gets them
boot({ data = DATA, dui = 13, duiTooltips = false })
assert(tipLines(GameTooltip, 2589) ~= "", "falls back when Daylight UI's tooltips are off")
-- 1.7-1.11 (no TooltipStyle): Daylight UI's tooltips are taken to be on
boot({ data = DATA, dui = 7 })
assert(env.tips.item and tipLines(GameTooltip, 2589) == "")
-- older than 1.7: nothing registered, the game's tooltip
boot({ data = DATA, dui = 6 })
assert(next(env.bag) == nil and env.tips.item == nil and tipLines(GameTooltip, 2589) ~= "")

io.write("\nALL OK\n")

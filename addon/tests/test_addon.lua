-- Offline checks of the addon against fake WoW and Daylight UI APIs.
-- Run from addon/: lua tests/test_addon.lua (or make test).
local root = (arg and arg[0] or ""):match("^(.*)tests/[^/]*$") or "./"
local FILES = { "Core.lua", "Groups.lua", "Operations.lua", "Disenchant.lua", "Shuffles.lua", "Tooltip.lua", "UI.lua", "Window.lua", "ItemTable.lua", "Chart.lua", "DigestTab.lua", "TrendsTab.lua",
	"GroupsTab.lua", "GroupImport.lua", "OperationsTab.lua", "Pricing.lua", "Auction.lua", "Planner.lua", "Ledger.lua", "LedgerTab.lua", "ShufflesTab.lua", "Daylight.lua", "DaylightAH.lua" }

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
			dailyFrom = 86400,
			fields = { "day", "week", "month", "mean", "supply", "supplyMonth", "sold",
				"cheapPart", "cheapChange", "dearPart", "dearChange", "days", "daily", "futureField" },
			items = {
				[2589] = "112,100,140,124,3402,3150,840.5,0,-14,3,11,27,130;;150;,99",
				[2592] = ",412,430,441,,820,,,,,,,",
				[3820] = ",,,,,,,,,,,,;;",
			},
		},
	},
}

local env -- what a boot recorded

-- A fake frame, texture or font string: it keeps what the code sets on it
-- (text, shown, scripts, events, points) and answers anything else with a
-- no-op. env.widgets lists them all, for finding a button by its text.
-- Capitalized fields the window's code sets on its own frames.
NOT_METHODS = { Name = true, Count = true, Icon = true, Selected = true, Arrow = true, Text = true, Status = true,
	Inset = true, Tabs = true, Picked = true, Title = true, Line = true, Detail = true, Highlight = true,
	Heading = true, Note = true, Rule = true, Underline = true, Instructions = true }

function widget(kind, parent, template)
	local w = { kind = kind, parent = parent, template = template, shown = true, scripts = {}, events = {} }
	env.widgets[#env.widgets + 1] = w
	if parent and template == "PanelTabButtonTemplate" then
		parent.Tabs = parent.Tabs or {}
		table.insert(parent.Tabs, w)
	end
	local methods = {
		SetScript = function(self, what, fn)
			self.scripts[what] = fn
			-- the loader: the one frame with no parent that hears events
			if what == "OnEvent" and not self.parent then env.fire = function(...) fn(self, ...) end end
		end,
		GetScript = function(self, what) return self.scripts[what] end,
		HookScript = function(self, what, fn)
			local before = self.scripts[what]
			self.scripts[what] = before and function(...) before(...); fn(...) end or fn
		end,
		SetColorTexture = function(self, r, g, b, a) self.rgba = { r, g, b, a } end,
		SetAtlas = function(self, atlas) self.atlas = atlas end,
		SetTexCoord = function(self, ...) self.texCoord = { ... } end,
		RegisterEvent = function(self, e) self.events[e] = true; env.events[e] = true end,
		Show = function(self)
			local was = self:IsVisible()
			self.shown = true
			if not was and self:IsVisible() and self.scripts.OnShow then self.scripts.OnShow(self) end
		end,
		Hide = function(self)
			local was = self:IsVisible()
			self.shown = false
			if was and self.scripts.OnHide then self.scripts.OnHide(self) end
		end,
		SetShown = function(self, on) if on then self:Show() else self:Hide() end end,
		IsShown = function(self) return self.shown end,
		IsVisible = function(self) return self.shown and (not self.parent or self.parent:IsVisible()) end,
		SetText = function(self, t) self.text = t end,
		GetText = function(self) return self.text end,
		SetID = function(self, id) self.id = id end,
		GetID = function(self) return self.id end,
		SetEnabled = function(self, on) self.enabled = on end,
		GetFrameLevel = function() return 1 end,
		CreateFontString = function(self) return widget("FontString", self) end,
		CreateTexture = function(self) return widget("Texture", self) end,
		CreateLine = function(self) return widget("Line", self) end,
		GetWidth = function() return 600 end,
		GetHeight = function() return 180 end,
		SetupMenu = function(self, fn) self.menu = fn end,
		GetFontString = function(self)
			self.fontString = self.fontString or widget("FontString", self)
			return self.fontString
		end,
		SetTextColor = function(self, r, g, b) self.color = { r, g, b } end,
		SetDataProvider = function(self, provider)
			-- a ScrollBox: a row for each element, through the view's initializer
			self.rows = {}
			for i, element in ipairs(provider.list) do
				local row = self.pool and self.pool[i] or widget("Button", self)
				self.pool = self.pool or {}
				self.pool[i] = row
				self.view.init(row, element)
				self.rows[i] = row
			end
		end,
	}
	-- Methods are capitalized; any other name is a field the code sets, nil until it does.
	return setmetatable(w, { __index = function(_, k)
		if methods[k] then return methods[k] end
		if k:match("^[A-Z]") and not NOT_METHODS[k] then return function() end end
	end })
end

-- The game's UI helpers the window uses.
function fakeUI()
	UIParent = widget("Frame")
	UISpecialFrames = {}
	ButtonFrameTemplate_HidePortrait = function(f) f.Inset = widget("Frame", f) end
	PanelTemplates_SetNumTabs = function(f, n) f.numTabs = n end
	PanelTemplates_SetTab = function(f, i) f.selectedTab = i end
	CreateScrollBoxListLinearView = function()
		local v = {}
		function v:SetElementExtent() end
		function v:SetElementInitializer(_, init) self.init = init end
		function v:SetElementExtentCalculator(fn) self.extent = fn end
		return v
	end
	ScrollUtil = { InitScrollBoxListWithScrollBar = function(box, _, view) box.view = view end }
	CreateDataProvider = function(list) return { list = list } end
	ScrollBoxConstants = { RetainScrollPosition = true }
	StaticPopupDialogs = {}
	StaticPopup_Show = function(which, a1, _, data) env.popup = { which = which, arg = a1, data = data } end
	GetCursorInfo = function()
		if env.cursor then return "item", env.cursor end
	end
	ClearCursor = function() env.cursor = nil end
	-- short waits run at once; long ones (the auction house's timeout) when the test says
	C_Timer = { After = function(delay, fn)
		if delay < 1 then return fn() end
		env.timers[#env.timers + 1] = fn
	end }
	NUM_BAG_SLOTS = 4
	C_Container = {
		GetContainerNumSlots = function(bag) return env.bags[bag] and #env.bags[bag] or 0 end,
		GetContainerItemInfo = function(bag, slot) return env.bags[bag] and env.bags[bag][slot] or nil end,
	}
	Enum = Enum or {}
	C_AuctionHouse = {
		MakeItemKey = function(id) return { itemID = id } end,
		SendSearchQuery = function(key, sorts, separate)
			env.searches[#env.searches + 1] = { id = key.itemID, sorts = sorts, separate = separate }
		end,
		IsThrottledMessageSystemReady = function() return env.throttleReady end,
		GetNumCommoditySearchResults = function(id) return #(env.commodities[id] or {}) end,
		GetCommoditySearchResultInfo = function(id, i) return env.commodities[id][i] end,
		GetNumItemSearchResults = function(key) return #(env.auctions[key.itemID] or {}) end,
		GetItemSearchResultInfo = function(key, i) return env.auctions[key.itemID][i] end,
		PostCommodity = function() end,
		PostItem = function() end,
		CancelAuction = function() end,
		GetNumOwnedAuctions = function() return #env.owned end,
		QueryOwnedAuctions = function() env.ownedQueries = (env.ownedQueries or 0) + 1 end,
		GetOwnedAuctionInfo = function(i) return env.owned[i] end,
		GetItemKeyInfo = function(key) return { isCommodity = key.itemID ~= 2592 } end,
	}
	-- the game's post-hook: fn after the original, with its arguments
	hooksecurefunc = function(tbl, name, fn)
		local original = tbl[name]
		tbl[name] = function(...)
			local r = { original(...) }
			fn(...)
			return table.unpack(r)
		end
	end
	GetTime = function() return env.clock end
	UnitName = function() return "Shuggie" end
	GetRealmName = function() return "Forever" end
	AUCTION_EXPIRED_MAIL_SUBJECT = "Auction expired: %s"
	ATTACHMENTS_MAX_RECEIVE = 2
	GetInboxNumItems = function() return #env.inbox end
	GetInboxHeaderInfo = function(i)
		local m = env.inbox[i]
		return nil, nil, m.sender, m.subject, m.money, 0, m.daysLeft
	end
	GetInboxInvoiceInfo = function(i)
		local v = env.inbox[i].invoice
		if not v then return nil end
		return v.type, v.name, v.buyer, v.bid, v.bid, 0, v.cut, 0, 0, 0, v.count
	end
	GetInboxItem = function(i, j)
		local a = env.inbox[i].items and env.inbox[i].items[j]
		if a then return a.name, a.id, 0, a.count end
	end
	HandleModifiedItemClick = function(link) env.linked = link end
	IsModifierKeyDown = function() return env.modifier end
	date = os.date
	ITEM_QUALITY_COLORS = { [1] = { r = 1, g = 1, b = 1 } }
	GameFontNormalSmall, GameFontHighlightSmall = {}, {}
	MenuUtil = { CreateContextMenu = function(owner, generate)
		local root = { owner = owner, buttons = {} }
		function root:CreateButton(label, fn) self.buttons[#self.buttons + 1] = { label = label, fn = fn } end
		generate(owner, root)
		env.contextMenu = root
	end }
end

-- Accepts the open popup with text typed into it; true when it stays open.
local function accept(text)
	local dialog = { data = env.popup.data, GetEditBox = function() return { GetText = function() return text end } end }
	return StaticPopupDialogs[env.popup.which].OnAccept(dialog, env.popup.data)
end

-- The window's widget with this text (a button, or a header).
local function find(text, kind)
	for _, w in ipairs(env.widgets) do
		if w.text == text and (not kind or w.kind == kind) then return w end
	end
end
local function same(a, b) return a[1] == b[1] and a[2] == b[2] and a[3] == b[3] end
local function click(text, mouse) find(text, "Button").scripts.OnClick(find(text, "Button"), mouse or "LeftButton") end
local function boot(opts)
	opts = opts or {}
	env = { chat = {}, printed = {}, events = {}, postCalls = {}, slash = nil, now = opts.now or 1000600,
		names = { [2589] = "Linen Cloth" }, requested = {}, timers = {}, bags = {}, searches = {},
		throttleReady = true, commodities = {}, auctions = {}, owned = {}, inbox = {}, clock = 100 }
	_G.AzerothDigest, _G.AzerothDigestDB, _G.AzerothDigestData = nil, opts.saved, opts.data
	DEFAULT_CHAT_FRAME = { AddMessage = function(_, t) env.chat[#env.chat + 1] = t end }
	print = function(t) env.printed[#env.printed + 1] = t end
	UnitFactionGroup = function() return opts.faction or "Horde", opts.faction or "Horde" end
	time = function() return env.now end
	issecretvalue = function(v) return type(v) == "table" and v.secret == true end
	SlashCmdList = {}
	env.widgets = {}
	CreateFrame = function(kind, name, parent, template)
		local f = widget(kind, parent, template)
		if name then _G[name] = f end
		return f
	end
	fakeUI()
	C_CurrencyInfo = { GetCoinTextureString = function(c) assert(c == math.floor(c)); return "$" .. c end }
	C_Item = { GetItemNameByID = function(id) return env.names[id] end,
		GetItemID = function(location) return location.itemID end,
		-- by name, an ID; by ID, its class (6th) from env.itemInfo
		GetItemInfoInstant = function(item)
			if type(item) == "number" then
				local i = env.itemInfo and env.itemInfo[item]
				return item, nil, nil, nil, nil, i and i[3]
			end
			for id, n in pairs(env.names) do if n == item then return id end end
		end,
		RequestLoadItemDataByID = function(id) env.requested[id] = true end,
		GetItemCount = function(id, bank) assert(bank == true); return env.counts and env.counts[id] or 0 end,
		-- name, link, quality, item level, ..., class ID (12th), from env.itemInfo[id] = { quality, level, class }
		GetItemInfo = function(id)
			local i = env.itemInfo and env.itemInfo[id] or {}
			return env.names[id], "|Hitem:" .. id .. "|h", i[1], i[2], nil, nil, nil, nil, nil, nil, nil, i[3]
		end,
		GetItemIconByID = function() return 134400 end,
		GetItemQualityByID = function() return 1 end }
	Enum = { TooltipDataType = { Item = 0 }, AuctionHouseSortOrder = { Price = 0 } }
	TooltipDataProcessor = { AddTooltipPostCall = function(kind, fn) env.postCalls[kind] = fn end }
	local function tooltip()
		local t = { lines = {} }
		function t:AddLine(a) self.lines[#self.lines + 1] = a end
		function t:ClearLines() self.lines = {} end
		function t:AddDoubleLine(a, b) self.lines[#self.lines + 1] = a .. "=" .. b end
		function t:SetOwner() end
		function t:SetItemByID(id) self.item = id end
		function t:Show() end
		function t:Hide() end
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
			Wrap = function(tbl, name, fn)
				local original = tbl[name]
				tbl[name] = function(...) return fn(original, ...) end
			end,
		}
		DaylightUI = { API = {
			major = 1, minor = opts.dui,
			For = function(n) assert(n == "AzerothDigest"); return me end,
			RefreshBags = function() env.refreshed = env.refreshed + 1 end,
			TooltipStyle = opts.duiTooltips ~= nil and function() return opts.duiTooltips or nil end or nil,
			-- a holder over one of Daylight UI's own frames (env.daylightFrames), the same one each time
			Attach = function(f)
				if not (env.daylightFrames and env.daylightFrames[f]) then return nil end
				f.holder = f.holder or widget("Frame", f)
				return f.holder
			end,
		} }
		DaylightUI.GetModule = function(_, name)
			if name == "AuctionHouse" and opts.ahModule then return { ns = opts.ahModule } end
		end
		if opts.duiLook then
			-- the calls for Daylight UI's look: what they made, the accent and font the player has
			local API = DaylightUI.API
			env.skinned, env.duiOn, env.accent, env.font = {}, {}, { 1, 0.5, 0 }, "Fonts\\Daylight.ttf"
			API.Skin = function(f, o) env.skinned[#env.skinned + 1] = { frame = f, opts = o } end
			API.Text = function(parent, size)
				local fs = widget("FontString", parent)
				fs.size, fs.font = size, env.font
				fs.GetFont = function(self) return self.font, 13, "" end
				fs.SetFont = function(self, path) self.font = path end
				return fs
			end
			API.Button = function(parent, text)
				local b = widget("Button", parent)
				b.dui, b.text = true, text
				return b
			end
			API.Close = function(parent, fn)
				local b = widget("Button", parent)
				b.text = "close"
				b.scripts.OnClick = fn
				return b
			end
			API.Menu = function(owner, keys, values, current, onPick)
				env.menu = { owner = owner, keys = keys, values = values, current = current, pick = onPick }
			end
			API.Colors = function()
				return { TITLE = { 1, 1, 1 }, VALUE = { 1, 1, 1 }, TEXT = { 0.9, 0.9, 0.9 }, LABEL = { 0.8, 0.7, 0.5 },
					OFF = { 0.5, 0.5, 0.5 }, GOOD = { 0, 1, 0 }, WARN = { 1, 1, 0 }, BAD = { 1, 0, 0 } }
			end
			API.Accent = function() return env.accent[1], env.accent[2], env.accent[3] end
			API.Input = function(parent, o)
				local e = widget("EditBox", parent)
				e.opts = o
				return e
			end
			API.On = function(event, fn, who)
				assert(who == "AzerothDigest")
				env.duiOn[event] = fn
			end
		end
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
slash("status")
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
-- daily prices: only the days with one, timed from dailyFrom
local d = AD.GetDailyPrices(2589)
assert(#d == 2 and d[1].time == 86400 and d[1].price == 130 and d[2].time == 3 * 86400 and d[2].price == 150)
assert(AD.GetDailyPrices("item:2589") == d, "by item string, cached")
assert(s.daily == nil, "daily isn't a number field")
assert(AD.GetDailyPrices(2592) == nil and AD.GetDailyPrices(3820) == nil, "no days with a price")
assert(AD.GetDailyPrices(1) == nil and AD.GetDailyPrices(nil) == nil)
boot({ data = DATA, faction = "Alliance" })
assert(AzerothDigest.MarketName() == "PvP Alliance" and AzerothDigest.GetPrice(2589, "day") == 1)
assert(AzerothDigest.GetStats(2589).month == nil)
assert(AzerothDigest.GetDailyPrices(2589) == nil, "a market without the daily field")
boot({ data = DATA, faction = "Neutral" })
assert(AzerothDigest.MarketName() == nil and AzerothDigest.GetStats(2589) == nil)
slash("status"); assert(said("no market for Neutral"))
-- a newer format is left alone
boot({ data = { format = 2, markets = DATA.markets, generated = 1 } })
assert(AzerothDigest.GetStats(2589) == nil); slash("status"); assert(said("format 2"))

-- trends need a median of at least 1 silver to compare against: a few copper's swing is hundreds of percent
boot({ data = { format = 1, generated = 1000000, region = "us", markets = { {
	name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113, latest = 999000,
	fields = { "day", "week", "month" }, items = { [2070] = "20,2,99", [2589] = "120,100,100" },
} } } })
local bleu, linen = AzerothDigest.GetStats(2070), AzerothDigest.GetStats(2589)
assert(bleu.day == 20 and bleu.trendWeek == nil and bleu.trendMonth == nil, "under 1 silver: no trend")
assert(math.abs(linen.trendWeek - 0.2) < 1e-9 and math.abs(linen.trendMonth - 0.2) < 1e-9, "1 silver: a trend")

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
assert(t == "Azeroth Digest | 30-day median=$140 | 7-day median=$100 | 30-day trend=-20% | 7-day trend=+12%"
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
-- the limit counts letters, as the name dialog does, not bytes: é is two
slash("group new " .. ("é"):rep(40)); assert(said("made group " .. ("é"):rep(40)))
slash("group new " .. ("é"):rep(41)); assert(said("at most 40 letters"))
slash("group delete " .. ("é"):rep(40))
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

-- 7. the window and its Groups tab
boot({ data = DATA, dui = 13, duiTooltips = "rich" })
slash("window groups")
assert(AzerothDigestFrame and AzerothDigestFrame:IsShown(), "/azdg window groups opens the window")
assert(AzerothDigestFrame.Status.text == "PvP Horde auction house, data 10 min old", AzerothDigestFrame.Status.text)
assert(AzerothDigestFrame.Tabs[1].text == "Digest" and AzerothDigestFrame.Tabs[2].text == "Trends")
assert(AzerothDigestFrame.Tabs[3].text == "Groups" and AzerothDigestFrame.Tabs[4].text == "Operations")
assert(AzerothDigestFrame.Tabs[5].text == "Ledger" and AzerothDigestFrame.Tabs[6].text == "Shuffles")
assert(AzerothDigestFrame.numTabs == 6)
assert(AzerothDigestFrame.selectedTab == 3)
assert(find("No groups yet. Make one with New, then drag items from your bags onto it, or Import a list."), "empty, says how to start")
assert(not find("Rename", "Button").enabled, "nothing to rename")
-- New, with a name that won't do, then one that will
click("New"); assert(env.popup.which == "AZDG_NEW_GROUP")
env.chat = {}
assert(accept("add") == true and said("can't be called add"), "a bad name keeps the dialog open")
assert(accept("  Herbs ") == nil and AzerothDigestDB.groups.Herbs and env.bag["g:Herbs"], "made, trimmed, a bag group")
local function groupRows()
	local out = {}
	for _, row in ipairs(find("Herbs", "FontString").parent.parent.rows or {}) do
		out[#out + 1] = row.Name.text .. "(" .. row.Count.text .. (row.Selected.shown and ",selected" or "") .. ")"
	end
	return table.concat(out, " ")
end
assert(groupRows() == "Herbs(0,selected)", groupRows())
assert(find("Nothing in Herbs yet. Drag items from your bags here."))
assert(find("Rename", "Button").enabled)
-- dragging items in: the drop zone shows while an item's on the cursor
env.cursor = 2589
for _, w in ipairs(env.widgets) do
	if w.events.CURSOR_CHANGED then w.scripts.OnEvent(w, "CURSOR_CHANGED") end
end
local zone = find("Drop to add to Herbs", "FontString").parent
assert(zone.shown, "drop zone up")
zone.scripts.OnReceiveDrag(zone)
assert(env.cursor == nil and AzerothDigestDB.groups.Herbs.items[2589], "dropped in")
env.cursor = 2592; zone.scripts.OnReceiveDrag(zone)
env.cursor = 3820; zone.scripts.OnReceiveDrag(zone)
env.cursor = 2592; zone.scripts.OnReceiveDrag(zone)
for _, w in ipairs(env.widgets) do
	if w.events.CURSOR_CHANGED then w.scripts.OnEvent(w, "CURSOR_CHANGED") end
end
assert(not zone.shown, "drop zone down once the cursor's empty")
assert(groupRows() == "Herbs(3,selected)", groupRows())
-- the items: by name A to Z, the ones without a loaded name last
local itemBox
for _, w in ipairs(env.widgets) do
	if w.view and w.rows and w.rows[1] and w.rows[1].item then itemBox = w end
end
local function items()
	local out = {}
	for _, row in ipairs(itemBox.rows) do
		local cells = {}
		for i, c in ipairs(row.cells) do cells[i] = c.text end
		out[#out + 1] = table.concat(cells, "/")
	end
	return table.concat(out, " ; ")
end
assert(items() == "Linen Cloth/$140/$100/-20%/+12%/~841/3,402 ; item 2592/$430/$412//// ; item 3820//////",
	items())
assert(env.requested[2592], "asks the game for names it doesn't have")
-- the name arrives
env.names[2592] = "Wool Cloth"
for _, w in ipairs(env.widgets) do
	-- the event the loads ns.ItemName asks for end with
	if w.events.ITEM_DATA_LOAD_RESULT then w.scripts.OnEvent(w, "ITEM_DATA_LOAD_RESULT", 2592, true) end
end
assert(items():find("^Linen Cloth.* ; Wool Cloth/%$430"), items())
-- sorting: a number column starts biggest first, a second click flips it; no value is last both ways
click("30-day median")
assert(items():find("^Wool Cloth.* ; Linen Cloth.* ; item 3820"), items())
click("30-day median")
assert(items():find("^Linen Cloth.* ; Wool Cloth.* ; item 3820"), items())
click("30-day trend")
assert(items():find("^Linen Cloth.* ; Wool Cloth.* ; item 3820"), "trend: only Linen has one")
-- the trend's color
assert(itemBox.rows[1].cells[4].color[1] > 0.9, "down is red")
-- right-click takes one out; a modified click links it
local wool
for _, row in ipairs(itemBox.rows) do if row.item.id == 2592 then wool = row end end
wool.scripts.OnClick(wool, "LeftButton"); assert(env.linked == nil, "a plain click doesn't link")
env.modifier = true; wool.scripts.OnClick(wool, "LeftButton"); env.modifier = nil
assert(env.linked == "|Hitem:2592|h", "a shift-click links it")
wool.scripts.OnClick(wool, "RightButton")
assert(not AzerothDigestDB.groups.Herbs.items[2592] and not items():find("Wool"), items())
-- a second group, from /azdg while the window's open; dropping onto a group in the list
slash("group new Cloth")
assert(groupRows() == "Cloth(0) Herbs(2,selected)", groupRows())
local clothRow = find("Cloth", "FontString").parent
env.cursor = 2592; clothRow.scripts.OnReceiveDrag(clothRow)
assert(AzerothDigestDB.groups.Cloth.items[2592] and groupRows() == "Cloth(1) Herbs(2,selected)", groupRows())
clothRow.scripts.OnClick(clothRow)
assert(groupRows() == "Cloth(1,selected) Herbs(2)" and items():find("^Wool Cloth"), groupRows())
-- rename: the bag group follows, and so does the selection
click("Rename"); assert(env.popup.which == "AZDG_RENAME_GROUP" and env.popup.data == "Cloth")
env.chat = {}
assert(accept("herbs") == true and said("already a group called Herbs"))
assert(accept("Cloth & Wool") == nil)
assert(AzerothDigestDB.groups["Cloth & Wool"] and not AzerothDigestDB.groups.Cloth)
assert(env.bag["g:Cloth & Wool"] and not env.bag["g:Cloth"], "bag group renamed")
assert(groupRows() == "Cloth & Wool(1,selected) Herbs(2)", groupRows())
click("Rename"); assert(accept("CLOTH & WOOL") == nil and AzerothDigestDB.groups["CLOTH & WOOL"], "a new letter case is fine")
-- delete: the next group's picked
click("Delete"); assert(env.popup.which == "AZDG_DELETE_GROUP" and env.popup.data == "CLOTH & WOOL")
StaticPopupDialogs.AZDG_DELETE_GROUP.OnAccept(nil, env.popup.data)
assert(not AzerothDigestDB.groups["CLOTH & WOOL"] and groupRows() == "Herbs(2,selected)", groupRows())
-- the sort and group survive a reload; the window opens on its tab
local kept = AzerothDigestDB
boot({ data = DATA, saved = kept })
slash("window groups")
assert(AzerothDigestFrame:IsShown() and kept.groupsTab.sort == "trendMonth" and kept.groupsTab.group == "Herbs")
slash(""); assert(not AzerothDigestFrame:IsShown(), "/azdg again closes it")
-- no data: the window says why
boot({ saved = { groups = {} } })
slash(""); assert(AzerothDigestFrame.Status.text:find("no data yet", 1, true))

-- 7b. importing a pasted list into a group, exporting one
local ns = boot({ data = DATA, saved = { groups = { Herbs = { items = { [2589] = true } } } } })
local ids, skipped = ns.ParseItemList("i:2589,i:2592::+12, item:765\n2589 1234;group:Herbs`Classic,p:123 "
	.. "|cff1eff00|Hitem:2447::::::::1:::::|h[Peace Bloom]|h|r https://www.wowhead.com/classic/item=785/mageroyal "
	.. "|cnIQ2:|Hitem:2450|h[Briar thorn]|h|r |Hbattlepet:1|h[A Pet]|h 0")
assert(table.concat(ids, ",") == "2589,2592,765,1234,2447,785,2450", table.concat(ids, ","))
assert(skipped == 4, "group:, p:, the pet's link and 0: " .. skipped)
ids, skipped = ns.ParseItemList("")
assert(#ids == 0 and skipped == 0)
local text, ok = ns.ImportPreview("herbs", { 2589, 2592, 9999 }, 1)
assert(text == "3 items, 2 with history on PvP Horde (skipped 1 that aren't items)\nAdds 2 new to Herbs (1 in it now).", text)
assert(ok == true)
text, ok = ns.ImportPreview("Cloth", { 2592 }, 0)
assert(text == "1 item, 1 with history on PvP Horde\nMakes a new group, Cloth." and ok == true, text)
text, ok = ns.ImportPreview(" ", { 2592 }, 0)
assert(text:find("A group needs a name.", 1, true) and ok == false, text)
text, ok = ns.ImportPreview("Cloth", {}, 2)
assert(text:find("^No items in that") and ok == false, text)
assert(ns.ImportGroup("Cloth", {}) == nil, "nothing to import")
-- in the window: paste, name it, Import
slash("window groups")
click("Import")
local box = AzerothDigestGroupText
assert(box and box:IsShown() and box.Title.text == "Import items" and box.Name.text == "")
assert(box.Preview.text:find("Paste a list of items above.", 1, true) and box.Import.enabled == false)
local edit = box.Area.Edit
edit.text = "i:2592, i:765 i:2589"
edit.scripts.OnTextChanged(edit)
assert(box.Preview.text:find("^3 items, 2 with history") and box.Import.enabled == false, "no name yet")
box.Name.text = "Cloth"
box.Name.scripts.OnTextChanged(box.Name)
assert(box.Import.enabled == true and box.Preview.text:find("Makes a new group, Cloth.", 1, true))
env.chat = {}
box.Import.scripts.OnClick(box.Import, "LeftButton")
assert(said("imported 3 new items into Cloth (3 in it)") and not box:IsShown())
assert(AzerothDigestDB.groups.Cloth.items[765] and AzerothDigestDB.groups.Cloth.items[2592])
assert(groupRows() == "Cloth(3,selected) Herbs(1)", groupRows())
-- into a group that's there: only what's new to it; Enter in the name imports too
slash("group import herbs")
assert(box:IsShown() and box.Name.text == "herbs" and edit.text == "", "opened with the name, emptied")
edit.text = "2589\n2592"
edit.scripts.OnTextChanged(edit)
assert(box.Preview.text:find("Adds 1 new to Herbs (1 in it now).", 1, true), box.Preview.text)
box.Name.scripts.OnEnterPressed(box.Name)
assert(said("imported 1 new item into Herbs (2 in it)") and AzerothDigestDB.groups.Herbs.items[2592])
-- export: the chosen group as TSM's list
click("Export")
assert(box:IsShown() and box.Title.text == "Export Herbs" and edit.text == "i:2589,i:2592", edit.text)
assert(not box.Import:IsShown() and not box.Name:IsShown())
-- pasting what was exported gives the same items
assert(table.concat(ns.ParseItemList(edit.text), ",") == "2589,2592")
slash("group export cloth"); assert(box.Title.text == "Export Cloth" and edit.text == "i:765,i:2589,i:2592", edit.text)
slash("group export Nope"); assert(said("no group called Nope"))
slash("group new import"); assert(said("can't be called import"))
-- starter groups: the bot's, then the digest's; picking one makes it or adds to yours
local withGroups = {}
for k, v in pairs(DATA) do withGroups[k] = v end
withGroups.groups = { { name = "Cloth", items = { 2589, 2592 } }, { name = "Herbs", items = { 765 } }, "junk" }
withGroups.digest = { state = "ok", crafts = { { item = 2996, name = "Bolt of Linen Cloth" } }, materials = {} }
ns = boot({ data = withGroups, saved = { groups = { Herbs = { items = { [2589] = true } } } } })
local names = {}
for _, g in ipairs(ns.StarterChoices()) do names[#names + 1] = g.name .. "=" .. #g.items end
assert(table.concat(names, " ") == "Cloth=2 Herbs=1 My digest's crafts=1", table.concat(names, " "))
slash("window groups")
click("Starter")
local labels = {}
for _, b in ipairs(env.contextMenu.buttons) do labels[#labels + 1] = b.label end
assert(table.concat(labels, ",") == "Cloth (2),Herbs (1),My digest's crafts (1)", table.concat(labels, ","))
env.chat = {}
env.contextMenu.buttons[1].fn()
assert(said("added 2 items to Cloth (2 in it)") and AzerothDigestDB.groups.Cloth.items[2592])
assert(groupRows() == "Cloth(2,selected) Herbs(1)", groupRows())
env.contextMenu.buttons[2].fn()
assert(said("added 1 item to Herbs (2 in it)") and AzerothDigestDB.groups.Herbs.items[765], "merged into yours")
-- no starter groups in the data: says to sync
boot({ data = DATA, saved = { groups = {} } })
slash("window groups")
env.contextMenu = nil
click("Starter")
assert(env.contextMenu == nil and said("no starter groups in the data yet"))
-- Daylight UI's look: its text box for the name
ns = boot({ data = DATA, dui = 13, duiLook = true, saved = { groups = {} } })
ns.ShowGroupText("import", "Mats")
box = AzerothDigestGroupText
assert(box.Name.opts.hint == "A new or existing group" and #env.skinned >= 1)
box.Area.Edit.text = "2589"
box.Area.Edit.scripts.OnTextChanged(box.Area.Edit)
box.Name.text = "Mats2"
box.Name.opts.onChange("Mats2")
assert(box.Preview.text:find("Makes a new group, Mats2.", 1, true))
-- and its menu for the starter groups
ns = boot({ data = withGroups, dui = 13, duiLook = true, saved = { groups = {} } })
ns.ShowStarterMenu(UIParent)
assert(env.menu.owner == UIParent and env.menu.keys[1] == "Cloth" and env.menu.values.Cloth == "Cloth (2)")
env.menu.pick("Cloth")
assert(AzerothDigestDB.groups.Cloth.items[2589])

-- 7c. the post planner beside the auction house
-- Every frame that hears an event gets it, as in the game.
local function fire(event, ...)
	for _, w in ipairs(env.widgets) do
		if w.events[event] and w.scripts.OnEvent then w.scripts.OnEvent(w, event, ...) end
	end
end
ns = boot({ data = DATA, saved = { groups = { Herbs = { items = { [2589] = true, [2592] = true } } } } })
-- the price rule, Linen Cloth: usual is the 7-day median (100), raised to the floor, 90% of the 30-day (126)
local p = ns.PlanPrice(2589, nil)
assert(p.usual == 126 and p.floor == 126 and p.cap == 189 and p.price == 126 and not p.hold, p.price)
assert(ns.PlanPrice(2589, { quantity = 0 }).why == "None listed: the usual price")
assert(ns.PlanPrice(2589, { cheapest = 150, quantity = 4 }).price == 149, "1c under")
p = ns.PlanPrice(2589, { cheapest = 120, quantity = 4 })
assert(p.price == 126 and p.hold, "under the floor: hold, or the usual price")
assert(ns.PlanPrice(2589, { cheapest = 300, quantity = 4 }).price == 189, "capped")
assert(ns.PlanPrice(2589, { cheapest = 110, mine = true, quantity = 4 }).price == 110, "yours: the same")
p = ns.PlanPrice(2592, nil)
assert(p.usual == 412 and p.floor == 387 and p.cap == 618, "a 7-day median above the floor stays")
assert(ns.PlanPrice(3820, nil) == nil and ns.PlanPrice(1, nil) == nil, "no history, no plan")
assert(p.operation == "Default" and not p.group and ns.OperationLines(p) == nil, "Default, nothing to say")

-- 7b2. operations: Default has the rule above; a group's own operation prices its items
assert(AzerothDigestDB.operations.Default.floorPct == 90 and AzerothDigestDB.operations.Default.capPct == 150)
assert(ns.NewOperation("Cheap mats") == "Cheap mats")
assert(select(2, ns.NewOperation("cheap MATS")) == "there's already an operation called Cheap mats")
assert(select(2, ns.NewOperation(" ")) == "an operation needs a name")
assert(select(2, ns.RenameOperation("default", "X")) == "Default can't be renamed")
assert(select(2, ns.DeleteOperation("Default")) == "Default can't be deleted")
assert(ns.SetGroupOperation("herbs", "cheap mats") == "Cheap mats" and AzerothDigestDB.groups.Herbs.operation == "Cheap mats")
assert(select(2, ns.SetGroupOperation("Herbs", "Nope")) == "no operation called Nope")
-- a floor in copper: Linen Cloth's 126 goes up to 200, the cap with it
assert(ns.SetOperationField("Cheap mats", "floorMin", 200))
p = ns.PlanPrice(2589, nil)
assert(p.floor == 200 and p.usual == 200 and p.cap == 300 and p.operation == "Cheap mats" and p.group == "Herbs")
assert(ns.OperationLines(p) == "Operation: Cheap mats (group Herbs)")
-- bad values are refused
assert(select(2, ns.SetOperationField("Cheap mats", "capPct", 50)) == "cap, % of the usual price must be from 100 to 1000")
assert(not ns.SetOperationField("Cheap mats", "floorPct", 12.5) and not ns.SetOperationField("Cheap mats", "under", "x"))
assert(not ns.SetOperationField("Cheap mats", "nope", 1) and AzerothDigestDB.operations["Cheap mats"].capPct == 150)
-- under the floor: post at the floor instead of holding; nobody selling: the cap
ns.SetOperationField("Cheap mats", "under", "floor")
p = ns.PlanPrice(2589, { cheapest = 120, quantity = 4 })
assert(p.price == 200 and not p.hold and p.why == "The cheapest is under your floor: the floor", p.why)
ns.SetOperationField("Cheap mats", "none", "cap")
p = ns.PlanPrice(2589, { quantity = 0 })
assert(p.price == 300 and p.why == "None listed: the cap")
-- the undercut, and the 30-day median as the usual price
ns.SetOperationField("Cheap mats", "floorMin", 0)
ns.SetOperationField("Cheap mats", "undercut", 5)
p = ns.PlanPrice(2589, { cheapest = 150, quantity = 4 })
assert(p.price == 145 and p.why == "$5 under the cheapest", p.why)
ns.SetOperationField("Cheap mats", "basis", "month")
assert(ns.PlanPrice(2589, nil).usual == 140)
ns.SetOperationField("Cheap mats", "capPct", 200)
p = ns.PlanPrice(2589, { cheapest = 900, quantity = 4 })
assert(p.price == 280 and p.why == "The cheapest is far above usual: 200% of the usual price", p.why)
-- a rule it lacks (saved before the rule was added) is Default's
AzerothDigestDB.operations["Cheap mats"].capPct = nil
assert(ns.OperationRules("Cheap mats").capPct == 150)
-- an item in two groups: the first by name with an operation, and a warning
ns.NewGroup("Alchemy"); ns.ChangeGroupItems("Alchemy", { 2589 })
ns.NewOperation("Pots"); ns.SetGroupOperation("Alchemy", "Pots")
local _, opName, from, otherGroup, otherOp = ns.OperationFor(2589)
assert(opName == "Pots" and from == "Alchemy" and otherGroup == "Herbs" and otherOp == "Cheap mats")
local opLine, warning = ns.OperationLines(ns.PlanPrice(2589, nil))
assert(opLine == "Operation: Pots (group Alchemy)" and warning == "It is also in Herbs, which uses Cheap mats", warning)
-- a group on Default doesn't count
ns.SetGroupOperation("Alchemy", "default")
assert(AzerothDigestDB.groups.Alchemy.operation == nil)
_, opName, from, otherGroup = ns.OperationFor(2589)
assert(opName == "Cheap mats" and from == "Herbs" and otherGroup == nil)
-- a new one copies another's rules
assert(ns.NewOperation("Mats 2", "Cheap mats") and ns.OperationRules("Mats 2").undercut == 5)
assert(ns.OperationRules("Pots").undercut == 1, "Default's, without one to copy")
-- /azdg op: the list, with the groups on each, and one's rules
slash("op")
assert(said("operations:") and said("  Default - Alchemy") and said("  Cheap mats - Herbs") and said("  Pots"))
slash("op cheap mats")
assert(said("Cheap mats, used by Herbs") and said("  Usual price: the 30-day median") and said("  Undercut by: 5c"))
slash("op nope"); assert(said("no operation called nope"))
-- renamed, its groups follow; deleted, they go back to Default
assert(ns.RenameOperation("Cheap mats", "Mats") == "Mats" and AzerothDigestDB.groups.Herbs.operation == "Mats")
assert(ns.DeleteOperation("mats") == "Mats" and AzerothDigestDB.groups.Herbs.operation == nil)
assert(select(2, ns.OperationFor(2589)) == "Default")
ns.DeleteOperation("Pots"); ns.DeleteOperation("Mats 2"); ns.DeleteGroup("Alchemy")
assert(#ns.OperationNames() == 1)
-- money typed in, and shown for typing
assert(ns.ParseMoney("1g 20s 5c") == 12005 and ns.ParseMoney("20S") == 2000 and ns.ParseMoney("125") == 125)
assert(ns.ParseMoney("3g5c") == 30005 and ns.ParseMoney("") == nil and ns.ParseMoney("1x") == nil)
assert(ns.ParseMoney("5c1g") == nil, "gold, silver, copper in that order")
assert(ns.PlainMoney(12005) == "1g 20s 5c" and ns.PlainMoney(0) == "0c" and ns.PlainMoney(30000) == "3g")
-- your bags: grouped, unbound items, counted across stacks
env.bags = { [0] = { { itemID = 2589, stackCount = 20 }, { itemID = 2589, stackCount = 5 }, false,
	{ itemID = 765, stackCount = 3 } }, [1] = { { itemID = 2592, stackCount = 2 }, { itemID = 2592, isBound = true } } }
local postable = ns.PostableItems()
assert(postable[2589] == 25 and postable[2592] == 2 and postable[765] == nil, "grouped and unbound only")
slash("planner"); assert(said("open the auction house first"))
-- the auction house opens: the panel beside it
AuctionHouseFrame = widget("Frame")
fire("AUCTION_HOUSE_SHOW")
local planner = AzerothDigestPlanner
assert(planner and planner:IsShown() and planner.parent == UIParent, "its own window, beside the game's")
local plist
for _, w in ipairs(env.widgets) do if w.template == "WowScrollBoxList" and w.parent == planner then plist = w end end
local function plannerRow(i)
	local c, out = plist.rows[i].cells, {}
	for j = 1, 5 do out[j] = c[j].text end
	return table.concat(out, "|")
end
assert(#plist.rows == 2 and plannerRow(1) == "item 2592|2|2||$412" and plannerRow(2) == "Linen Cloth|25|25||$126",
	plannerRow(1) .. " " .. plannerRow(2))
assert(find("2 items, 0 scanned", "FontString"))
-- how many to post: all of it by Default. Your auctions were asked for as it opened, with nothing else asking.
assert(env.ownedQueries == 1, "your auctions asked for")
ns.NewOperation("Stock"); ns.SetOperationField("Stock", "keep", 5); ns.SetOperationField("Stock", "postCap", 30)
assert(not ns.SetOperationField("Stock", "keep", -1) and not ns.SetOperationField("Stock", "postCap", 1.5))
ns.SetGroupOperation("Herbs", "Stock")
-- at most 30 up needs yours, not read yet: waiting
assert(plannerRow(1) == "item 2592|2|0||$412" and plannerRow(2) == "Linen Cloth|25|...||$126", plannerRow(2))
-- read (whoever asked): 12 Linen Cloth up, and a sold lot that isn't any more. 25, less 5 kept, and 18 more of 30.
env.owned = { { itemKey = { itemID = 2589 }, quantity = 8, status = 0 }, { itemKey = { itemID = 2589 }, quantity = 4 },
	{ itemKey = { itemID = 2589 }, quantity = 6, status = 1 } }
fire("OWNED_AUCTIONS_UPDATED")
assert(ns.Auction.Owned(2589) == 12 and ns.Auction.Owned(2592) == 0)
assert(plannerRow(2) == "Linen Cloth|25|18||$126" and plannerRow(1) == "item 2592|2|0||$412", plannerRow(2))
assert(same(plist.rows[1].cells[3].color, ns.UI.Color("off")), "none to post: greyed")
GameTooltip.lines = {}
plist.rows[2].scripts.OnEnter(plist.rows[2])
assert(table.concat(GameTooltip.lines, "|"):find("Post 18 of 25: keeping 5, 12 of at most 30 up", 1, true))
-- posting or cancelling one asks again
fire("AUCTION_HOUSE_AUCTION_CREATED", 99)
assert(env.ownedQueries == 2, "asked again")
assert(ns.PlanQuantity(10, { keep = 0, postCap = 0 }, nil).post == 10 and not ns.PlanQuantity(10, { keep = 0, postCap = 0 }).why)
assert(ns.PlanQuantity(3, { keep = 5, postCap = 0 }).post == 0)
ns.SetGroupOperation("Herbs", "Default"); ns.DeleteOperation("Stock")
env.owned = {}; fire("OWNED_AUCTIONS_UPDATED")
assert(plannerRow(2) == "Linen Cloth|25|25||$126", plannerRow(2))
-- Scan: one search at a time, waiting for the throttle
env.throttleReady = false
click("Scan")
assert(#env.searches == 0 and plannerRow(1):find("|%.%.%.|") and plannerRow(2):find("|%.%.%.|"), "both waiting")
env.throttleReady = true
fire("AUCTION_HOUSE_THROTTLED_SYSTEM_READY")
assert(#env.searches == 1 and env.searches[1].id == 2592 and env.searches[1].separate == true)
-- 2592 is an item (its auctions priced by the stack); then Linen Cloth's search goes
env.auctions[2592] = { { buyoutAmount = 900, quantity = 2 }, { bidAmount = 10, quantity = 1 } }
fire("ITEM_SEARCH_RESULTS_UPDATED", { itemID = 2592 })
assert(plannerRow(1) == "item 2592|2|2|$450|$449", plannerRow(1))
assert(#env.searches == 2 and env.searches[2].id == 2589)
-- results for another item don't count for it
fire("COMMODITY_SEARCH_RESULTS_UPDATED", 765)
assert(plannerRow(2):find("|%.%.%.|"), "still waiting")
env.commodities[2589] = { { unitPrice = 150, quantity = 10 }, { unitPrice = 120, quantity = 3, containsOwnerItem = true },
	{ unitPrice = 120, quantity = 1 } }
fire("COMMODITY_SEARCH_RESULTS_UPDATED", 2589)
assert(plannerRow(2) == "Linen Cloth|25|25|$120 (yours)|$120", plannerRow(2))
assert(find("2 items, 2 scanned", "FontString"))
-- Scan again only searches what isn't scanned; a click on a row searches it again, and no answer gives up
click("Scan"); assert(#env.searches == 2)
plist.rows[2].scripts.OnClick(plist.rows[2])
assert(#env.searches == 3 and plannerRow(2):find("|%.%.%.|"))
for _, fn in ipairs(env.timers) do fn() end
assert(plannerRow(2) == "Linen Cloth|25|25|$120 (yours)|$120", "timed out: the last result stays")
-- under the floor: hold, in the warning color
env.commodities[2589] = { { unitPrice = 100, quantity = 10 } }
plist.rows[2].scripts.OnClick(plist.rows[2])
fire("COMMODITY_SEARCH_RESULTS_UPDATED", 2589)
assert(plannerRow(2) == "Linen Cloth|25|25|$100|$126" and same(plist.rows[2].cells[5].color, { 1, 0.6, 0.2 }))
-- the hover: the usual price, floor and cap, not why (the orange price says hold); the bags changing lists them again
GameTooltip.lines = {}
plist.rows[2].scripts.OnEnter(plist.rows[2])
local tip = table.concat(GameTooltip.lines, "|")
assert(tip:find("Floor=$126", 1, true) and not tip:find("under your floor", 1, true), tip)
env.bags[0] = {}
fire("BAG_UPDATE_DELAYED")
assert(#plist.rows == 1 and find("1 item, 1 scanned", "FontString"))
-- closed: it stays closed next time, with a button to open it
planner:Hide()
assert(AzerothDigestDB.planner.hidden and find("Planner", "Button"):IsShown())
fire("AUCTION_HOUSE_CLOSED")
assert(not planner:IsShown() and not find("Planner", "Button"):IsShown(), "gone with the auction house")
fire("AUCTION_HOUSE_SHOW")
assert(not planner:IsShown() and find("Planner", "Button"):IsShown())
click("Planner")
assert(planner:IsShown() and not AzerothDigestDB.planner.hidden and not find("Planner", "Button"):IsShown())
assert(find("1 item, 0 scanned", "FontString"), "a new visit scans again")
slash("planner"); assert(not planner:IsShown())
-- closing the auction house doesn't count as closing the panel
slash("planner")
fire("AUCTION_HOUSE_CLOSED")
assert(not planner:IsShown() and not AzerothDigestDB.planner.hidden)

-- 7d. Daylight UI's auction house: our prices on its Sell tab, the planner beside its window
local decided -- what Daylight UI's own Decide gives, a fresh copy each time
local dlSell = {
	Decide = function()
		local d = {}
		for k, v in pairs(decided) do d[k] = v end
		return d
	end,
	WhyOf = function() return "Theirs." end,
	Amount = function(r) return r.have end,
	Kind = function(_, classID) return classID == 4 and "item" or "commodity" end,
}
local dlPost = { Round = function(c, kind, down)
	local step = kind == "item" and 100 or 1
	return (down and math.floor(c / step) or math.ceil(c / step)) * step
end }
boot({ data = DATA, dui = 13, ahModule = { SellPage = dlSell, Post = dlPost },
	saved = { groups = { Herbs = { items = { [2589] = true } } } } })
-- Linen Cloth: usual 126, floor 126, cap 189
local r = { key = "2589", itemID = 2589, classID = 7 }
decided = { fresh = true, none = true, hint = "no price yet: you set it" }
r.d = dlSell.Decide(r)
assert(r.d.unit == 126 and r.d.azdg == "none" and r.d.hint == "no one else selling: AZDG usual", "no one selling")
assert(dlSell.WhyOf(r) == "|cffffcc00None listed|r: usual $126 · floor $126", dlSell.WhyOf(r))
decided = { fresh = true, lowest = 120, unit = 119, hint = "1c under the cheapest" }
r.d = dlSell.Decide(r)
assert(r.d.unit == 126 and r.d.far and r.d.azdg == "floor" and r.d.hint == "under AZDG floor: hold?",
	"under the floor: the usual price, to hold")

assert(dlSell.WhyOf(r) == "|cffff4040Hold|r: cheapest $120 < floor $126 · usual $126", dlSell.WhyOf(r))
decided = { fresh = true, lowest = 400, unit = 399 }
r.d = dlSell.Decide(r)
assert(r.d.unit == 189 and r.d.azdg == "cap" and not r.d.far and r.d.hint == "far above usual: AZDG cap",
	"far above: the cap")
assert(dlSell.WhyOf(r) == "|cffffcc00Capped|r: cheapest $400 > cap $189 · usual $126", dlSell.WhyOf(r))
decided = { fresh = true, lowest = 150, unit = 149, hint = "1c under the cheapest" }
r.d = dlSell.Decide(r)
assert(r.d.unit == 149 and not r.d.azdg and r.d.hint == "1c under the cheapest", "its undercut stands")
assert(dlSell.WhyOf(r) == "|cff33dd33Good|r: $1 under $150 · usual $126 · floor $126", dlSell.WhyOf(r))
decided = { fresh = true, lowest = 150, unit = 150 }
r.d = dlSell.Decide(r)
assert(dlSell.WhyOf(r) == "|cff33dd33Good|r: matches $150 · usual $126 · floor $126", dlSell.WhyOf(r))
dlSell.edit = { unit = 500 }
assert(dlSell.WhyOf(r) == "Theirs.", "a typed price is the player's")
dlSell.edit = nil
-- a group's operation: the floor instead of holding, the cap with no one selling, and it's named
local ops = AzerothDigestDB.operations
ops.Mats = { floorPct = 50, floorMin = 130, capPct = 200, under = "floor", none = "cap" }
AzerothDigestDB.groups.Herbs.operation = "Mats"
-- Linen Cloth: floor 130 (50% of 140 is 70, at least 130), usual 130, cap 260
decided = { fresh = true, lowest = 120, unit = 119 }
r.d = dlSell.Decide(r)
assert(r.d.unit == 130 and r.d.azdg == "floor" and not r.d.far and r.d.hint == "under AZDG floor: at floor")
assert(dlSell.WhyOf(r) == "|cffffcc00At floor|r: cheapest $120 < floor $130 (min) · usual $130 · Mats", dlSell.WhyOf(r))
decided = { fresh = true, none = true }
r.d = dlSell.Decide(r)
assert(r.d.unit == 260 and r.d.hint == "no one else selling: AZDG cap")
assert(dlSell.WhyOf(r) == "|cffffcc00None listed|r: cap $260 · usual $130 · Mats", dlSell.WhyOf(r))
AzerothDigestDB.groups.Herbs.operation, ops.Mats = nil, nil
-- left alone: before the search, yours, failed, a random-suffix variant, no history
for _, case in ipairs({
	{ r = r, d = { saved = "2 h", unit = 100 }, unit = 100 },
	{ r = r, d = { fresh = true, mine = true, unit = 100 }, unit = 100 },
	{ r = r, d = { fresh = true, failed = true } },
	{ r = { key = "2589:1234", itemID = 2589 }, d = { fresh = true, none = true } },
	{ r = { key = "3820", itemID = 3820 }, d = { fresh = true, none = true } },
}) do
	decided = case.d
	local d = dlSell.Decide(case.r)
	assert(d.unit == case.unit and not d.azdg, case.r.key)
end
-- gear goes in whole silver, as Daylight UI rounds it
decided = { fresh = true, none = true }
assert(dlSell.Decide({ key = "2592", itemID = 2592, classID = 4 }).unit == 500)
-- the planner: beside Daylight UI's window, closed there until opened; beside the game's when swapped
env.bags = { [0] = { { itemID = 2589, stackCount = 5 } } }
AuctionHouseFrame = widget("Frame")
DaylightUIAuctionHouse = widget("Frame", UIParent)
env.daylightFrames = { [DaylightUIAuctionHouse] = true }
fire("AUCTION_HOUSE_SHOW")
planner = AzerothDigestPlanner
local function dockedTo() return planner.dockedTo end
planner.SetPoint = function(self, _, rel) self.dockedTo = rel end
fire("AUCTION_HOUSE_CLOSED"); fire("AUCTION_HOUSE_SHOW")
assert(dockedTo() == DaylightUIAuctionHouse and not planner:IsShown() and find("Planner", "Button"):IsShown(),
	"closed beside Daylight UI's: its Sell tab has the prices")
click("Planner")
assert(planner:IsShown() and AzerothDigestDB.planner.daylightOpen == true)
local holder = DaylightUIAuctionHouse.holder
DaylightUIAuctionHouse:Hide(); holder.scripts.OnHide(holder)
assert(dockedTo() == AuctionHouseFrame and planner:IsShown(), "swapped for the game's: there, open")
planner:Hide()
assert(AzerothDigestDB.planner.hidden and AzerothDigestDB.planner.daylightOpen, "closed beside the game's only")
DaylightUIAuctionHouse:Show(); holder.scripts.OnShow(holder)
assert(dockedTo() == DaylightUIAuctionHouse and planner:IsShown(), "back beside Daylight UI's, open there")
DaylightUIAuctionHouse = nil
-- how many its Sell tab starts at: its own, unless keep or at most up is set; then what they leave, and why
local q = { key = "2589", itemID = 2589, classID = 7, have = 30, d = {} }
assert(dlSell.Amount(q) == 30 and not q.azdgQuantity and dlSell.WhyOf(q) == "Theirs.", "Default: its own")
ops.Mats = { keep = 10 }
AzerothDigestDB.groups.Herbs.operation = "Mats"
assert(dlSell.Amount(q) == 20 and dlSell.WhyOf(q) == "Theirs. Post 20 of 30: keeping 10.", dlSell.WhyOf(q))
decided = { fresh = true, lowest = 150, unit = 149 }
q.d = dlSell.Decide(q)
assert(dlSell.WhyOf(q) == "|cff33dd33Good|r: $1 under $150 · usual $126 · floor $126 · Mats · Post 20 of 30: keeping 10",
	dlSell.WhyOf(q))
q.d = {}
dlSell.edit = { qty = 5 }
assert(dlSell.WhyOf(q) == "Theirs.", "an amount typed is the player's")
dlSell.edit = nil
-- at most 25 up: before your auctions are read, its own; then 8 up leaves 17
ops.Mats.postCap = 25
env.owned = {}
fire("AUCTION_HOUSE_CLOSED"); fire("AUCTION_HOUSE_SHOW")
assert(dlSell.Amount(q) == 30, "not read yet: its own")
-- read by Daylight UI on the same event, before ours hears it: read then
env.owned = { { itemKey = { itemID = 2589 }, quantity = 8 } }
assert(dlSell.Amount(q) == 17 and dlSell.WhyOf(q) == "Theirs. Post 17 of 30: keeping 10, 8 of at most 25 up.",
	dlSell.WhyOf(q))
AzerothDigestDB.groups.Herbs.operation, ops.Mats, env.owned = nil, nil, {}
-- without its auction house module: no wrap, and nothing breaks
boot({ data = DATA, dui = 13 })

-- 7e. the ledger: posts and cancels as the auction house takes them, sales, buys and expiries from mail
ns = boot({ data = DATA, saved = { groups = {} } })
env.names[2592] = "Wool Cloth"
C_AuctionHouse.PostCommodity({ itemID = 2589 }, 1, 20, 130)
fire("AUCTION_HOUSE_AUCTION_CREATED", 1)
local L = AzerothDigestDB.ledger.entries
assert(#L == 1 and L[1].kind == "posted" and L[1].item == 2589 and L[1].count == 20 and L[1].unit == 130)
assert(L[1].total == 2600 and L[1].name == "Linen Cloth" and L[1].char == "Shuggie-Forever" and L[1].t == env.now)
-- refused, then one the auction house never answered in time: neither went up
C_AuctionHouse.PostItem({ itemID = 2592 }, 1, 2, 800, 900)
fire("AUCTION_HOUSE_SHOW_ERROR", 1)
fire("AUCTION_HOUSE_AUCTION_CREATED", 2)
assert(#L == 1, "refused: not posted")
C_AuctionHouse.PostItem({ itemID = 2592 }, 1, 2, nil, 900)
env.clock = env.clock + 60
fire("AUCTION_HOUSE_AUCTION_CREATED", 3)
assert(#L == 1, "too long ago to be this one")
-- an item's post: its buyout is the lot's
C_AuctionHouse.PostItem({ itemID = 2592 }, 1, 2, nil, 900)
fire("AUCTION_HOUSE_AUCTION_CREATED", 4)
assert(#L == 2 and L[2].unit == 450 and L[2].count == 2 and L[2].total == 900)
-- cancels, at the owned auction's price: a commodity's buyout is each, an item's the lot
env.owned = { { auctionID = 7, itemKey = { itemID = 2589 }, quantity = 20, buyoutAmount = 130 },
	{ auctionID = 8, itemKey = { itemID = 2592 }, quantity = 2, buyoutAmount = 900 } }
C_AuctionHouse.CancelAuction(7); C_AuctionHouse.CancelAuction(8)
fire("AUCTION_CANCELED", 8); fire("AUCTION_CANCELED", 7); fire("AUCTION_CANCELED", 9)
assert(#L == 4 and L[3].kind == "cancelled" and L[3].item == 2592 and L[3].unit == 450)
assert(L[4].item == 2589 and L[4].unit == 130 and L[4].total == 2600)
-- mail: a sale, a purchase, an expiry, and mail that isn't the auction house's
env.now = 10 * 86400
local function sale(daysLeft)
	return { sender = "Auction House", subject = "Auction successful: Linen Cloth", money = 2470, daysLeft = daysLeft,
		invoice = { type = "seller", name = "Linen Cloth", buyer = "Bob", bid = 2600, cut = 130, count = 20 } }
end
env.inbox = {
	sale(29.5),
	{ sender = "Auction House", subject = "Auction won: Wool Cloth", money = 0, daysLeft = 29.9,
		invoice = { type = "buyer", name = "Wool Cloth", bid = 1000, count = 5 }, items = { { name = "Wool Cloth", id = 2592, count = 5 } } },
	{ sender = "Auction House", subject = "Auction expired: Wool Cloth", money = 0, daysLeft = 29,
		items = { { name = "Wool Cloth", id = 2592, count = 1 }, { name = "Wool Cloth", id = 2592, count = 1 } } },
	{ sender = "Bob", subject = "hi", money = 0, daysLeft = 3 },
}
fire("MAIL_INBOX_UPDATE")
assert(#L == 7, #L)
local soldE, boughtE, expiredE = L[5], L[6], L[7]
assert(soldE.kind == "sold" and soldE.item == 2589 and soldE.unit == 130 and soldE.total == 2600 and soldE.cut == 130)
assert(soldE.t == 10 * 86400 - 43200, "when it was sent: " .. soldE.t)
assert(boughtE.kind == "bought" and boughtE.item == 2592 and boughtE.count == 5 and boughtE.unit == 200)
assert(expiredE.kind == "expired" and expiredE.item == 2592 and expiredE.count == 2 and expiredE.name == "Wool Cloth")
-- the same mail seen again a little later: not again
env.now = env.now + 120
for _, m in ipairs(env.inbox) do m.daysLeft = m.daysLeft - 120 / 86400 end
fire("MAIL_INBOX_UPDATE")
assert(#L == 7, "each mail once")
-- the same sale again, sent hours later: another one
table.insert(env.inbox, sale(30))
fire("MAIL_INBOX_UPDATE")
assert(#L == 8 and L[8].kind == "sold")
-- an item's totals; /azdg ledger
local t = ns.LedgerTotals(2589)
assert(t.sold.count == 40 and t.sold.total == 5200 and t.sold.net == 4940 and t.bought.count == 0)
t = ns.LedgerTotals(2592)
assert(t.bought.count == 5 and t.bought.total == 1000)
slash("ledger"); assert(said("8 entries, the newest"), env.chat[1])
-- the Ledger tab: newest first, what it all adds up to; picked by kind
slash("window ledger")
-- the tab's lists: the entries', then the items'
local llist, ilist
for _, w in ipairs(env.widgets) do
	if w.template == "WowScrollBoxList" then
		if llist then ilist = w else llist = w end
	end
end
assert(#llist.rows == 8 and llist.rows[1].cells[2].text == "Sold" and llist.rows[1].cells[3].text == "Linen Cloth")
assert(llist.rows[1].cells[5].text == "$130" and llist.rows[1].cells[6].text == "$2600")
assert(find("8 entries, sold $4940 after a $260 cut, bought $1000", "FontString"))
GameTooltip.lines = {}
llist.rows[1].scripts.OnEnter(llist.rows[1])
assert(table.concat(GameTooltip.lines, "|"):find("Sold 40=$123 each after the cut", 1, true), table.concat(GameTooltip.lines, "|"))
AzerothDigestDB.ledgerTab.kind = "bought"
slash("window ledger")
assert(#llist.rows == 1 and llist.rows[1].cells[2].text == "Bought" and find("1 entry, bought $1000", "FontString"))
llist.rows[1].scripts.OnEnter(llist.rows[1])
AzerothDigestDB.ledgerTab.kind = "all"
-- summed up by item: name-only entries join their item's; profit is the sales less what that many cost
local S = ns.LedgerSummary({
	{ kind = "bought", item = 2592, name = "Wool Cloth", count = 10, total = 1000 },
	{ kind = "sold", name = "Wool Cloth", count = 4, total = 1000, cut = 50 },
	{ kind = "expired", item = 2592, count = 1 },
	{ kind = "posted", item = 2592, count = 5, total = 1250 },
	{ kind = "sold", item = 2589, count = 2, total = 300, cut = 15 },
	{ kind = "sold", name = "Mystery Meat", count = 1, total = 100, cut = 5 },
})
assert(#S == 3, #S)
local wool, linen, meat = S[1], S[2], S[3]
assert(wool.key == 2592 and wool.sold == 4 and wool.soldNet == 950 and wool.soldEach == 237 and wool.boughtEach == 100)
assert(wool.margin == 137 and wool.profit == 950 - 400 and wool.sells == 0.8 and wool.posted == 5 and wool.expired == 1)
assert(linen.profit == 285 and linen.margin == nil and linen.boughtEach == nil, "farmed: all its sales")
assert(meat.key == "Mystery Meat" and meat.item == nil and meat.profit == 95)
-- over the last 30 days, day by day: in less out, added up; nothing for a ledger with no sales or purchases
local today = env.now - (os.date("*t", env.now).hour * 3600 + os.date("*t", env.now).min * 60 + os.date("*t", env.now).sec)
local D = ns.LedgerDaily({
	{ kind = "bought", t = today - 3 * 86400, total = 1000 },
	{ kind = "sold", t = today - 86400 + 60, total = 800, cut = 40 },
	{ kind = "sold", t = today + 60, total = 600, cut = 30 },
	{ kind = "sold", t = today - 40 * 86400, total = 999 },
	{ kind = "posted", t = today, total = 5 },
}, env.now)
assert(D.from == today - 30 * 86400 and D.values[0] == 0 and D.values[26] == 0 and D.values[27] == -1000)
assert(D.values[29] == -240 and D.values[30] == 330 and D.days[30].sold == 570, tostring(D.values[30]))
assert(next(ns.LedgerDaily({ { kind = "posted", t = today, total = 5 } }, env.now).values) == nil)
-- the By item view: sorted by profit, best first; click a column to sort by it
AzerothDigestDB.ledgerTab.view = "items"
slash("window ledger")
assert(#ilist.rows == 2 and ilist.rows[1].cells[1].text == "Linen Cloth" and ilist.rows[1].cells[7].text == "$4940")
assert(ilist.rows[2].cells[1].text == "Wool Cloth" and ilist.rows[2].cells[5].text == "$200" and ilist.rows[2].cells[7].text == "")
assert(ilist.rows[2].cells[8].text == "0%", "two expired, none sold")
assert(find("2 items, profit $4940, sold $4940 after a $260 cut, bought $1000", "FontString"))
assert(find("Every item shown: gold in less gold out, last 30 days (click an item to chart it alone)", "FontString"))
local boughtHeader = find("Bought", "Button")
boughtHeader.scripts.OnClick(boughtHeader)
assert(ilist.rows[1].cells[1].text == "Wool Cloth" and AzerothDigestDB.ledgerTab.sort == "bought")
-- click an item to chart it alone, again for every item
ilist.rows[1].scripts.OnClick(ilist.rows[1], "LeftButton")
assert(find("Wool Cloth: gold in less gold out, last 30 days", "FontString") and ilist.rows[1].Picked.shown)
ilist.rows[1].scripts.OnClick(ilist.rows[1], "LeftButton")
assert(find("Every item shown: gold in less gold out, last 30 days (click an item to chart it alone)", "FontString"))
-- by character and period, both views
L[1].char = "Alt-Forever"
AzerothDigestDB.ledgerTab.char = "Alt-Forever"
slash("window ledger")
assert(#ilist.rows == 1 and ilist.rows[1].cells[1].text == "Linen Cloth" and ilist.rows[1].cells[2].text == "")
AzerothDigestDB.ledgerTab.view, AzerothDigestDB.ledgerTab.char = "entries", "Nobody-Forever"
slash("window ledger")
assert(#llist.rows == 8, "a character not in the ledger: all of them")
AzerothDigestDB.ledgerTab.period = "day"
slash("window ledger")
assert(#llist.rows == 7 and llist.rows[7].cells[2].text ~= "Expired", "the expiry was sent over a day ago")
AzerothDigestDB.ledgerTab.period, AzerothDigestDB.ledgerTab.char = "all", "all"
-- and it's kept: a reload has it
local keptLedger = AzerothDigestDB
boot({ data = DATA, saved = keptLedger })
assert(#AzerothDigestDB.ledger.entries == 8)
boot({ data = DATA, saved = { groups = {} } })
slash("window ledger")
local emptyText
for _, w in ipairs(env.widgets) do
	if w.kind == "FontString" and type(w.text) == "string" and w.text:find("^Nothing yet%.") then emptyText = w end
end
assert(emptyText and find("0 entries", "FontString"), "an empty ledger says how it fills")

-- 8. the Trends tab
boot({ data = DATA, saved = { groups = { Herbs = { items = { [2589] = true, [2592] = true } } } } })
slash("window trends")
assert(AzerothDigestFrame.selectedTab == 2, "on Trends")
local function shown(kind)
	local out = {}
	for _, w in ipairs(env.widgets) do
		if w.kind == kind and w:IsVisible() then out[#out + 1] = w end
	end
	return out
end
local function trendsList()
	for _, w in ipairs(env.widgets) do
		if w.view and w:IsVisible() and w.rows then
			local ids = {}
			for i, row in ipairs(w.rows) do ids[i] = row.item.id .. (row.Picked.shown and "*" or "") end
			return table.concat(ids, " "), w
		end
	end
end
-- every item with a 30-day median, biggest 30-day trend first, no trend last; the top one charted
assert(trendsList() == "2589* 2592", trendsList())
assert(find("2 items", "FontString"), "the count")
-- the search, by name: the first one asks for every name, since only loaded names match
local searchBox
for _, w in ipairs(env.widgets) do if w.template == "SearchBoxTemplate" then searchBox = w end end
env.requested = {}
searchBox:SetText(" LINEN"); searchBox.scripts.OnTextChanged(searchBox)
assert(trendsList() == "2589*" and env.requested[2592] and find("1 of 2 items", "FontString"), trendsList())
-- the game's cache drops Linen Cloth's name as others load: it stays found, and the next key asks for no names again
env.names[2589], env.requested = nil, {}
searchBox:SetText(" LINE"); searchBox.scripts.OnTextChanged(searchBox)
fire("ITEM_DATA_LOAD_RESULT", 2592, true)
assert(trendsList() == "2589*" and next(env.requested) == nil, trendsList())
env.names[2589] = "Linen Cloth"
searchBox:SetText(""); searchBox.scripts.OnTextChanged(searchBox)
assert(trendsList() == "2589* 2592" and find("2 items", "FontString"), "cleared")
local title = find("Linen Cloth  ·  30-day median $140  ·  |cfff2594d-20%|r", "FontString")
assert(title and title:IsVisible(), "the title names the item, its median and trend")
assert(find("Last 24 hours", "FontString"):IsVisible() and find("30-day median", "FontString"):IsVisible())
assert(find("Jan 2", "FontString"):IsVisible(), "dates from dailyFrom")
-- 3 axis lines and the median; days 0 and 2 have a gap between them, and day 29 none, so nothing joins
assert(#shown("Line") == 4, #shown("Line"))
-- hovering a day: its date and price
local function hover(slot)
	for _, w in ipairs(env.widgets) do
		if w.slot == slot and w:IsVisible() then
			GameTooltip.lines = {}
			w.scripts.OnEnter(w)
			return table.concat(GameTooltip.lines, " | ")
		end
	end
end
assert(hover(2) == "Jan 4 | $150", hover(2))
assert(hover(1) == "Jan 3 | no price that day", hover(1))
assert(hover(30) == "Last 24 hours | $112", hover(30))
-- another item: no daily prices
local _, box = trendsList()
box.rows[2].scripts.OnClick(box.rows[2], "LeftButton")
assert(trendsList() == "2589 2592*" and find("No daily prices for this item yet."):IsVisible())
assert(AzerothDigestDB.trendsTab.item == 2592)
-- a group: its items against their medians, averaged
local dropdown
for _, w in ipairs(env.widgets) do if w.menu then dropdown = w end end
local radios = {}
dropdown.menu(dropdown, { CreateRadio = function(_, text, isSelected, select)
	radios[text] = { on = isSelected, pick = select }
end })
assert(radios["All items"].on() and not radios.Herbs.on())
radios.Herbs.pick()
assert(trendsList() == "2589 2592", "Herbs' items, none picked")
assert(find("Herbs: its items against their 30-day medians"):IsVisible())
assert(hover(0) == "Jan 2 | -7% | the average of 1 of 1 items", hover(0))
assert(hover(30) == "Last 24 hours | -20% | the average of 1 of 1 items", hover(30))
assert(not find("Whole group", "Button"):IsShown(), "no Whole group while it's charted")
_, box = trendsList()
box.rows[1].scripts.OnClick(box.rows[1], "LeftButton")
assert(find("Whole group", "Button"):IsShown() and trendsList() == "2589* 2592")
click("Whole group")
assert(trendsList() == "2589 2592" and find("Herbs: its items against their 30-day medians"):IsVisible())
-- the scope falls back to every item when the group goes
slash("group delete Herbs")
assert(trendsList() == "2589* 2592" and AzerothDigestDB.trendsTab.scope == nil, trendsList())
-- the scope and pick survive a reload
AzerothDigestDB.groups.Cloth = { items = { [2592] = true } }
local kept2 = AzerothDigestDB
kept2.trendsTab.scope, kept2.trendsTab.item = "Cloth", 2592
boot({ data = DATA, saved = kept2 })
slash("window trends")
assert(trendsList() == "2592*" and find("No daily prices for this item yet."):IsVisible())
-- data without daily prices (an older bot): says so
boot({ data = DATA, faction = "Alliance" })
slash("window trends")
assert(find("The data has no daily prices: the bot needs updating (0.13.0 or newer).", "FontString"):IsVisible())

-- a day far off the usual (a thin market's one listing): the axis fits the usual prices, and that day sits at the
-- top edge with an arrow, its price on hover
local spiky = { "4500" }
for i = 2, 30 do spiky[i] = tostring(440 + i) end
boot({ data = { format = 1, generated = 1000000, region = "us", markets = { {
	name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113, latest = 999000, dailyFrom = 86400,
	fields = { "day", "week", "month", "daily" }, items = { [4338] = "450,450,450," .. table.concat(spiky, ";") },
} } } })
slash("window trends")
local axisTop
for _, w in ipairs(env.widgets) do
	if w.kind == "FontString" and w:IsVisible() and (w.text or ""):match("^%$%d+$") then
		axisTop = math.max(axisTop or 0, tonumber(w.text:sub(2)))
	end
end
assert(axisTop and axisTop < 600, "the axis fits the usual prices: " .. tostring(axisTop))
local arrows = 0
for _, w in ipairs(env.widgets) do
	if w.atlas == "auctionhouse-ui-sortarrow" and w.parent.kind == "Frame" and w:IsVisible() then
		arrows = arrows + 1
		assert(w.texCoord[3] == 1, "pointing up")
	end
end
assert(arrows == 1, arrows)
assert(hover(0) == "Jan 2 | $4500 | Off the chart: it's scaled to the usual prices", hover(0))
assert(hover(1) == "Jan 3 | $442", hover(1))

-- 9. the Digest tab
local function digestLines()
	for _, w in ipairs(env.widgets) do
		if w.view and w.view.extent and w:IsVisible() then
			local out = {}
			for i, row in ipairs(w.rows) do
				local l = row.line
				out[i] = l.kind == "item" and (l.name .. " | " .. l.value .. (l.trend and " " .. tostring(l.trend) or ""))
					or (l.kind .. ": " .. l.text)
			end
			return out, w
		end
	end
end
-- a file without a digest (an AZDG_ADDON_TOKENS token): says how to get one
boot({ data = DATA })
slash("")
assert(AzerothDigestFrame.selectedTab == 1, "/azdg opens on the Digest tab")
local lines = digestLines()
assert(#lines == 1 and lines[1]:find("Get a token with /addon", 1, true), lines[1])
-- the states that have no lists
local function withDigest(digest)
	local d = {}
	for k, v in pairs(DATA) do d[k] = v end
	d.digest = digest
	return d
end
for state, says in pairs({
	unlinked = "Link your Battle.net account with /link", noprofessions = "Choose the professions",
	nohistory = "Not enough auction house history yet", failed = "The next sync tries again",
	future = "newer than the addon",
}) do
	boot({ data = withDigest({ state = state, market = "PvP Horde", characters = {} }) })
	slash("")
	lines = digestLines()
	assert(#lines == 1 and lines[1]:find(says, 1, true), state .. ": " .. tostring(lines[1]))
end
boot({ data = withDigest({ state = "unfollowed", characters = {}, unfollowed = { "Normal Alliance" } }) })
slash("")
assert(digestLines()[1] == "note: Trends cover the PvP Alliance and PvP Horde auction house for now, and your digest "
	.. "characters are on Normal Alliance.", digestLines()[1])
-- a full digest, in the digest's order
local full = {
	state = "ok", market = "PvP Horde", crafting = true, gathering = true, pending = true,
	characters = { { name = "Shuggie", professions = { "Tailoring", "Skinning" } } },
	crafts = { { item = 2578, name = "Barbaric Linen Vest", recipe = "Barbaric Linen Vest", profession = "Tailoring",
		makes = 1, profit = 90, sell = 400, cost = 310, perDay = 315, sold = 35, made = { "Bolt of Linen Cloth" },
		vsYesterday = 95, vsWeek = -20 } },
	learnable = { { item = 9000, name = "Red Linen Robe", profession = "Tailoring", makes = 2, profit = 50, sell = 500,
		cost = 450 } },
	materials = { { item = 2318, name = "Light Leather", profession = "Skinning", price = 30, listed = 40, vsMonth = 0.2,
		supplyVs = -0.2, supplyWindow = "30 days", sold = 48, stockDays = 0.8 } },
	tip = { item = 2318, name = "Light Leather", part = 3, tomorrow = false, change = -0.4 },
}
local dns = boot({ data = withDigest(full) })
slash("")
lines = digestLines()
-- the list: each item with its key number (a craft's a day, a recipe's per craft, a material's price and trend)
local want = {
	"heading: Your crafts",
	"Barbaric Linen Vest | $315 a day",
	"note: Some of your recipes are still being looked up from Battle.net, so they're left out for up to an hour.",
	"heading: Recipes worth learning",
	"note: Recipes you don't know yet, within reach of your skill.",
	"Red Linen Robe | $50 a craft",
	"heading: Worth farming",
	"Light Leather | $30 0.2",
}
for i, w in ipairs(want) do assert(lines[i] == w, "line " .. i .. ": " .. tostring(lines[i])) end
assert(#lines == #want, #lines)
-- each item's figures, for the right side
local function facts(line)
	local out = {}
	for i, f in ipairs(line.facts) do out[i] = f[1] .. "=" .. f[2] .. (f[3] and "(" .. f[3] .. ")" or "") end
	return table.concat(out, "; ")
end
local model = dns.DigestLines(AzerothDigest.GetDigest())
assert(facts(model[2]) == "Profit=$90 each; A day=about $315; Sells for=$400 after the cut; Materials=$310; "
	.. "Making your own=Bolt of Linen Cloth; Sold=about 35 a day; Profit vs yesterday=+$95(good); "
	.. "Profit vs 7 days=-$20(bad)", facts(model[2]))
assert(facts(model[6]) == "Profit=$50 per craft (makes 2); Sells for=$500 after the cut; Materials=$450", facts(model[6]))
assert(facts(model[8]) == "Price=$30 each; Price vs 30 days=+20%(good); Listed=40; Listed vs 30 days=-20%; "
	.. "Sold=about 48 a day; Stock=under a day", facts(model[8]))
assert(find("Your Azeroth Digest"), "the heading")
assert(find("PvP Horde auction house  ·  Shuggie: Tailoring, Skinning  ·  as of 10 min ago"), "who and when")
-- the first item is picked: its figures on the right, its row washed
local _, dbox = digestLines()
assert(dbox.rows[2].Selected.shown and find("$90 each", "FontString"):IsVisible(), "the vest, on the right")
assert(find("Light Leather is usually 40% cheaper this evening.", "FontString"):IsVisible(), "the tip, at the top")
-- clicking another item shows it on the right, and is kept
dbox.rows[8].scripts.OnClick(dbox.rows[8])
assert(dbox.rows[8].Selected.shown and not dbox.rows[2].Selected.shown and AzerothDigestDB.digestTab.item == 2318)
assert(find("Price vs 30 days", "FontString"):IsVisible())
-- Chart on Trends opens it there, even an item not in the list (no 30-day median)
dbox.rows[2].scripts.OnClick(dbox.rows[2])
click("Chart on Trends")
assert(AzerothDigestFrame.selectedTab == 2 and AzerothDigestDB.trendsTab.item == 2578)
-- the tip, overnight and tomorrow
full.tip = { item = 2578, name = "Barbaric Linen Vest", part = 1, tomorrow = true, change = 0.25 }
dns = boot({ data = withDigest(full) })
assert(dns.DigestTip(AzerothDigest.GetDigest()) == "Barbaric Linen Vest usually sells for 25% more tomorrow morning.")
full.tip.part = 0
dns = boot({ data = withDigest(full) })
assert(dns.DigestTip(AzerothDigest.GetDigest()):find("more overnight", 1, true))
-- nothing crafted or gathered
boot({ data = withDigest({ state = "ok", characters = {}, crafting = false, gathering = false, pending = false }) })
slash("")
assert(digestLines()[1]:find("None of your chosen professions", 1, true))

-- 10. the window in Daylight UI's look
boot({ data = withDigest(full), dui = 13, duiLook = true, saved = { groups = { Herbs = { items = { [2589] = true } } } } })
slash("")
local F = AzerothDigestFrame
assert(env.skinned[1].frame == F and env.skinned[1].opts.window, "Daylight UI's window shell")
assert(F.Tabs == nil and #F.tabButtons == 6, "its own tabs, not the game's")
local function tabOn(i) return F.tabButtons[i].Underline.shown end
assert(tabOn(1) and not tabOn(2) and same(F.tabButtons[1].Text.color, env.accent), "the open tab: accent, underlined")
assert(same(F.tabButtons[2].Text.color, { 0.9, 0.9, 0.9 }), "the others: text color")
assert(same(F.Status.color, { 0.5, 0.5, 0.5 }) and F.Status.size == "tiny", "the status line: tiny, off")
-- headings in capitals and the accent; a click on a tab opens it
local _, dbox2 = digestLines()
assert(dbox2.rows[1].Heading.text == "YOUR CRAFTS" and same(dbox2.rows[1].Heading.color, env.accent),
	dbox2.rows[1].Heading.text)
assert(dbox2.rows[1].Rule.shown and not dbox2.rows[2].Rule.shown, "a line under headings only")
F.tabButtons[3].scripts.OnClick(F.tabButtons[3])
assert(tabOn(3) and not tabOn(1), "on Groups")
-- Daylight UI's buttons, with our click added to theirs; the picked group washed in the accent
assert(find("New", "Button").dui)
click("New"); assert(env.popup.which == "AZDG_NEW_GROUP", "New still opens the dialog")
local herbs = find("Herbs", "FontString").parent
assert(herbs.Selected.shown and same(herbs.Selected.rgba, env.accent) and herbs.Selected.rgba[4] == 0.18)
-- Trends: the scope through Daylight UI's menu
F.tabButtons[2].scripts.OnClick(F.tabButtons[2])
local scopeLabel = find("All items", "FontString")
local scopeButton = scopeLabel and scopeLabel.parent
assert(scopeButton and scopeButton.dui, "the dropdown is a Daylight UI button saying the scope")
scopeButton.scripts.OnClick(scopeButton)
assert(env.menu.owner == scopeButton and env.menu.current == "|all" and env.menu.values.Herbs == "Herbs")
env.menu.pick("Herbs")
-- the search is Daylight UI's box
local duiSearch
for _, w in ipairs(env.widgets) do if w.opts and w.opts.search then duiSearch = w end end
assert(duiSearch and duiSearch.opts.hint == "Item name")
duiSearch.opts.onChange("nothing like it")
assert(find("0 of 1 items", "FontString"), "Herbs' one item, searched")
duiSearch.opts.onChange("")
assert(AzerothDigestDB.trendsTab.scope == "Herbs" and scopeLabel.text == "Herbs", scopeLabel.text)
-- the player picks another accent and font: what's made is repainted
env.accent, env.font = { 0, 0.6, 1 }, "Fonts\\Other.ttf"
env.duiOn.StyleChanged()
assert(same(F.tabButtons[2].Text.color, env.accent) and same(herbs.Selected.rgba, env.accent), "new accent")
assert(F.Status.font == "Fonts\\Other.ttf" and #env.skinned == 2, "new font, the shell again")

-- 11. the Operations tab, and a group's operation on the Groups tab (in Daylight UI's look: its menus and boxes)
ns = boot({ data = DATA, dui = 13, duiLook = true,
	saved = { groups = { Herbs = { items = { [2589] = true, [2592] = true } }, Cloth = { items = {} } } } })
slash("window operations")
local function input(hint)
	for _, w in ipairs(env.widgets) do if w.opts and w.opts.hint == hint and not w.opts.search then return w end end
end
local function opInputs()
	local out = {}
	for _, w in ipairs(env.widgets) do if w.kind == "EditBox" and w.opts and not w.opts.search then out[#out + 1] = w end end
	return out
end
-- Default first, its rules filled in: floor %, floor at least, materials plus %, paid plus %, cap %, undercut, keep,
-- at most up
assert(find("Default", "FontString") and find("For groups without an operation of their own: Cloth, Herbs", "FontString"))
local boxes = opInputs()
assert(#boxes == 8 and boxes[1].text == "90" and boxes[2].text == "0c" and boxes[3].text == "10" and boxes[4].text == "10"
	and boxes[5].text == "150" and boxes[6].text == "1c" and boxes[7].text == "0" and boxes[8].text == "0",
	boxes[1].text .. " " .. boxes[2].text)
assert(not find("Rename", "Button").enabled and not find("Delete", "Button").enabled, "Default stays")
assert(find("Priced by it:\nLinen Cloth: usual $126, floor $126, cap $189\nitem 2592: usual $412, floor $387, cap $618",
	"FontString"), "its groups' items, priced")
-- New: a copy of the chosen one, named in a dialog
click("New")
assert(env.popup.which == "AZDG_NEW_OPERATION" and env.popup.arg == "Default")
assert(accept("default"), "taken: the dialog stays")
assert(not accept("Herbs op"))
assert(find("Herbs op", "FontString") and find("Used by no group yet", "FontString") and find("Rename", "Button").enabled)
assert(find("No group uses it yet: pick it for a group on the Groups tab.", "FontString"))
-- typing a rule: saved when it's good, the box left as typed; a bad one says why
boxes = opInputs()
boxes[1].opts.onChange("50")
assert(AzerothDigestDB.operations["Herbs op"].floorPct == 50 and boxes[1].text == "90", "saved, not refilled")
boxes[2].opts.onChange("1g 2")
assert(find("Floor at least: type money like 1g 20s 5c", "FontString"))
boxes[2].opts.onChange("2s")
assert(AzerothDigestDB.operations["Herbs op"].floorMin == 200)
assert(not find("Floor at least: type money like 1g 20s 5c", "FontString"), "the complaint goes")
boxes[5].opts.onChange("20")
assert(find("Cap, % of the usual price must be from 100 to 1000.", "FontString"))
assert(AzerothDigestDB.operations["Herbs op"].capPct == 150)
-- a choice through Daylight UI's menu
local underLabel = find("Hold (usual price)", "FontString")
underLabel.parent.scripts.OnClick(underLabel.parent)
assert(env.menu.current == "hold" and env.menu.values.floor == "Post at the floor")
env.menu.pick("floor")
assert(AzerothDigestDB.operations["Herbs op"].under == "floor")
-- the Groups tab: Herbs on it, and the tab says so
F = AzerothDigestFrame
F.tabButtons[3].scripts.OnClick(F.tabButtons[3])
local cloth = find("Cloth", "FontString").parent
cloth.scripts.OnClick(cloth)
local herbsRow = find("Herbs", "FontString").parent
herbsRow.scripts.OnClick(herbsRow)
local opButton
for _, w in ipairs(env.widgets) do
	if w.kind == "FontString" and w.text == "Default" and w.parent and w.parent.dui then opButton = w.parent end
end
assert(opButton, "the group's operation: Default")
opButton.scripts.OnClick(opButton)
assert(env.menu.keys[1] == "Default" and env.menu.keys[2] == "Herbs op" and env.menu.current == "Default")
env.menu.pick("Herbs op")
assert(AzerothDigestDB.groups.Herbs.operation == "Herbs op")
-- the planner's price and the tooltip follow it
local p = ns.PlanPrice(2589, { cheapest = 120, quantity = 1 })
assert(p.floor == 200 and p.price == 200 and p.operation == "Herbs op")
local function opTip(id)
	for _, l in ipairs(ns.TooltipLines(id)) do if l[1] == "Operation" then return l[2] end end
end
-- item tooltips name the group, not the operation (the planner's tooltip does)
assert(opTip(2589) == nil, opTip(2589))
ns.ChangeGroupItems("Cloth", { 2589 }); ns.NewOperation("Cloth op"); ns.SetGroupOperation("Cloth", "Cloth op")
assert(opTip(2589) == nil, opTip(2589))
ns.SetGroupOperation("Cloth", "Default"); ns.DeleteOperation("Cloth op"); ns.ChangeGroupItems("Cloth", { 2589 }, true)
assert(opTip(2589) == nil and opTip(2592) == nil)
-- back on Operations: used by Herbs, its items priced by it, the count beside it
F.tabButtons[4].scripts.OnClick(F.tabButtons[4])
assert(find("Used by Herbs", "FontString"))
assert(find("Priced by it:\nLinen Cloth: usual $200, floor $200, cap $300\nitem 2592: usual $412, floor $215, cap $618",
	"FontString"))
-- renamed: Herbs keeps it; deleted: Herbs is back on Default
click("Rename")
assert(env.popup.which == "AZDG_RENAME_OPERATION" and not accept("Mats"))
assert(AzerothDigestDB.groups.Herbs.operation == "Mats" and find("Mats", "FontString"))
click("Delete")
assert(env.popup.which == "AZDG_DELETE_OPERATION" and env.popup.data == "Mats")
StaticPopupDialogs.AZDG_DELETE_OPERATION.OnAccept(nil, env.popup.data)
assert(AzerothDigestDB.groups.Herbs.operation == nil and AzerothDigestDB.operations.Mats == nil)
assert(find("For groups without an operation of their own: Cloth, Herbs", "FontString"), "back on Default")

-- 12. what the materials cost: read from the data, in tooltips, and as a floor
local horde = DATA.markets[2]
local withCost = {}
for k, v in pairs(horde) do withCost[k] = v end
withCost.fields = {}
for i, f in ipairs(horde.fields) do withCost.fields[i] = f end
withCost.fields[#withCost.fields + 1] = "cost"
withCost.items = { [2589] = horde.items[2589] .. ",370", [2592] = horde.items[2592], [3820] = horde.items[3820] }
ns = boot({ data = { format = 1, generated = DATA.generated, region = "us", markets = { DATA.markets[1], withCost } },
	saved = { groups = { Crafts = { items = { [2589] = true, [2592] = true } } } } })
assert(AzerothDigest.GetStats(2589).cost == 370 and AzerothDigest.GetStats(2592).cost == nil)
local costLine
for _, l in ipairs(ns.TooltipLines(2589)) do if l[1] == "Materials" then costLine = l[2] end end
assert(costLine == "$370", "the tooltip says what the materials cost")
-- off (Default): the floor is 90% of the 30-day median, 126, as before
p = ns.PlanPrice(2589, nil)
assert(p.floor == 126 and p.floorBy == "median" and p.cost == 370)
-- on: 370 + 10%, after the 5% cut, is 428.4, so 429; the usual price goes up to it, and the cap with it
ns.NewOperation("Crafts"); ns.SetGroupOperation("Crafts", "Crafts")
assert(not ns.SetOperationField("Crafts", "costFloor", "maybe") and ns.SetOperationField("Crafts", "costFloor", "on"))
p = ns.PlanPrice(2589, nil)
assert(p.floor == 429 and p.usual == 429 and p.cap == 643 and p.floorBy == "cost", p.floor)
assert(p.floorWhy == "the materials ($370) + 10%, after the auction house's cut", p.floorWhy)
assert(ns.PlanPrice(2589, { cheapest = 400, quantity = 3 }).hold, "the cheapest under the materials: hold")
-- 0%: just clearing the materials after the cut, 389.5, so 390
ns.SetOperationField("Crafts", "costPct", 0)
assert(ns.PriceBasics(2589).floor == 390)
assert(select(2, ns.SetOperationField("Crafts", "costPct", 501)) == "materials plus, % must be from 0 to 500")
-- a higher minimum wins over the materials
ns.SetOperationField("Crafts", "floorMin", 500)
p = ns.PriceBasics(2589)
assert(p.floor == 500 and p.floorBy == "min" and p.floorWhy == "90% of the 30-day median, at least $500", p.floorWhy)
-- no cost in the data: the rest of the rule
ns.SetOperationField("Crafts", "floorMin", 0)
p = ns.PriceBasics(2592)
assert(p.floor == 387 and p.floorBy == "median" and p.cost == nil)
-- the Operations tab: the rule, and the materials beside the samples
slash("window operations")
local cr = find("Crafts", "FontString").parent
cr.scripts.OnClick(cr)
assert(find("Priced by it:\nLinen Cloth: usual $390, floor $390, cap $585, materials $370\nitem 2592: usual $412, floor $387,"
	.. " cap $618", "FontString"), "samples with materials")

-- 13. what you paid (the ledger's purchases) as a floor
ns.SetOperationField("Crafts", "costFloor", "off")
-- bought: 10 at 500 and 30 at 300 this month, so 350 each on average; one 40 days ago at 9999 is too old
local now = time()
ns.AddLedgerEntry({ kind = "bought", item = 2592, count = 10, unit = 500, t = now - 86400 })
ns.AddLedgerEntry({ kind = "bought", item = 2592, count = 30, unit = 300, t = now - 3 * 86400 })
ns.AddLedgerEntry({ kind = "bought", item = 2592, count = 5, unit = 9999, t = now - 40 * 86400 })
ns.AddLedgerEntry({ kind = "sold", item = 2592, count = 5, unit = 9999, t = now })
local avg, bought = ns.AveragePaid(2592)
assert(avg == 350 and bought == 40, avg)
assert(ns.AveragePaid(2589) == nil, "never bought")
-- off (Default and new ones): the floor as before, and nothing paid said
assert(ns.PriceBasics(2592).floor == 387 and ns.PriceBasics(2592).paid == nil)
-- on: 350 + 10%, after the cut, is 405.3, so 406, over 387; 0% is 368.4, so 369, under it
ns.SetOperationField("Crafts", "paidFloor", "on")
p = ns.PriceBasics(2592)
assert(p.floor == 406 and p.floorBy == "paid" and p.paid == 350, p.floor)
assert(p.floorWhy == "what you paid on average ($350) + 10%, after the auction house's cut", p.floorWhy)
assert(ns.PlanPrice(2592, { cheapest = 400, quantity = 1 }).hold, "the cheapest under what you paid: hold")
ns.SetOperationField("Crafts", "paidPct", 0)
assert(ns.PriceBasics(2592).floor == 387 and ns.PriceBasics(2592).floorBy == "median")
-- a new purchase counts at once
ns.SetOperationField("Crafts", "paidPct", 10)
ns.AddLedgerEntry({ kind = "bought", item = 2592, count = 60, unit = 600, t = now })
assert(ns.AveragePaid(2592) == 500 and ns.PriceBasics(2592).floor == 579)
-- never bought: the rest of the rule
assert(ns.PriceBasics(2589).floorBy == "median")
-- the Operations tab's samples say what you paid
local samplesText
for _, w in ipairs(env.widgets) do
	if w.kind == "FontString" and type(w.text) == "string" and w.text:find("^Priced by it:") then samplesText = w.text end
end
assert(samplesText and samplesText:find("item 2592: usual $579, floor $579, cap $868, you paid $500", 1, true), samplesText)

-- 14. what disenchanting is worth: the tables, priced by the data, in tooltips and as a floor
local deData = {
	format = 1, generated = 1000000, region = "us",
	markets = { {
		name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113, latest = 999000,
		fields = { "day", "week", "month" },
		items = {
			[10940] = ",100,120",   -- Strange Dust: the 7-day median, 100
			[10938] = ",300,",      -- Lesser Magic Essence
			[11083] = ",,500",      -- Soul Dust: only a 30-day median
			[11082] = ",900,",      -- Greater Astral Essence
			[11084] = ",2000,",     -- Large Glimmering Shard
			[14344] = ",10000,",    -- Large Brilliant Shard
			[20725] = ",50000,",    -- Nexus Crystal
			[5555] = ",150,200",    -- a cheap green
		},
	} },
}
ns = boot({ data = deData, saved = { groups = { Gear = { items = { [5555] = true } } } } })
-- { quality, item level, class }: 2 uncommon, 3 rare, 4 epic; class 4 armor, 2 weapon
env.itemInfo = {
	[5555] = { 2, 10, 4 },  -- green armor, 5-15: 80% 1-2 Strange Dust, 20% 1-2 Lesser Magic Essence
	[5556] = { 2, 10, 2 },  -- the same as a weapon: the chances swapped
	[5557] = { 2, 28, 4 },  -- 26-30: Soul Dust at its 30-day, Greater Astral Essence, 5% Large Glimmering Shard
	[5558] = { 2, 18, 4 },  -- 16-20: Greater Magic Essence has no price
	[5559] = { 3, 60, 4 },  -- rare, 56-65: 99.5% Large Brilliant Shard, 0.5% Nexus Crystal
	[5560] = { 4, 70, 2 },  -- epic, 61-88: 1-2 Nexus Crystals
	[5561] = { 4, 95, 4 },  -- past the tables
	[5562] = { 1, 30, 4 },  -- common
	[5563] = { 2, 30, 7 },  -- not gear
}
-- 0.8 x 1.5 x 100 + 0.2 x 1.5 x 300 = 210; as a weapon 0.2 x 1.5 x 100 + 0.8 x 1.5 x 300 = 390
assert(ns.DisenchantValue(5555) == 210 and ns.DisenchantValue(5556) == 390, ns.DisenchantValue(5555))
-- 0.75 x 1.5 x 500 + 0.2 x 1.5 x 900 + 0.05 x 2000 = 932.5
assert(ns.DisenchantValue(5557) == 933, ns.DisenchantValue(5557))
assert(ns.DisenchantValue(5558) == nil, "a material without a price: no estimate")
assert(ns.DisenchantValue(5559) == 10200 and ns.DisenchantValue(5560) == 75000, ns.DisenchantValue(5559))
for _, id in ipairs({ 5561, 5562, 5563, 2589 }) do assert(ns.DisenchantValue(id) == nil, id) end
-- item tooltips: for gear, even without its own history
local deLine
for _, l in ipairs(ns.TooltipLines(5559)) do if l[1] == "Disenchant" then deLine = l[2] end end
assert(deLine == "~$10200", deLine)
-- the floor: off in Default (90% of 200, 180); on, 210 after the cut is 221.05, so 222, and the usual price with it
assert(ns.PriceBasics(5555).floor == 180 and ns.PriceBasics(5555).de == nil)
ns.NewOperation("DE"); ns.SetOperationField("DE", "deFloor", "on"); ns.SetGroupOperation("Gear", "DE")
p = ns.PriceBasics(5555)
assert(p.floor == 222 and p.usual == 222 and p.floorBy == "de" and p.de == 210, p.floor)
assert(p.floorWhy == "what disenchanting it is worth (about $210), after the auction house's cut", p.floorWhy)
assert(ns.PlanPrice(5555, { cheapest = 200, quantity = 1 }).hold, "the cheapest under disenchanting: hold")

-- 15. shuffles: crafts to disenchant (recipes read from the profession window, and the data's costs) and essences
local shData = {
	format = 1, generated = 1000000, region = "us",
	markets = { {
		name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113, latest = 999000,
		fields = { "day", "week", "month", "sold", "cost" },
		items = {
			[10940] = ",100,,500,",   -- Strange Dust
			[10938] = ",300,,40,",    -- Lesser Magic Essence
			[10939] = ",1000,,9,",    -- Greater Magic Essence
			[2996] = ",50,,,",        -- Bolt of Linen Cloth
			[6002] = ",,,,250",       -- gear a recipe makes, its materials 250
			[6003] = ",,,,100",
			[6006] = ",,,,50",
			[6007] = ",,,,10",        -- not gear
		},
	} },
}
ns = boot({ data = shData })
env.names[6001], env.names[6002], env.names[6003], env.names[6006] = "Test Vest", "Dear Boots", "Test Gloves", "Cheap Belt"
env.itemInfo = {
	[6001] = { 2, 10, 4 }, [6002] = { 2, 10, 4 }, [6003] = { 2, 10, 2 }, [6005] = { 2, 10, 4 }, [6006] = { 2, 10, 4 },
	[6004] = { nil, nil, 4 }, -- armor, its details not loaded yet
	[6007] = { 2, 10, 7 }, [6011] = { 1, 5, 15 },
}
local function byKey(rows)
	local out = {}
	for _, r in ipairs(rows) do out[r.key] = r end
	return out
end
-- before any profession is read: the data's gear (green armor, 5-15: 0.8 x 1.5 x 100 + 0.2 x 1.5 x 300 = 210)
local rows = byKey(ns.Shuffles())
assert(rows.i6002 and rows.i6002.worth == 200 and rows.i6002.cost == 250 and rows.i6002.profit == -50, rows.i6002 and rows.i6002.worth)
-- a weapon: 0.2 x 1.5 x 100 + 0.8 x 1.5 x 300 = 390, after the cut 370.5
assert(rows.i6003.worth == 371 and rows.i6003.profit == 271 and not rows.i6003.known and rows.i6003.costFrom == "data")
assert(not rows.i6007 and not rows.i6001, "not gear; no cost in the data")
-- essences: 3 x 300 in, 1000 x 0.95 out; 1000 in, 3 x 300 x 0.95 = 855 out
assert(rows.c10939.cost == 900 and rows.c10939.worth == 950 and rows.c10939.profit == 50 and rows.c10939.known)
assert(rows.s10939.cost == 1000 and rows.s10939.worth == 855 and rows.s10939.profit == -145 and rows.s10939.makes == 3)
assert(rows.c11082 and rows.c11082.profit == nil, "no prices: no profit")
assert(#ns.ProfessionsRead() == 0)

-- the profession window: Tailoring, its learned recipes that make gear
local function recipe(item, mats, lo, hi, info)
	local slots = {}
	for i, m in ipairs(mats) do slots[i] = { reagents = { { itemID = m[1] } }, quantityRequired = m[2] } end
	return { info = info or { learned = true }, s = { outputItemID = item, quantityMin = lo or 1, quantityMax = hi or lo or 1,
		reagentSlotSchematics = slots } }
end
env.ts = { prof = { professionID = 197, professionName = "Tailoring" }, recipes = {
	[901] = recipe(6001, { { 2996, 2 } }),
	[902] = recipe(6003, { { 2996, 5 } }, 2), -- 250 of materials, more than the data's 200
	[903] = recipe(6005, { { 2996, 1 }, { 4444, 1 } }), -- a material with no price
	[904] = recipe(6011, { { 2996, 1 } }),               -- not gear or a trade good
	[905] = recipe(6002, { { 2996, 1 } }, 1, 1, { learned = false }),
	[906] = recipe(6004, { { 2996, 1 } }),
} }
C_TradeSkillUI = {
	GetBaseProfessionInfo = function() return env.ts.prof end,
	GetAllRecipeIDs = function()
		local ids = {}
		for id in pairs(env.ts.recipes) do ids[#ids + 1] = id end
		table.sort(ids)
		return ids
	end,
	GetRecipeInfo = function(id) return env.ts.recipes[id].info end,
	GetRecipeSchematic = function(id) return env.ts.recipes[id].s end,
	IsTradeSkillLinked = function() return env.ts.linked end,
}
env.ts.linked = true
assert(not ns.ReadProfession(), "someone else's recipes aren't yours")
env.ts.linked = false
local tradeFrame
for _, w in ipairs(env.widgets) do if w.events.TRADE_SKILL_SHOW then tradeFrame = w end end
tradeFrame.scripts.OnEvent(tradeFrame, "TRADE_SKILL_SHOW")
local mine = AzerothDigestDB.recipes["Shuggie-Forever"][197]
assert(mine.name == "Tailoring" and mine.recipes[901] and mine.recipes[902].makes == 2 and mine.recipes[906])
assert(not mine.recipes[904] and not mine.recipes[905], "not gear or a trade good; not learned")
assert(mine.recipes[901].mats[1][1] == 2996 and mine.recipes[901].mats[1][2] == 2)
local read = ns.ProfessionsRead()
assert(#read == 1 and read[1].char == "Shuggie-Forever" and read[1].count == 4)
rows = byKey(ns.CachedShuffles())
-- a known recipe: its materials, 2 x 50; 210 x 0.95 = 199.5 out
assert(rows.r901.cost == 100 and rows.r901.worth == 200 and rows.r901.profit == 100 and rows.r901.costFrom == "materials")
assert(rows.r901.known and rows.r901.knownBy[1] == "Shuggie-Forever" and rows.r901.main == 10940)
-- makes 2: the data's cost for both (it knows vendors), 390 x 2 x 0.95 out; the data's row for it is gone
assert(rows.r902.cost == 200 and rows.r902.worth == 741 and rows.r902.profit == 541 and rows.r902.costFrom == "data")
assert(not rows.i6003, "one row for an item a known recipe makes")
assert(rows.r903 and rows.r903.cost == nil and rows.r903.profit == nil, "a material with no price")
assert(not rows.r906, "details not loaded yet")
env.itemInfo[6004] = { 2, 10, 4 }
assert(not byKey(ns.CachedShuffles()).r906, "kept until told")
ns.ForgetShuffles()
assert(byKey(ns.CachedShuffles()).r906, "then worked out again")
-- shown: profitable by default, by profit, the ones you can do first among equals (a sort, not a grouping:
-- a dearer one you don't know is above a cheaper one you do)
local function keys(list)
	local out = {}
	for i, r in ipairs(list) do out[i] = r.key end
	return table.concat(out, " ")
end
local view = { show = "profitable", recipes = "all", sort = "profit", desc = true }
rows = ns.CachedShuffles()
-- r906: 210 x 0.95 = 200 out, 50 in; the Cheap Belt, only from the data, the same 150 after it
assert(keys(ns.ShufflesShown(rows, view, "")) == "r902 r906 i6006 r901 c10939", keys(ns.ShufflesShown(rows, view, "")))
view.minProfit = 120
assert(keys(ns.ShufflesShown(rows, view, "")) == "r902 r906 i6006", "over a profit")
view.minProfit, view.recipes = nil, "known"
assert(keys(ns.ShufflesShown(rows, view, "")) == "r902 r906 r901 c10939", "recipes you know (and essences)")
view.show, view.recipes = "all", "all"
local all = ns.ShufflesShown(rows, view, "")
local priced = 0
while all[priced + 1] and all[priced + 1].profit do priced = priced + 1 end
for i = priced + 1, #all do assert(all[i].profit == nil, "the ones without a profit last") end
assert(all[priced].key == "s10939" and all[priced - 1].key == "i6002", "everything: the losses at the end")
assert(keys(ns.ShufflesShown(rows, view, "gloves")) == "r902", "searched by name")

-- the tab
slash("window shuffles")
local shBox
for _, w in ipairs(env.widgets) do
	if w.rows and w.rows[1] and w.rows[1].r then shBox = w end
end
local first = shBox.rows[1]
assert(first.r.key == "r902" and first.cells[1].text == "Test Gloves x2", first.cells[1].text)
assert(first.cells[2].text == "Shuggie" and first.cells[4].text == "$200" and first.cells[6].text == "$541", first.cells[6].text)
assert(first.cells[3].text == "" and first.cells[7].text == "", "none of its materials, so none to make")
assert(first.cells[8].text == "271%" and first.cells[9].text == "~40", first.cells[9].text) -- a weapon: its essence is worth most
assert(same(first.cells[6].color, ns.UI.Color("good")))
first.scripts.OnEnter(first)
local tip = table.concat(GameTooltip.lines, " | ")
assert(tip:find("5 Bolt of Linen Cloth=$250", 1, true) or tip:find("5 item 2996=$250", 1, true), tip)
assert(tip:find("Cost (with vendors' prices)=$200", 1, true) and tip:find("Known by=Shuggie", 1, true), tip)
assert(tip:find("  20% 1.5 Strange Dust=$100 each", 1, true) or tip:find("  20% 1.5 item 10940=$100 each", 1, true), tip)
local shTotals = find("5 shuffles. Recipes read: Shuggie's Tailoring (4). Open a profession again after learning one.")
assert(shTotals, "how many, and the professions read")
-- the essence row's tooltip
for _, row in ipairs(shBox.rows) do
	if row.r.key == "c10939" then
		row.scripts.OnEnter(row)
		tip = table.concat(GameTooltip.lines, " | ")
		assert(tip:find("In: 3 item 10938=$900", 1, true) and tip:find("Out: 1 item 10939=$950 after the cut", 1, true), tip)
	end
end
-- what you have: 7 bolts, 7 lesser essences
env.counts = { [2996] = 7, [10938] = 7 }
view = { show = "profitable", recipes = "all", uses = "mine", sort = "profit", desc = true }
local mineRows = ns.ShufflesShown(rows, view, "")
assert(keys(mineRows) == "r902 r906 r901 c10939", keys(mineRows))
local m = byKey(mineRows)
assert(m.r902.canMake == 1 and m.r902.total == 541 and m.r901.canMake == 3 and m.r906.canMake == 7)
assert(m.c10939.canMake == 2 and m.c10939.total == 100)
-- r903's other material has no price and isn't in your bags: thread you'd buy, so the bolts count
assert(ns.CanMake(byKey(rows).r903) == 7)
view.sort = "total"
assert(keys(ns.ShufflesShown(rows, view, "")) == "r906 r902 r901 c10939", "most in all first")
env.counts = { [4444] = 5 }
assert(ns.CanMake(byKey(rows).r903) == 0, "only the thread: none without the dearest material")
assert(ns.CanMake(byKey(rows).i6006) == nil, "materials unknown")
env.counts = { [2996] = 7, [10938] = 7 }
-- searched by a material's name
env.names[2996] = "Bolt of Linen Cloth"
view = { show = "profitable", recipes = "all", uses = "any", sort = "profit", desc = true }
assert(keys(ns.ShufflesShown(rows, view, "linen")) == "r902 r906 r901", keys(ns.ShufflesShown(rows, view, "linen")))
-- the row and tooltip with them
local tabPanel = shBox.parent
for _, w in ipairs(env.widgets) do if w.events.BAG_UPDATE_DELAYED and w.scripts.OnEvent and w == tabPanel then w.scripts.OnEvent(w, "BAG_UPDATE_DELAYED") end end
first = shBox.rows[1]
assert(first.cells[3].text == "1" and first.cells[7].text == "$541", first.cells[7].text)
first.scripts.OnEnter(first)
tip = table.concat(GameTooltip.lines, " | ")
assert(tip:find("5 Bolt of Linen Cloth, you have 7=$250", 1, true), tip)
assert(tip:find("For each Bolt of Linen Cloth=$108", 1, true) and tip:find("Making 1=$541 in all", 1, true), tip)
env.counts = nil
-- a click charts it on Trends
first.scripts.OnClick(first, "LeftButton")
assert(AzerothDigestDB.tab == "Trends" and AzerothDigestDB.trendsTab.item == 6003, AzerothDigestDB.tab)
-- kept across a reload
local keptRecipes = AzerothDigestDB
ns = boot({ data = shData, saved = keptRecipes })
env.itemInfo = { [6001] = { 2, 10, 4 } }
assert(byKey(ns.Shuffles()).r901, "the recipes are saved")
-- a profession the character has kept stays; a dropped one goes, at login
local profs = { 1 }
GetProfessions = function() return table.unpack(profs) end
GetProfessionInfo = function(i) assert(i == 1); return "Tailoring", nil, 150, 300, 0, 0, 197 end
ns.ForgetDroppedProfessions()
assert(#ns.ProfessionsRead() == 1, "still a tailor")
profs = {}
ns.ForgetDroppedProfessions()
assert(#ns.ProfessionsRead() == 0 and AzerothDigestDB.recipes["Shuggie-Forever"] == nil, "dropped")
-- Forget, for another character's
AzerothDigestDB.recipes["Alt-Forever"] = { [165] = { name = "Leatherworking", recipes = { [901] = { item = 6001, makes = 1, mats = { { 2996, 2 } } } } } }
ns.ForgetShuffles()
slash("window shuffles")
local altRow = byKey(ns.CachedShuffles()).r901
assert(altRow and altRow.knownBy[1] == "Alt-Forever")
click("Forget")
assert(env.contextMenu.buttons[1].label == "Alt's Leatherworking", env.contextMenu.buttons[1].label)
env.contextMenu.buttons[1].fn()
assert(AzerothDigestDB.recipes["Alt-Forever"] == nil and not byKey(ns.CachedShuffles()).r901, "forgotten")
GetProfessions, GetProfessionInfo = nil, nil
-- materials a recipe you know makes: bolts woven from cloth count, and cost what the cloth does if that's less
local shItems = AzerothDigestData.markets[1].items
shItems[6008], shItems[6009], shItems[6012] = ",60,,,", ",8,,,", ",5,,,"  -- a bolt at 60, its cloth at 8 (5 to a bolt: 40), thread at 5
env.itemInfo[6008], env.itemInfo[6010] = { 1, 5, 7 }, { 2, 10, 4 }
env.names[6008], env.names[6009], env.names[6010] = "Test Bolt", "Test Cloth", "Test Hat"
env.ts = { prof = { professionID = 197, professionName = "Tailoring" }, recipes = {
	[908] = recipe(6008, { { 6009, 5 } }),
	[909] = recipe(6010, { { 6008, 1 }, { 6012, 1 } }),
} }
assert(ns.ReadProfession())
assert(AzerothDigestDB.recipes["Shuggie-Forever"][197].recipes[908], "a trade good: kept")
ns.ForgetShuffles()
local hat = byKey(ns.CachedShuffles()).r909
assert(not byKey(ns.CachedShuffles()).r908, "the bolt isn't a shuffle")
-- 40 for the bolt woven, 5 for the thread; 210 x 0.95 = 200 out
assert(hat.cost == 45 and hat.profit == 155 and hat.costFrom == "materials" and hat.via[6008].each == 40, hat.cost)
env.counts = { [6009] = 12 }
assert(ns.CanMake(hat) == 2, "12 cloth weave 2 bolts (the thread you'd buy)")
env.counts[6008] = 1
assert(ns.CanMake(hat) == 3, "and the bolt you have")
env.counts = { [6009] = 4, [6012] = 7 }
assert(ns.CanMake(hat) == 0, "not enough cloth for a bolt")
env.counts = { [6009] = 12 }
slash("window shuffles")
for _, w in ipairs(env.widgets) do
	if w.rows and w.rows[1] and w.rows[1].r then shBox = w end
end
for _, row in ipairs(shBox.rows) do
	if row.r.key == "r909" then
		assert(row.cells[3].text == "2" and row.cells[7].text == "$310", row.cells[7].text)
		row.scripts.OnEnter(row)
		tip = table.concat(GameTooltip.lines, " | ")
		assert(tip:find("1 Test Bolt=$40 |     made from 5 Test Cloth, you have 12", 1, true), tip)
	end
end
env.counts = nil

io.write("\nALL OK\n")

-- The window's Trends tab: a chart of an item's price each day over the last
-- 30, or of a group's items against their usual prices, above a list of
-- items to pick from (every item, or one group's).

local _, ns = ...
local AD = ns.AD

local DAY = 24 * 3600
local DAYS = 30
local NOW = DAYS -- the chart's last-24-hours slot

local CHART_HEIGHT = 210

local panel, chart, list, scopeDropdown, title, wholeButton
local scope  -- the group whose items are listed, or nil for every item
local picked -- the charted item, or nil for the group as a whole
local asked  -- an item ns.ChartItem asked for, charted even when it isn't listed

local function settings()
	AzerothDigestDB.trendsTab = AzerothDigestDB.trendsTab or {}
	return AzerothDigestDB.trendsTab
end

-- The listed items: the group's, or every item with a 30-day median.
local function scopeIDs()
	if scope then return AD.GroupItems(scope) end
	local ids = {}
	for _, id in ipairs(ns.ItemIDs()) do
		local stats = AD.GetStats(id)
		if stats and stats.month then ids[#ids + 1] = id end
	end
	return ids
end

local function slotOf(from, t) return math.floor((t - from) / DAY + 0.5) end

-- What the chart shows when there's nothing to chart, or nil when there is.
local function noChart()
	local problem = ns.DataProblem()
	if problem then return problem end
	if not ns.DailyFrom() then return "The data has no daily prices: the bot needs updating (0.13.0 or newer)." end
	return nil
end

-- An item's price each day, its last 24 hours, and its 30-day median.
local function itemSpec(id)
	local from, stats = ns.DailyFrom(), AD.GetStats(id)
	local values = {}
	for _, p in ipairs(AD.GetDailyPrices(id) or {}) do
		local slot = slotOf(from, p.time)
		if slot >= 0 and slot < DAYS then values[slot] = p.price end
	end
	values[NOW] = stats and stats.day
	return {
		from = from, values = values, format = ns.FormatMoney, floor = 0,
		baseline = stats and stats.month and { value = stats.month, label = "30-day median" },
		empty = "No daily prices for this item yet.",
	}
end

-- A group as a whole: each day, how far its items' prices were from their
-- own 30-day medians, on average, so cheap and dear items count the same.
-- A day needs prices for at least half the items that have any.
local function groupSpec(name)
	local from = ns.DailyFrom()
	local sums, counts, priced = {}, {}, 0
	for _, id in ipairs(AD.GroupItems(name)) do
		local stats, daily = AD.GetStats(id), AD.GetDailyPrices(id)
		if stats and stats.month and stats.month > 0 and daily then
			priced = priced + 1
			for _, p in ipairs(daily) do
				local slot = slotOf(from, p.time)
				if slot >= 0 and slot < DAYS then
					sums[slot] = (sums[slot] or 0) + p.price / stats.month - 1
					counts[slot] = (counts[slot] or 0) + 1
				end
			end
			if stats.trendMonth then
				sums[NOW] = (sums[NOW] or 0) + stats.trendMonth
				counts[NOW] = (counts[NOW] or 0) + 1
			end
		end
	end
	local need = math.max(1, math.ceil(priced / 2))
	local values = {}
	for slot = 0, NOW do
		if (counts[slot] or 0) >= need then values[slot] = sums[slot] / counts[slot] end
	end
	return {
		from = from, values = values, format = ns.FormatTrend,
		baseline = { value = 0, label = "30-day medians" },
		detail = function(slot)
			return string.format("the average of %d of %d items", counts[slot] or 0, priced)
		end,
		empty = "None of " .. name .. "'s items has daily prices yet.",
	}
end

local function itemTitle(id)
	local name = ns.ItemName(id) or ("item " .. id)
	local stats = AD.GetStats(id)
	local parts = { name }
	if stats and stats.month then parts[#parts + 1] = "30-day median " .. ns.FormatMoney(stats.month) end
	if stats and stats.trendMonth then
		local c = ns.TrendColor(stats.trendMonth) or { 1, 1, 1 }
		local function hex(v) return math.floor(v * 255 + 0.5) end
		parts[#parts + 1] = string.format("|cff%02x%02x%02x%s|r", hex(c[1]), hex(c[2]), hex(c[3]),
			ns.FormatTrend(stats.trendMonth))
	end
	return table.concat(parts, "  ·  ")
end

-- The chart and its title, for the pick (or the group, or why there's nothing).
local function drawChart()
	settings().item = picked
	wholeButton:SetShown(scope ~= nil and picked ~= nil)
	local problem = noChart()
	if problem then
		title:SetText("")
		chart:Draw({ values = {}, empty = problem })
	elseif picked then
		title:SetText(itemTitle(picked))
		chart:Draw(itemSpec(picked))
	elseif scope then
		title:SetText(scope .. ": its items against their 30-day medians")
		chart:Draw(groupSpec(scope))
	else
		title:SetText("")
		chart:Draw({ values = {}, empty = "No items with 30 days of history yet." })
	end
end

local function refresh()
	if not panel or not panel:IsVisible() then return end
	if scope and not ns.FindGroup(scope) then scope = nil end
	settings().scope = scope
	list:SetItems(scopeIDs())
	local shown = list:Shown()
	-- keep the pick if it's still listed; every item: chart the top one
	local listed = false
	for _, id in ipairs(shown) do listed = listed or id == picked end
	if not listed and picked ~= asked then picked = nil end
	if not picked and not scope then picked = shown[1] end
	list:Redraw() -- shows the pick
	scopeDropdown:GenerateMenu()
	drawChart()
end

-- A click on a listed item charts it; the list only needs its highlight moved.
local function pick(id)
	picked = id
	list:Redraw()
	drawChart()
end

local function setScope(name)
	scope, picked, asked = name, nil, nil
	refresh()
end

-- Opens the Trends tab on an item (the Digest tab's items): in the group
-- being listed if it's in it, else among every item.
function ns.ChartItem(id)
	local s = settings()
	scope = panel and scope or ns.FindGroup(s.scope)
	if scope then
		local inScope = false
		for _, g in ipairs(AD.GroupsOf(id)) do inScope = inScope or g == scope end
		if not inScope then scope = nil end
	end
	picked, asked = id, id
	s.scope, s.item = scope, id
	ns.ToggleWindow("Trends")
end

local function build(p)
	panel = p
	scope = ns.FindGroup(settings().scope)
	picked = settings().item
	asked = asked or picked

	scopeDropdown = CreateFrame("DropdownButton", nil, p, "WowStyle1DropdownTemplate")
	scopeDropdown:SetWidth(180)
	scopeDropdown:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -2)
	scopeDropdown:SetupMenu(function(_, root)
		root:CreateRadio("All items", function() return scope == nil end, function() setScope(nil) end)
		for _, name in ipairs(AD.GroupNames()) do
			root:CreateRadio(name, function() return scope == name end, function() setScope(name) end)
		end
	end)

	wholeButton = CreateFrame("Button", nil, p, "UIPanelButtonTemplate")
	wholeButton:SetSize(110, 22)
	wholeButton:SetText("Whole group")
	wholeButton:SetPoint("LEFT", scopeDropdown, "RIGHT", 8, 0)
	wholeButton:SetScript("OnClick", function() pick(nil) end)

	title = p:CreateFontString(nil, "OVERLAY", "GameFontNormal")
	title:SetPoint("LEFT", wholeButton, "RIGHT", 12, 0)
	title:SetPoint("RIGHT", p, "RIGHT", -4, 0)
	title:SetJustifyH("LEFT")
	title:SetWordWrap(false)

	chart = ns.CreateChart(p)
	chart.frame:SetPoint("TOPLEFT", p, "TOPLEFT", 0, -30)
	chart.frame:SetPoint("TOPRIGHT", p, "TOPRIGHT", 0, -30)
	chart.frame:SetHeight(CHART_HEIGHT)

	list = ns.CreateItemTable(p, {
		settings = "trendsTab", sort = "trendMonth", desc = true,
		hint = "Click to chart it",
		onClick = function(id) pick(id) end,
		isSelected = function(id) return id == picked end,
	})
	list.frame:SetPoint("TOPLEFT", chart.frame, "BOTTOMLEFT", 0, -8)
	list.frame:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 0, 2)
	list.frame:SetWidth(ns.TABLE_WIDTH)
end

ns.AddTab("Trends", { build = build, show = refresh })

ns.WhenGroupsChanged(function(what, name, old)
	if what == "rename" and scope == old then scope = name end
	refresh()
end)

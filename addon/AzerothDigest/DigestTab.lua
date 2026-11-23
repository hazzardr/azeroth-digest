-- The window's Digest tab, its first: what /digest would send you (your most
-- profitable crafts, recipes worth learning, what's worth farming and the
-- time-of-day tip), from the digest in your download.
--
-- The tip is a banner at the top. Under it, on the left, the digest's lists:
-- one row per item with its key number on the right. On the right, the picked
-- item's figures, its 30-day chart and a button to open it on the Trends tab.

local _, ns = ...
local AD = ns.AD

-- Each line of the list is one element: a heading, a note, or an item.
local HEIGHTS = { heading = 30, note = 34, item = 30 }
local LIST_WIDTH = 470
local MAX_FACTS = 10 -- a craft has at most 9

local panel, header, sub, tipBanner, box, pane
local picked -- the list's item shown on the right

local PARTS = { [0] = "night", [1] = "morning", [2] = "afternoon", [3] = "evening" }

-- When a tip's part of the day comes, as the digest says it: "overnight",
-- "this evening", "tomorrow morning".
local function upcoming(part, tomorrow)
	if part == 0 then return "overnight" end
	return (tomorrow and "tomorrow " or "this ") .. (PARTS[part] or "?")
end

-- "+30c", "-1s 5c" (with coin icons); "+0c" for none.
local function moneyChange(d)
	return (d < 0 and "-" or "+") .. ns.FormatMoney(math.abs(d))
end

local function sold(perDay)
	if perDay < 0.5 then return "rarely sells" end
	return "about " .. ns.FormatCount(perDay) .. " a day"
end

local function stock(days)
	if days < 1 then return "under a day" end
	local n = math.floor(days + 0.5)
	return ns.FormatCount(days) .. (n == 1 and " day" or " days")
end

-- The compared windows, by field.
local VS = { { "vsYesterday", "yesterday" }, { "vsWeek", "7 days" }, { "vsMonth", "30 days" } }

-- An item's figures on the right are { label, value, role }: role colors the
-- value (a change's "good" or "bad"; nil for the usual).
local function changeRole(v) return v > 0 and "good" or v < 0 and "bad" or nil end

local function craftItem(c, learnable)
	local each = "each"
	if c.makes and c.makes ~= 1 then each = "per craft (makes " .. c.makes .. ")" end
	local facts = { { "Profit", ns.FormatMoney(c.profit or 0) .. " " .. each } }
	local value = ns.FormatMoney(c.profit or 0) .. (c.makes and c.makes ~= 1 and " a craft" or " each")
	if c.perDay and c.perDay > 0 then
		facts[#facts + 1] = { "A day", "about " .. ns.FormatMoney(c.perDay) }
		if not learnable then value = ns.FormatMoney(c.perDay) .. " a day" end
	end
	facts[#facts + 1] = { "Sells for", ns.FormatMoney(c.sell or 0) .. " after the cut" }
	facts[#facts + 1] = { "Materials", ns.FormatMoney(c.cost or 0) }
	if c.made and #c.made > 0 then facts[#facts + 1] = { "Making your own", table.concat(c.made, ", ") } end
	if c.sold then facts[#facts + 1] = { "Sold", sold(c.sold) } end
	for _, w in ipairs(VS) do
		local v = c[w[1]]
		if v then facts[#facts + 1] = { "Profit vs " .. w[2], moneyChange(v), changeRole(v) } end
	end
	return { kind = "item", id = c.item, name = c.name, about = c.profession, value = value, facts = facts }
end

local function materialItem(m)
	local facts = { { "Price", ns.FormatMoney(m.price or 0) .. " each" } }
	local trend
	for _, w in ipairs(VS) do
		local v = m[w[1]]
		if v then
			facts[#facts + 1] = { "Price vs " .. w[2], ns.FormatTrend(v), changeRole(v) }
			trend = v -- the longest window's, beside the price in the list
		end
	end
	facts[#facts + 1] = { "Listed", ns.FormatCount(m.listed or 0) }
	if m.supplyVs then facts[#facts + 1] = { "Listed vs " .. m.supplyWindow, ns.FormatTrend(m.supplyVs) } end
	if m.sold then facts[#facts + 1] = { "Sold", sold(m.sold) } end
	if m.stockDays then facts[#facts + 1] = { "Stock", stock(m.stockDays) } end
	return { kind = "item", id = m.item, name = m.name, about = m.profession, value = ns.FormatMoney(m.price or 0),
		trend = trend, facts = facts }
end

-- Why there's no digest to show, when there isn't.
local function problem(d)
	local data = ns.DataProblem()
	if data then return data end
	if not d then
		return "Your download has no digest. Get a token with /addon in the bot's DMs and put it in your "
			.. "sync's settings (AZDG_ADDON_TOKEN): its downloads carry your digest."
	end
	if d.state == "unlinked" then
		return "Link your Battle.net account with /link in the bot's DMs: your digest follows your characters."
	elseif d.state == "noprofessions" then
		return "Choose the professions your digest follows with /link in the bot's DMs."
	elseif d.state == "unfollowed" then
		local markets = {}
		for _, m in ipairs(ns.Markets()) do markets[#markets + 1] = m.name end
		return "Trends cover the " .. table.concat(markets, " and ") .. " auction house for now, and your digest "
			.. "characters are on " .. table.concat(d.unfollowed or {}, " and ") .. "."
	elseif d.state == "nohistory" then
		return "Not enough auction house history yet: trends start once Azeroth Digest has watched the "
			.. (d.market or "") .. " auction house for a few hours."
	elseif d.state == "failed" then
		return "Azeroth Digest couldn't work out your digest for this download. The next sync tries again."
	elseif d.state ~= "ok" then
		return "This digest is newer than the addon (" .. tostring(d.state) .. "): update the addon."
	end
	return nil
end

-- The digest as the list's lines, in the digest's order. The tip is
-- ns.DigestTip's, not a line.
function ns.DigestLines(d)
	local out = {}
	local why = problem(d)
	if why then
		out[1] = { kind = "note", text = why }
		return out
	end
	if d.crafting or d.pending then
		out[#out + 1] = { kind = "heading", text = "Your crafts" }
		if d.crafting and #(d.crafts or {}) == 0 then
			out[#out + 1] = { kind = "note", text = "Nothing you craft sells for more than its materials right now. "
				.. "Recipes need their item and materials listed through most of the day to be priced." }
		end
		for _, c in ipairs(d.crafts or {}) do out[#out + 1] = craftItem(c) end
		if d.pending then
			out[#out + 1] = { kind = "note", text = "Some of your recipes are still being looked up from Battle.net, "
				.. "so they're left out for up to an hour." }
		end
	end
	if #(d.learnable or {}) > 0 then
		out[#out + 1] = { kind = "heading", text = "Recipes worth learning" }
		out[#out + 1] = { kind = "note", text = "Recipes none of your characters know yet, within reach of your "
			.. "skill, from a trainer or a pattern." }
		for _, c in ipairs(d.learnable) do out[#out + 1] = craftItem(c, true) end
	end
	if d.gathering then
		out[#out + 1] = { kind = "heading", text = "Worth farming" }
		if #(d.materials or {}) == 0 then
			out[#out + 1] = { kind = "note", text = "None of the materials you gather is listed often enough to "
				.. "follow yet." }
		end
		for _, m in ipairs(d.materials or {}) do out[#out + 1] = materialItem(m) end
	end
	if not d.crafting and not d.gathering and not d.pending then
		out[#out + 1] = { kind = "note", text = "None of your chosen professions crafts or gathers anything sold on "
			.. "the auction house. Choose others with /link." }
	end
	return out
end

-- The time-of-day tip's words and item, or nil without one.
function ns.DigestTip(d)
	local t = d and not problem(d) and d.tip
	if not t then return nil end
	local pct = math.floor(math.abs(t.change or 0) * 100 + 0.5)
	local when = upcoming(t.part, t.tomorrow)
	if t.change < 0 then
		return string.format("%s is usually %d%% cheaper %s.", t.name or "?", pct, when), t.item
	end
	return string.format("%s usually sells for %d%% more %s.", t.name or "?", pct, when), t.item
end

-- The list ---------------------------------------------------------------------------

local function settings()
	AzerothDigestDB.digestTab = AzerothDigestDB.digestTab or {}
	return AzerothDigestDB.digestTab
end

local showItem -- the right side, below

local function initLine(row, line)
	local UI = ns.UI
	if not row.Name then
		row:RegisterForClicks("LeftButtonUp")
		UI.RowHighlight(row)
		row.Selected = UI.Selected(row, { 0.25, 0.5, 1, 0.25 })
		row.Icon = row:CreateTexture(nil, "ARTWORK")
		row.Icon:SetSize(22, 22)
		row.Icon:SetPoint("LEFT", 6, 0)
		row.Name = UI.Text(row, "body", "value")
		row.Name:SetPoint("LEFT", row.Icon, "RIGHT", 8, 0)
		row.Name:SetPoint("RIGHT", row, "RIGHT", -150, 0)
		row.Value = UI.Text(row, "body", "accent")
		row.Value:SetPoint("RIGHT", row, "RIGHT", -8, 0)
		row.Trend = UI.Text(row, "small") -- colored by its sign
		row.Trend:SetPoint("RIGHT", row.Value, "LEFT", -8, 0)
		-- a heading, and with Daylight UI a thin line under it, as its own section headings have
		row.Heading = UI.Text(row, "head", "accent")
		row.Heading:SetPoint("BOTTOMLEFT", row, "BOTTOMLEFT", 4, 6)
		row.Rule = UI.Rule(row)
		row.Rule:SetPoint("BOTTOMLEFT", row, "BOTTOMLEFT", 4, 2)
		row.Rule:SetPoint("BOTTOMRIGHT", row, "BOTTOMRIGHT", -4, 2)
		row.Note = UI.Text(row, "small", "text")
		row.Note:SetPoint("LEFT", row, "LEFT", 6, 0)
		row.Note:SetPoint("RIGHT", row, "RIGHT", -6, 0)
		row.Note:SetWordWrap(true)
		for _, fs in ipairs({ row.Name, row.Heading, row.Note }) do fs:SetJustifyH("LEFT") end
		row.Name:SetWordWrap(false)
		row:SetScript("OnEnter", function(r)
			if not r.line.id then return end
			GameTooltip:SetOwner(r, "ANCHOR_RIGHT")
			GameTooltip:SetItemByID(r.line.id)
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(r)
			local link = IsModifierKeyDown() and r.line.id and select(2, C_Item.GetItemInfo(r.line.id))
			if link then return HandleModifiedItemClick(link) end
			if r.line.kind == "item" then showItem(r.line) end
		end)
	end
	row.line = line
	local item, heading = line.kind == "item", line.kind == "heading"
	for _, part in ipairs({ row.Icon, row.Name, row.Value, row.Trend }) do part:SetShown(item) end
	row.Heading:SetShown(heading)
	row.Rule:SetShown(heading)
	row.Note:SetShown(not item and not heading)
	row.Selected:SetShown(item and line == picked)
	if item then
		row.Icon:SetTexture(C_Item.GetItemIconByID(line.id))
		row.Name:SetText(line.name or ("item " .. line.id))
		row.Value:SetText(line.value)
		row.Trend:SetText(line.trend and ns.FormatTrend(line.trend) or "")
		local c = ns.TrendColor(line.trend) or UI.Color("off")
		row.Trend:SetTextColor(c[1], c[2], c[3])
	elseif heading then
		row.Heading:SetText(UI.Caps(line.text))
	else
		row.Note:SetText(line.text)
	end
end

-- The picked item -------------------------------------------------------------------

-- Fills the right side with one of the list's items, or hides it for nil.
function showItem(line)
	picked = line
	if line then settings().item = line.id end
	pane:SetShown(line ~= nil)
	box:SetDataProvider(CreateDataProvider(box.lines or {}), ScrollBoxConstants.RetainScrollPosition)
	if not line then return end
	pane.Icon:SetTexture(C_Item.GetItemIconByID(line.id))
	pane.Name:SetText(line.name or ("item " .. line.id))
	pane.About:SetText(line.about or "")
	for i = 1, MAX_FACTS do
		local fact, row = line.facts[i], pane.facts[i]
		row.Label:SetShown(fact ~= nil)
		row.Value:SetShown(fact ~= nil)
		if fact then
			row.Label:SetText(fact[1])
			row.Value:SetText(fact[2])
			local c = ns.UI.Color(fact[3] or "value")
			row.Value:SetTextColor(c[1], c[2], c[3])
		end
	end
	local why = ns.ChartProblem()
	pane.chart:Draw(why and { values = {}, empty = why } or ns.ItemChartSpec(line.id))
end

local function buildPane(p)
	local UI = ns.UI
	pane = CreateFrame("Frame", nil, p)
	pane:SetPoint("TOPLEFT", box, "TOPRIGHT", 28, 0)
	pane:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", -4, 2)
	pane.Icon = pane:CreateTexture(nil, "ARTWORK")
	pane.Icon:SetSize(36, 36)
	pane.Icon:SetPoint("TOPLEFT", pane, "TOPLEFT", 0, -2)
	pane.Name = UI.Text(pane, "head", "value")
	pane.Name:SetPoint("TOPLEFT", pane.Icon, "TOPRIGHT", 10, -1)
	pane.Name:SetPoint("RIGHT", pane, "RIGHT", 0, 0)
	pane.Name:SetJustifyH("LEFT")
	pane.Name:SetWordWrap(false)
	pane.About = UI.Text(pane, "small", "label")
	pane.About:SetPoint("TOPLEFT", pane.Name, "BOTTOMLEFT", 0, -4)

	-- the figures: a label on the left, its value on the right
	pane.facts = {}
	for i = 1, MAX_FACTS do
		local label, value = UI.Text(pane, "small", "label"), UI.Text(pane, "body")
		label:SetPoint("TOPLEFT", pane, "TOPLEFT", 0, -50 - (i - 1) * 19)
		value:SetPoint("RIGHT", pane, "RIGHT", 0, 0)
		value:SetPoint("TOP", label, "TOP", 0, 0)
		value:SetJustifyH("RIGHT")
		pane.facts[i] = { Label = label, Value = value }
	end

	local chartButton = UI.Button(pane, "Chart on Trends", 130, function()
		if picked then ns.ChartItem(picked.id) end
	end)
	chartButton:SetPoint("BOTTOMRIGHT", pane, "BOTTOMRIGHT", 0, 0)
	pane.chart = ns.CreateChart(pane)
	pane.chart.frame:SetPoint("BOTTOMLEFT", pane, "BOTTOMLEFT", 0, 30)
	pane.chart.frame:SetPoint("BOTTOMRIGHT", pane, "BOTTOMRIGHT", 0, 30)
	pane.chart.frame:SetHeight(130)
	pane:Hide()
end

-- The tab -------------------------------------------------------------------------

local function refresh()
	if not panel or not panel:IsVisible() then return end
	local d = AD.GetDigest()
	local chars = {}
	for _, c in ipairs(d and d.characters or {}) do
		chars[#chars + 1] = c.name .. ": " .. table.concat(c.professions or {}, ", ")
	end
	header:SetText("Your Azeroth Digest")
	local age = AD.DataAge()
	local about = {}
	if d and d.market then about[#about + 1] = d.market .. " auction house" end
	if #chars > 0 then about[#about + 1] = table.concat(chars, "   ") end
	if age then about[#about + 1] = "as of " .. ns.FormatAge(age) .. " ago" end
	sub:SetText(table.concat(about, "  ·  "))

	local tip, tipItem = ns.DigestTip(d)
	tipBanner:SetShown(tip ~= nil)
	tipBanner.Text:SetText(tip or "")
	tipBanner.item = tipItem
	box:ClearAllPoints()
	box:SetPoint("TOPLEFT", panel, "TOPLEFT", 0, tip and -88 or -52)
	box:SetPoint("BOTTOMLEFT", panel, "BOTTOMLEFT", 0, 2)
	box:SetWidth(LIST_WIDTH)

	-- the pick: the item picked before if it's still listed, else the first
	local lines = ns.DigestLines(d)
	local first, again
	for _, line in ipairs(lines) do
		if line.kind == "item" then
			first = first or line
			if line.id == settings().item then again = again or line end
		end
	end
	box.lines = lines
	showItem(again or first)
end

local function build(p)
	local UI = ns.UI
	panel = p
	header = UI.Text(p, "title", "title")
	header:SetPoint("TOPLEFT", p, "TOPLEFT", 6, -4)
	sub = UI.Text(p, "tiny", "off")
	sub:SetPoint("TOPLEFT", header, "BOTTOMLEFT", 0, -4)
	sub:SetPoint("RIGHT", p, "RIGHT", -6, 0)
	sub:SetJustifyH("LEFT")
	sub:SetWordWrap(false)

	-- the tip, across the top: click to chart its item
	tipBanner = CreateFrame("Button", nil, p)
	tipBanner:SetPoint("TOPLEFT", p, "TOPLEFT", 0, -52)
	tipBanner:SetPoint("TOPRIGHT", p, "TOPRIGHT", 0, -52)
	tipBanner:SetHeight(28)
	local wash = tipBanner:CreateTexture(nil, "BACKGROUND")
	wash:SetAllPoints()
	UI.Wash(wash, 0.12, { 1, 1, 1, 0.06 })
	tipBanner.Label = UI.Text(tipBanner, "tiny", "accent")
	tipBanner.Label:SetPoint("LEFT", tipBanner, "LEFT", 10, 0)
	tipBanner.Label:SetText(UI.Caps("When to buy and sell"))
	tipBanner.Text = UI.Text(tipBanner, "body", "text")
	tipBanner.Text:SetPoint("LEFT", tipBanner.Label, "RIGHT", 12, 0)
	tipBanner:SetScript("OnClick", function(b) if b.item then ns.ChartItem(b.item) end end)

	box = CreateFrame("Frame", nil, p, "WowScrollBoxList")
	local bar = CreateFrame("EventFrame", nil, p, "MinimalScrollBar")
	bar:SetPoint("TOPLEFT", box, "TOPRIGHT", 6, 0)
	bar:SetPoint("BOTTOMLEFT", box, "BOTTOMRIGHT", 6, 0)
	local view = CreateScrollBoxListLinearView()
	view:SetElementExtentCalculator(function(_, line)
		-- a long note wraps onto a third line
		if line.kind == "note" and #line.text > 110 then return 46 end
		return HEIGHTS[line.kind] or 30
	end)
	view:SetElementInitializer("Button", initLine)
	ScrollUtil.InitScrollBoxListWithScrollBar(box, bar, view)
	buildPane(p)
end

ns.AddTab("Digest", { build = build, show = refresh })

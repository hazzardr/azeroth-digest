-- The post planner: a panel beside the auction house window listing what's
-- in your bags and in your groups, each with the price to post it at, from
-- its history and its cheapest listing now (Auction.lua). It only plans:
-- you post by hand for now.
--
-- The price, for now the same rule for every group:
--   usual    the 7-day median (30-day, then the last day's, without one)
--   floor    90% of the 30-day median (of the usual price without one); the
--            usual price is never under it
--   cap      150% of the usual price
--   post at  1c under the cheapest listing, between the floor and the cap;
--            the usual price when none is listed or the cheapest is under the
--            floor (then it says to hold); the cheapest when it's yours

local _, ns = ...
local AD = ns.AD
local UI = ns.UI

local FLOOR, CAP, UNDERCUT = 0.9, 1.5, 1

local WIDTH = 440
local ROW = ns.ROW
local COLUMNS = {
	{ key = "item", title = "Item", width = 168 },
	{ key = "count", title = "Have", width = 44 },
	{ key = "cheapest", title = "Cheapest now", width = 96 },
	{ key = "price", title = "Post at", width = 96 },
}

-- The price rule --------------------------------------------------------------------

-- The plan for an item, given its search result (nil before one): a table of
-- price, usual, floor and cap in copper, why (a line saying how the price
-- was picked) and hold (true when it's better not to post now). Nil without
-- history to price it from.
function ns.PlanPrice(id, now)
	local s = AD.GetStats(id)
	local usual = s and (s.week or s.month or s.day)
	if not usual then return nil end
	local floor = math.floor((s.month or usual) * FLOOR)
	usual = math.max(usual, floor)
	local plan = { usual = usual, floor = floor, cap = math.floor(usual * CAP) }
	if not now then
		plan.price, plan.why = usual, "The usual price: scan for the cheapest listing now"
	elseif not now.cheapest then
		plan.price, plan.why = usual, "None listed: the usual price"
	elseif now.mine then
		plan.price, plan.why = now.cheapest, "The cheapest is yours: the same price"
	elseif now.cheapest - UNDERCUT < floor then
		plan.price, plan.hold = usual, true
		plan.why = "The cheapest is under your floor: hold, or post at the usual price"
	elseif now.cheapest - UNDERCUT > plan.cap then
		plan.price, plan.why = plan.cap, "The cheapest is far above usual: 150% of the usual price"
	else
		plan.price, plan.why = now.cheapest - UNDERCUT, "1c under the cheapest"
	end
	return plan
end

-- When in the day an item usually sells dearest, for the planner's tooltip.
local function timingNote(stats)
	local dear = stats and stats.dearPart and ns.PART_NAMES[stats.dearPart]
	if not dear then return nil end
	local change = stats.dearChange and string.format(" (+%d%%)", stats.dearChange) or ""
	return "Usually dearest in the " .. dear .. " ET" .. change
end

-- Your bags ---------------------------------------------------------------------------

-- The items in your bags that are in any group and could be posted (not
-- bound), with how many you have: { [itemID] = count }.
function ns.PostableItems()
	local out = {}
	for bag = 0, NUM_BAG_SLOTS or 4 do
		for slot = 1, C_Container.GetContainerNumSlots(bag) or 0 do
			local info = C_Container.GetContainerItemInfo(bag, slot)
			local id = info and info.itemID
			if id and not info.isBound and #AD.GroupsOf(id) > 0 then
				out[id] = (out[id] or 0) + (info.stackCount or 1)
			end
		end
	end
	return out
end

-- The panel ------------------------------------------------------------------------------

local panel, toggle, list, status, scanButton
local results = {}  -- itemID -> search result, this visit to the auction house
local searching = {} -- itemID -> true while its search is out
local rows = {}

local function settings()
	AzerothDigestDB.planner = AzerothDigestDB.planner or {}
	return AzerothDigestDB.planner
end

local function itemName(id) return ns.ItemName(id) or ("item " .. id) end

local function updateStatus()
	if #rows == 0 then
		status:SetText("Nothing in your bags is in a group. Put items in groups on /azdg's Groups tab.")
	else
		local scanned = 0
		for _, r in ipairs(rows) do
			if results[r.id] then scanned = scanned + 1 end
		end
		status:SetText(string.format("%d item%s, %d scanned", #rows, #rows == 1 and "" or "s", scanned))
	end
	scanButton:SetEnabled(#rows > 0)
end

local function setCell(fs, text, role)
	fs:SetText(text)
	local c = UI.Color(role)
	fs:SetTextColor(c[1], c[2], c[3])
end

local function initRow(row, r)
	if not row.cells then
		UI.RowHighlight(row)
		row.Icon = row:CreateTexture(nil, "ARTWORK")
		row.Icon:SetSize(ROW - 4, ROW - 4)
		row.Icon:SetPoint("LEFT", 2, 0)
		row.cells = {}
		local x = 0
		for i, column in ipairs(COLUMNS) do
			local fs = UI.Text(row, i == 1 and "body" or "small")
			fs:SetWordWrap(false)
			fs:SetJustifyH(i == 1 and "LEFT" or "RIGHT")
			local left = x + (i == 1 and ROW + 2 or 0)
			fs:SetPoint("LEFT", row, "LEFT", left, 0)
			fs:SetWidth(column.width - (left - x) - 6)
			row.cells[i] = fs
			x = x + column.width
		end
		row:SetScript("OnEnter", function(self)
			local p = self.r.plan
			GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
			GameTooltip:SetItemByID(self.r.id)
			if p then
				GameTooltip:AddLine(" ")
				GameTooltip:AddLine(p.why, 1, 1, 1, true)
				GameTooltip:AddDoubleLine("Usual", ns.FormatMoney(p.usual))
				GameTooltip:AddDoubleLine("Floor", ns.FormatMoney(p.floor))
				GameTooltip:AddDoubleLine("Cap", ns.FormatMoney(p.cap))
				local note = timingNote(AD.GetStats(self.r.id))
				if note then GameTooltip:AddLine(note, 0.6, 0.6, 0.6) end
			end
			GameTooltip:AddLine("Click to scan it again", 0.6, 0.6, 0.6)
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(self) ns.ScanItems({ self.r.id }, true) end)
	end
	row.r = r
	row.Icon:SetTexture(C_Item.GetItemIconByID(r.id))
	local name = ns.ItemName(r.id)
	local quality = name and C_Item.GetItemQualityByID(r.id)
	local color = quality and ITEM_QUALITY_COLORS and ITEM_QUALITY_COLORS[quality]
	row.cells[1]:SetText(name or ("item " .. r.id))
	if color then
		row.cells[1]:SetTextColor(color.r, color.g, color.b)
	else
		local off = UI.Color("off")
		row.cells[1]:SetTextColor(off[1], off[2], off[3])
	end
	setCell(row.cells[2], ns.FormatCount(r.count), "value")
	local now = results[r.id]
	if searching[r.id] then
		setCell(row.cells[3], "...", "off")
	elseif not now then
		setCell(row.cells[3], "", "off")
	elseif now.cheapest then
		setCell(row.cells[3], ns.FormatMoney(now.cheapest) .. (now.mine and " (yours)" or ""), "value")
	else
		setCell(row.cells[3], "none listed", "off")
	end
	if r.plan then
		setCell(row.cells[4], ns.FormatMoney(r.plan.price), r.plan.hold and "warn" or "value")
	else
		setCell(row.cells[4], "no history", "off")
	end
end

-- Lists your postable items again, by name, with their plans.
local function refresh()
	if not panel or not panel:IsShown() then return end
	rows = {}
	for id, count in pairs(ns.PostableItems()) do
		rows[#rows + 1] = { id = id, count = count, plan = ns.PlanPrice(id, results[id]) }
	end
	table.sort(rows, function(a, b)
		local na, nb = itemName(a.id):lower(), itemName(b.id):lower()
		if na ~= nb then return na < nb end
		return a.id < b.id
	end)
	list:SetDataProvider(CreateDataProvider(rows), ScrollBoxConstants.RetainScrollPosition)
	updateStatus()
end
ns.RefreshPlanner = refresh

-- Searches for these items' cheapest listings, the ones not scanned yet on
-- this visit (or all of them, again).
function ns.ScanItems(ids, again)
	for _, id in ipairs(ids) do
		if (again or not results[id]) and not searching[id] then
			searching[id] = true
			local sent = ns.Auction.Search(id, function(result)
				searching[id] = nil
				if result then results[id] = result end
				refresh()
			end)
			if not sent then searching[id] = nil end
		end
	end
	refresh()
end

local function setShown(on)
	settings().hidden = not on
	panel:SetShown(on)
	toggle:SetShown(not on)
	if on then refresh() end
end

-- The auction house window on screen: Daylight UI's, which holds the game's
-- aside (shown but see-through) while it's up; else the game's.
local function host()
	local daylight = _G.DaylightUIAuctionHouse
	if type(daylight) == "table" and daylight.IsShown and daylight:IsShown() then return daylight end
	return AuctionHouseFrame
end

-- Puts the panel, and the button that opens it, beside the window on screen.
local function dock()
	local h = host()
	if not h then return end
	local strata = h:GetFrameStrata()
	panel:ClearAllPoints()
	panel:SetPoint("TOPLEFT", h, "TOPRIGHT", 4, 0)
	panel:SetPoint("BOTTOMLEFT", h, "BOTTOMRIGHT", 4, 0)
	toggle:ClearAllPoints()
	toggle:SetPoint("TOPLEFT", h, "TOPRIGHT", 4, 0)
	if strata then
		panel:SetFrameStrata(strata)
		toggle:SetFrameStrata(strata)
	end
end

-- Daylight UI's window can show after the auction house opens, and the
-- player can swap it for the game's while it's open: docks again each time.
local watched
local function watchDaylight()
	local daylight = _G.DaylightUIAuctionHouse
	if watched or type(daylight) ~= "table" or not daylight.HookScript then return end
	watched = true
	local function again() if ns.Auction.IsOpen() then dock() end end
	daylight:HookScript("OnShow", again)
	daylight:HookScript("OnHide", again)
end

local closing = false -- the auction house is closing: the panel goes with it, still wanted next time

local function build()
	-- Its own window, not the game's auction house frame's child: Daylight UI keeps that frame see-through
	-- while its own window shows, and a child would be too.
	panel = CreateFrame("Frame", "AzerothDigestPlanner", UIParent,
		not UI.daylight and "BasicFrameTemplateWithInset" or nil)
	panel:SetWidth(WIDTH)
	panel:SetToplevel(true)
	panel:EnableMouse(true)
	local top
	if UI.daylight then
		UI.Skin(panel, { window = true })
		panel.Title = UI.Text(panel, "head", "title")
		panel.Title:SetPoint("TOPLEFT", panel, "TOPLEFT", 16, -14)
		UI.Close(panel, function() setShown(false) end):SetPoint("TOPRIGHT", panel, "TOPRIGHT", -10, -10)
		top = -46
	else
		panel.Title = UI.Text(panel, "body", "label")
		panel.Title:SetPoint("TOP", panel, "TOP", 0, -6)
		top = -32
	end
	panel.Title:SetText("Post planner")

	local x = 16
	for _, column in ipairs(COLUMNS) do
		local h = UI.Text(panel, "tiny", "label")
		h:SetText(column.title)
		h:SetWidth(column.width - 6 - (column.key == "item" and ROW + 2 or 0))
		h:SetJustifyH(column.key == "item" and "LEFT" or "RIGHT")
		h:SetPoint("TOPLEFT", panel, "TOPLEFT", x + (column.key == "item" and ROW + 2 or 0), top)
		x = x + column.width
	end

	list = ns.ScrollList(panel, initRow)
	list:SetPoint("TOPLEFT", panel, "TOPLEFT", 16, top - 18)
	list:SetPoint("BOTTOMRIGHT", panel, "BOTTOMRIGHT", -34, 40)

	status = UI.Text(panel, "small", "off")
	status:SetPoint("BOTTOMLEFT", panel, "BOTTOMLEFT", 16, 16)
	status:SetPoint("RIGHT", panel, "RIGHT", -110, 0)
	status:SetJustifyH("LEFT")
	scanButton = UI.Button(panel, "Scan", 80, function()
		local ids = {}
		for i, r in ipairs(rows) do ids[i] = r.id end
		ns.ScanItems(ids)
	end)
	scanButton:SetPoint("BOTTOMRIGHT", panel, "BOTTOMRIGHT", -16, 10)

	-- Shown again from a button beside the auction house window.
	toggle = UI.Button(UIParent, "Planner", 80, function() setShown(true) end)

	-- Closed by its own close button (the game's look has the template's): it stays closed, the button
	-- beside the auction house opens it again. Closed with the auction house, it's wanted next time.
	panel:SetScript("OnHide", function()
		if not closing and not panel:IsShown() then
			settings().hidden = true
			toggle:Show()
		end
	end)
	panel:RegisterEvent("BAG_UPDATE_DELAYED")
	panel:RegisterEvent("ITEM_DATA_LOAD_RESULT") -- names that were loading
	panel:SetScript("OnEvent", refresh)
end

ns.Auction.WhenOpened(function()
	if not AuctionHouseFrame and not _G.DaylightUIAuctionHouse then return end
	if not panel then build() end
	watchDaylight()
	results, searching = {}, {}
	dock()
	setShown(not settings().hidden)
end)

ns.Auction.WhenClosed(function()
	results, searching = {}, {}
	if not panel then return end
	closing = true
	panel:Hide()
	toggle:Hide()
	closing = false
end)

ns.WhenGroupsChanged(function() refresh() end)

ns.commands.planner = {
	help = "planner - show or hide the post planner beside the auction house",
	fn = function()
		if not panel or not ns.Auction.IsOpen() then return ns.Print("open the auction house first") end
		setShown(not panel:IsShown())
	end,
}

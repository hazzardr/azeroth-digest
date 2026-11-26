-- The post planner: a panel beside the auction house window listing what's
-- in your bags and in your groups, each with the price to post it at, from
-- its history and its cheapest listing now (Auction.lua). It only plans:
-- you post by hand for now.
--
-- The price is Pricing.lua's, by the item's operation (Operations.lua). With Daylight UI's auction house, its
-- Sell tab has the same prices (DaylightAH.lua), so the panel starts closed
-- beside it.

local _, ns = ...
local AD = ns.AD
local UI = ns.UI

local ROW = ns.ROW
-- The money columns fit "123g 45s 67c" and its coins.
local COLUMNS = {
	{ key = "item", title = "Item", width = 168 },
	{ key = "count", title = "Have", width = 44 },
	{ key = "post", title = "To post", width = 52 },
	{ key = "cheapest", title = "Cheapest now", width = 124 },
	{ key = "price", title = "Post at", width = 124 },
}
-- The columns, with the list's margins (16 left, 34 right with its scroll bar) round them.
local WIDTH = 16 + 34
for _, column in ipairs(COLUMNS) do WIDTH = WIDTH + column.width end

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
				GameTooltip:AddDoubleLine("Usual", ns.FormatMoney(p.usual))
				GameTooltip:AddDoubleLine("Floor", ns.FormatMoney(p.floor))
				GameTooltip:AddDoubleLine("Cap", ns.FormatMoney(p.cap))
				local opLine, warning = ns.OperationLines(p)
				if opLine then GameTooltip:AddLine(opLine, 0.6, 0.6, 0.6) end
				if warning then GameTooltip:AddLine(warning, 1, 0.6, 0.2, true) end
				local note = timingNote(AD.GetStats(self.r.id))
				if note then GameTooltip:AddLine(note, 0.6, 0.6, 0.6) end
			end
			local q = self.r.quantity
			if q and q.why then GameTooltip:AddLine(q.why, 0.6, 0.6, 0.6) end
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
	-- how many to post: "..." until your auctions are read, when the rules need them
	local q = r.quantity
	setCell(row.cells[3], q and ns.FormatCount(q.post) or "...", (not q or q.post == 0) and "off" or "value")
	local now = results[r.id]
	if searching[r.id] then
		setCell(row.cells[4], "...", "off")
	elseif not now then
		setCell(row.cells[4], "", "off")
	elseif now.cheapest then
		setCell(row.cells[4], ns.FormatMoney(now.cheapest) .. (now.mine and " (yours)" or ""), "value")
	else
		setCell(row.cells[4], "none listed", "off")
	end
	if r.plan then
		setCell(row.cells[5], ns.FormatMoney(r.plan.price), r.plan.hold and "warn" or "value")
	else
		setCell(row.cells[5], "no history", "off")
	end
end

-- Lists your postable items again, by name, with their plans.
local function refresh()
	if not panel or not panel:IsShown() then return end
	rows = {}
	for id, count in pairs(ns.PostableItems()) do
		rows[#rows + 1] = { id = id, count = count, plan = ns.PlanPrice(id, results[id]),
			quantity = ns.PlanQuantity(count, ns.OperationFor(id), ns.Auction.Owned(id)) }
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

-- The auction house window on screen: Daylight UI's while it's up
-- (DaylightAH.lua says when; it holds the game's aside, see-through), else
-- the game's.
local function host()
	return ns.DaylightAuctionWindow and ns.DaylightAuctionWindow() or AuctionHouseFrame
end

local function besideDaylight() return host() ~= AuctionHouseFrame end

-- Whether the panel is wanted beside the window on screen: beside Daylight
-- UI's, closed until it's opened there (its Sell tab has the same prices);
-- beside the game's, open until it's closed there.
local function wanted()
	local s = settings()
	if besideDaylight() then return s.daylightOpen == true end
	return not s.hidden
end

local function remember(on)
	if besideDaylight() then settings().daylightOpen = on else settings().hidden = not on end
end

local quiet = false -- shown or hidden by the addon, not the player

local function show(on)
	quiet = true
	panel:SetShown(on)
	toggle:SetShown(not on)
	quiet = false
	if on then refresh() end
end

local function setShown(on)
	remember(on)
	show(on)
end

-- Puts the panel, and the button that opens it, beside the window on
-- screen, shown or closed as it's wanted there.
local function dock()
	local h = host()
	if not h then return end
	panel:ClearAllPoints()
	panel:SetPoint("TOPLEFT", h, "TOPRIGHT", 4, 0)
	panel:SetPoint("BOTTOMLEFT", h, "BOTTOMRIGHT", 4, 0)
	toggle:ClearAllPoints()
	toggle:SetPoint("TOPLEFT", h, "TOPRIGHT", 4, 0)
	local strata = h:GetFrameStrata()
	if strata then
		panel:SetFrameStrata(strata)
		toggle:SetFrameStrata(strata)
	end
	show(wanted())
end

-- Docks again: Daylight UI's window shows after the auction house opens,
-- and the player can swap it for the game's while it's open.
function ns.DockPlanner()
	if panel and ns.Auction.IsOpen() then dock() end
end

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
	-- beside the auction house opens it again.
	panel:SetScript("OnHide", function()
		if not quiet and not panel:IsShown() then
			remember(false)
			toggle:Show()
		end
	end)
	panel:RegisterEvent("BAG_UPDATE_DELAYED")
	panel:RegisterEvent("ITEM_DATA_LOAD_RESULT") -- names that were loading
	panel:SetScript("OnEvent", refresh)
end

ns.Auction.WhenOpened(function()
	if not host() then return end
	if not panel then build() end
	results, searching = {}, {}
	dock()
end)

ns.Auction.WhenClosed(function()
	results, searching = {}, {}
	if not panel then return end
	show(false)
	toggle:Hide()
end)

ns.WhenGroupsChanged(function() refresh() end)
ns.WhenOperationsChanged(function() refresh() end)
ns.Auction.WhenOwnedChanged(function() refresh() end)

ns.commands.planner = {
	help = "planner - show or hide the post planner beside the auction house",
	fn = function()
		if not panel or not ns.Auction.IsOpen() then return ns.Print("open the auction house first") end
		setShown(not panel:IsShown())
	end,
}

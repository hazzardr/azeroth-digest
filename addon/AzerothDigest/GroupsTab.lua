-- The window's Groups tab: your groups on the left, the chosen one's items on
-- the right with their history. Drag an item from your bags onto the items,
-- or onto a group in the list, to add it; right-click an item to take it out.

local _, ns = ...
local AD = ns.AD

local ROW = 22
local LIST_WIDTH = 190

-- The items table's columns. key is the stats field (or "name"); kind says
-- how it's shown. Sorting by a column puts the items without a value last.
local COLUMNS = {
	-- They add up to 656, inside the items list's 685 at the window's width.
	{ key = "name", title = "Item", width = 200 },
	{ key = "month", title = "30-day median", width = 95, kind = "money" },
	{ key = "week", title = "7-day median", width = 95, kind = "money" },
	{ key = "trendMonth", title = "30-day trend", width = 72, kind = "trend" },
	{ key = "trendWeek", title = "7-day trend", width = 72, kind = "trend" },
	{ key = "sold", title = "Sold a day", width = 66, kind = "count" },
	{ key = "supply", title = "Listed", width = 56, kind = "count" },
}

local UP, DOWN = { 0.3, 0.9, 0.3 }, { 0.95, 0.35, 0.3 }

local panel           -- the tab's frame, once built
local selected        -- the chosen group's saved name, or nil
local groupBox, itemBox, headers, empty, dropZone, renameButton, deleteButton

local function settings()
	AzerothDigestDB.groupsTab = AzerothDigestDB.groupsTab or { sort = "name" }
	return AzerothDigestDB.groupsTab
end

-- Items ----------------------------------------------------------------------------

local function cell(row, column)
	local font = column.key == "name" and "GameFontHighlight" or "GameFontHighlightSmall"
	local fs = row:CreateFontString(nil, "OVERLAY", font)
	fs:SetWordWrap(false)
	fs:SetJustifyH(column.key == "name" and "LEFT" or "RIGHT")
	return fs
end

local function formatCell(column, stats)
	local v = stats and stats[column.key]
	if v == nil then return "", nil end
	if column.kind == "money" then return ns.FormatMoney(v), nil end
	if column.kind == "trend" then
		local pct = math.floor(v * 100 + 0.5)
		return ns.FormatTrend(v), pct > 0 and UP or pct < 0 and DOWN or nil
	end
	if column.key == "sold" then return "~" .. ns.FormatCount(v), nil end
	return ns.FormatCount(v), nil
end

local function itemLink(id)
	local _, link = C_Item.GetItemInfo(id)
	return link
end

local function initItemRow(row, item)
	if not row.cells then
		row:RegisterForClicks("LeftButtonUp", "RightButtonUp")
		row:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight", "ADD")
		row.Icon = row:CreateTexture(nil, "ARTWORK")
		row.Icon:SetSize(ROW - 4, ROW - 4)
		row.Icon:SetPoint("LEFT", 2, 0)
		row.cells = {}
		local x = 0
		for i, column in ipairs(COLUMNS) do
			local fs = cell(row, column)
			local left = x + (i == 1 and ROW + 2 or 0)
			fs:SetPoint("LEFT", row, "LEFT", left, 0)
			fs:SetWidth(column.width - (left - x) - 6)
			row.cells[i] = fs
			x = x + column.width
		end
		row:SetScript("OnEnter", function(self)
			GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
			GameTooltip:SetItemByID(self.item.id)
			GameTooltip:AddLine("Right-click to take it out of the group", 0.6, 0.6, 0.6)
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(self, button)
			if button == "RightButton" then
				ns.ChangeGroupItems(selected, { self.item.id }, true)
			else
				local link = itemLink(self.item.id)
				if link then HandleModifiedItemClick(link) end
			end
		end)
		row:SetScript("OnReceiveDrag", function() ns.DropOnGroup(selected) end)
	end
	row.item = item
	row.Icon:SetTexture(C_Item.GetItemIconByID(item.id))
	local quality = C_Item.GetItemQualityByID(item.id)
	local color = quality and ITEM_QUALITY_COLORS and ITEM_QUALITY_COLORS[quality]
	row.cells[1]:SetText(item.name or ("item " .. item.id))
	if color and item.name then
		row.cells[1]:SetTextColor(color.r, color.g, color.b)
	else
		row.cells[1]:SetTextColor(0.6, 0.6, 0.6)
	end
	for i = 2, #COLUMNS do
		local text, c = formatCell(COLUMNS[i], item.stats)
		row.cells[i]:SetText(text)
		local rgb = c or { 1, 1, 1 }
		row.cells[i]:SetTextColor(rgb[1], rgb[2], rgb[3])
	end
end

-- Sorts by the chosen column, items without a value last whichever way, then
-- by name, items whose name hasn't loaded last.
local function sortItems(items)
	local s = settings()
	local key, desc = s.sort or "name", s.desc
	local function name(it) return (it.name or ""):lower() end
	table.sort(items, function(a, b)
		local va, vb
		if key == "name" then
			va, vb = a.name and name(a), b.name and name(b)
		else
			va, vb = a.stats and a.stats[key], b.stats and b.stats[key]
		end
		if va ~= nil and vb ~= nil and va ~= vb then
			if desc then return va > vb end
			return va < vb
		end
		if (va == nil) ~= (vb == nil) then return va ~= nil end
		if (a.name == nil) ~= (b.name == nil) then return a.name ~= nil end -- not loaded yet: last
		if name(a) ~= name(b) then return name(a) < name(b) end
		return a.id < b.id
	end)
end

local function updateHeaders()
	local s = settings()
	for i, header in ipairs(headers) do
		local on = COLUMNS[i].key == (s.sort or "name")
		header.Arrow:SetShown(on)
		if on and s.desc then
			header.Arrow:SetTexCoord(0, 1, 0, 1)
		elseif on then
			header.Arrow:SetTexCoord(0, 1, 1, 0)
		end
	end
end

local function refreshItems()
	local items = {}
	if selected then
		for _, id in ipairs(AD.GroupItems(selected)) do
			items[#items + 1] = { id = id, name = ns.ItemName(id), stats = AD.GetStats(id) }
		end
	end
	sortItems(items)
	itemBox:SetDataProvider(CreateDataProvider(items), ScrollBoxConstants.RetainScrollPosition)
	updateHeaders()
	if not selected then
		empty:SetText(#AD.GroupNames() == 0 and "No groups yet. Make one with New, then drag items from your bags onto it."
			or "Pick a group on the left.")
	elseif #items == 0 then
		empty:SetText("Nothing in " .. selected .. " yet. Drag items from your bags here.")
	else
		empty:SetText("")
	end
end

-- Groups -----------------------------------------------------------------------------

local function initGroupRow(row, name)
	if not row.Name then
		row:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight", "ADD")
		row.Selected = row:CreateTexture(nil, "BACKGROUND")
		row.Selected:SetAllPoints()
		row.Selected:SetColorTexture(0.25, 0.5, 1, 0.25)
		row.Name = row:CreateFontString(nil, "OVERLAY", "GameFontHighlight")
		row.Name:SetPoint("LEFT", 6, 0)
		row.Name:SetPoint("RIGHT", -34, 0)
		row.Name:SetJustifyH("LEFT")
		row.Name:SetWordWrap(false)
		row.Count = row:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
		row.Count:SetPoint("RIGHT", -6, 0)
		row:SetScript("OnClick", function(self)
			if GetCursorInfo() == "item" then return ns.DropOnGroup(self.name) end
			ns.SelectGroup(self.name)
		end)
		row:SetScript("OnReceiveDrag", function(self) ns.DropOnGroup(self.name) end)
	end
	row.name = name
	row.Name:SetText(name)
	row.Count:SetText(ns.GroupSize(name))
	row.Selected:SetShown(name == selected)
end

local function refreshGroups()
	local names = AD.GroupNames()
	if selected and not ns.FindGroup(selected) then selected = nil end
	if not selected and names[1] then selected = names[1] end
	settings().group = selected
	groupBox:SetDataProvider(CreateDataProvider(names), ScrollBoxConstants.RetainScrollPosition)
	renameButton:SetEnabled(selected ~= nil)
	deleteButton:SetEnabled(selected ~= nil)
end

local function refresh()
	if not panel or not panel:IsVisible() then return end
	refreshGroups()
	refreshItems()
end

function ns.SelectGroup(name)
	selected = ns.FindGroup(name)
	refresh()
end

-- Adds the item on the cursor to a group, when there is one.
function ns.DropOnGroup(name)
	local kind, id = GetCursorInfo()
	if kind ~= "item" or not id or not name then return end
	ClearCursor()
	local n, saved = ns.ChangeGroupItems(name, { id }, false)
	if not n then return ns.Print(saved) end
	if n == 0 then ns.Print((ns.ItemName(id) or "That item") .. " is already in " .. saved) end
end

-- Dialogs ----------------------------------------------------------------------------

-- Keeps a dialog open (returning true) when the name doesn't work, saying why.
local function named(fn)
	return function(dialog)
		local ok, why = fn(dialog:GetEditBox():GetText(), dialog.data)
		if not ok then
			ns.Print(why)
			return true
		end
		ns.SelectGroup(ok)
	end
end

local function nameDialog(text, fn)
	local accept = named(fn)
	return {
		text = text,
		button1 = ACCEPT or "Accept",
		button2 = CANCEL or "Cancel",
		hasEditBox = 1,
		maxLetters = 40,
		OnAccept = accept,
		EditBoxOnEnterPressed = function(editBox)
			local dialog = editBox:GetParent()
			if not accept(dialog) then dialog:Hide() end
		end,
		EditBoxOnEscapePressed = function(editBox) editBox:GetParent():Hide() end,
		OnShow = function(dialog, data)
			dialog:GetEditBox():SetText(data or "")
			dialog:GetEditBox():HighlightText()
			dialog:GetEditBox():SetFocus()
		end,
		timeout = 0,
		whileDead = 1,
		hideOnEscape = 1,
	}
end

local function dialogs()
	StaticPopupDialogs.AZDG_NEW_GROUP = nameDialog("Name the new group:", function(name) return ns.NewGroup(name) end)
	StaticPopupDialogs.AZDG_RENAME_GROUP = nameDialog("Rename %s to:", function(name, old)
		return ns.RenameGroup(old, name)
	end)
	StaticPopupDialogs.AZDG_DELETE_GROUP = {
		text = "Delete the group %s? Its items stay in your bags.",
		button1 = DELETE or "Delete",
		button2 = CANCEL or "Cancel",
		OnAccept = function(_, data) ns.DeleteGroup(data) end,
		timeout = 0,
		whileDead = 1,
		hideOnEscape = 1,
		showAlert = 1,
	}
end

-- Building -------------------------------------------------------------------------

local function scrollList(parent, init)
	local box = CreateFrame("Frame", nil, parent, "WowScrollBoxList")
	local bar = CreateFrame("EventFrame", nil, parent, "MinimalScrollBar")
	bar:SetPoint("TOPLEFT", box, "TOPRIGHT", 6, 0)
	bar:SetPoint("BOTTOMLEFT", box, "BOTTOMRIGHT", 6, 0)
	local view = CreateScrollBoxListLinearView()
	view:SetElementExtent(ROW)
	view:SetElementInitializer("Button", init)
	ScrollUtil.InitScrollBoxListWithScrollBar(box, bar, view)
	return box
end

local function button(parent, text, width, onClick)
	local b = CreateFrame("Button", nil, parent, "UIPanelButtonTemplate")
	b:SetSize(width, 22)
	b:SetText(text)
	b:SetScript("OnClick", onClick)
	return b
end

local function build(p)
	panel = p
	dialogs()

	-- The group list, with its buttons under it.
	local newButton = button(p, "New", 58, function() StaticPopup_Show("AZDG_NEW_GROUP") end)
	newButton:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 2)
	renameButton = button(p, "Rename", 64, function()
		if selected then StaticPopup_Show("AZDG_RENAME_GROUP", selected, nil, selected) end
	end)
	renameButton:SetPoint("LEFT", newButton, "RIGHT", 2, 0)
	deleteButton = button(p, "Delete", 60, function()
		if selected then StaticPopup_Show("AZDG_DELETE_GROUP", selected, nil, selected) end
	end)
	deleteButton:SetPoint("LEFT", renameButton, "RIGHT", 2, 0)
	groupBox = scrollList(p, initGroupRow)
	groupBox:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -2)
	groupBox:SetPoint("BOTTOMRIGHT", p, "BOTTOMLEFT", LIST_WIDTH, 30)

	-- The items table: a header for each column, which sorts by it.
	local left = LIST_WIDTH + 24
	headers = {}
	local x = left
	for i, column in ipairs(COLUMNS) do
		local h = CreateFrame("Button", nil, p)
		h:SetSize(column.width, 20)
		h:SetPoint("TOPLEFT", p, "TOPLEFT", x, -2)
		h:SetNormalFontObject(GameFontNormalSmall)
		h:SetHighlightFontObject(GameFontHighlightSmall)
		h:SetText(column.title)
		local text = h:GetFontString()
		text:ClearAllPoints()
		if i == 1 then
			text:SetPoint("LEFT", h, "LEFT", ROW + 2, 0)
		else
			text:SetPoint("RIGHT", h, "RIGHT", -6, 0)
		end
		h.Arrow = h:CreateTexture(nil, "OVERLAY")
		h.Arrow:SetAtlas("auctionhouse-ui-sortarrow", true)
		if i == 1 then
			h.Arrow:SetPoint("LEFT", text, "RIGHT", 3, 0)
		else
			h.Arrow:SetPoint("RIGHT", text, "LEFT", -3, 0)
		end
		h:SetScript("OnClick", function()
			local s = settings()
			if s.sort == column.key then
				s.desc = not s.desc
			else
				-- Numbers start biggest first, names A to Z.
				s.sort, s.desc = column.key, column.key ~= "name"
			end
			refreshItems()
		end)
		headers[i] = h
		x = x + column.width
	end
	itemBox = scrollList(p, initItemRow)
	itemBox:SetPoint("TOPLEFT", p, "TOPLEFT", left, -24)
	itemBox:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", -18, 2)

	empty = p:CreateFontString(nil, "OVERLAY", "GameFontDisable")
	empty:SetPoint("TOPLEFT", itemBox, "TOPLEFT", 20, -40)
	empty:SetPoint("TOPRIGHT", itemBox, "TOPRIGHT", -20, -40)

	-- While an item is on the cursor, the items side takes it for the chosen
	-- group wherever it's dropped, rows or empty space alike.
	dropZone = CreateFrame("Button", nil, p)
	dropZone:SetAllPoints(itemBox)
	dropZone:SetFrameLevel(itemBox:GetFrameLevel() + 20)
	local glow = dropZone:CreateTexture(nil, "BACKGROUND")
	glow:SetAllPoints()
	glow:SetColorTexture(0.25, 0.5, 1, 0.12)
	dropZone.Text = dropZone:CreateFontString(nil, "OVERLAY", "GameFontNormalLarge")
	dropZone.Text:SetPoint("CENTER")
	dropZone:SetScript("OnReceiveDrag", function() ns.DropOnGroup(selected) end)
	dropZone:SetScript("OnClick", function() ns.DropOnGroup(selected) end)
	dropZone:Hide()

	-- Names and icons arrive after the game loads an item.
	local pending = false
	p:RegisterEvent("GET_ITEM_INFO_RECEIVED")
	p:RegisterEvent("CURSOR_CHANGED")
	p:SetScript("OnEvent", function(_, event)
		if event == "CURSOR_CHANGED" then
			local holding = GetCursorInfo() == "item" and selected ~= nil
			if holding then dropZone.Text:SetText("Drop to add to " .. selected) end
			dropZone:SetShown(holding)
		elseif not pending then
			pending = true
			C_Timer.After(0.2, function()
				pending = false
				if panel:IsVisible() then refreshItems() end
			end)
		end
	end)
	p:SetScript("OnHide", function() dropZone:Hide() end)

	selected = ns.FindGroup(settings().group)
end

ns.AddTab("Groups", { build = build, show = refresh })

-- Changes from /azdg group or a drop show right away.
ns.WhenGroupsChanged(function(what, name, old)
	if what == "rename" and selected == old then selected = name end
	refresh()
end)


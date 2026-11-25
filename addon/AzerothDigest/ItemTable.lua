-- A table of items with their history, sortable by column: the Groups tab's
-- items and the Trends tab's list. ns.CreateItemTable(parent, opts) makes one;
-- position its .frame, then give it item IDs with :SetItems.
--
--   opts.settings     the AzerothDigestDB key its sort is saved under
--   opts.sort, opts.desc   the sort before one is chosen
--   opts.hint         a grey line at the bottom of an item's tooltip
--   opts.onClick      fn(id, button) for a click that isn't a modified one
--   opts.onDrop       fn() when something is dropped on a row
--   opts.isSelected   fn(id): show the row as picked
--   opts.onNames      fn() after names that were loading arrive

local _, ns = ...
local AD = ns.AD

local ROW = 22
ns.ROW = ROW

-- key is the stats field (or "name"); kind says how it's shown. They add up
-- to 656, the width the window leaves for a table beside the Groups list.
local COLUMNS = {
	{ key = "name", title = "Item", width = 200 },
	{ key = "month", title = "30-day median", width = 95, kind = "money" },
	{ key = "week", title = "7-day median", width = 95, kind = "money" },
	{ key = "trendMonth", title = "30-day trend", width = 72, kind = "trend" },
	{ key = "trendWeek", title = "7-day trend", width = 72, kind = "trend" },
	{ key = "sold", title = "Sold a day", width = 66, kind = "count" },
	{ key = "supply", title = "Listed", width = 56, kind = "count" },
}
ns.TABLE_WIDTH = 656 + 24 -- with the scroll bar

-- A trend's color: good (green) up, bad (red) down, nil for none (under half
-- a percent).
function ns.TrendColor(f)
	local pct = f and math.floor(f * 100 + 0.5) or 0
	return pct > 0 and ns.UI.Color("good") or pct < 0 and ns.UI.Color("bad") or nil
end

local function formatCell(column, stats)
	local v = stats and stats[column.key]
	if v == nil then return "", nil end
	if column.kind == "money" then return ns.FormatMoney(v), nil end
	if column.kind == "trend" then return ns.FormatTrend(v), ns.TrendColor(v) end
	if column.key == "sold" then return "~" .. ns.FormatCount(v), nil end
	return ns.FormatCount(v), nil
end

local function itemLink(id)
	local _, link = C_Item.GetItemInfo(id)
	return link
end

-- A scrolling list of ROW-high buttons, init(row, element) filling each.
function ns.ScrollList(parent, init)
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

local Table = {}
Table.__index = Table

function Table:Settings()
	local key = self.opts.settings
	AzerothDigestDB[key] = AzerothDigestDB[key] or {}
	local s = AzerothDigestDB[key]
	if s.sort == nil then s.sort, s.desc = self.opts.sort or "name", self.opts.desc end
	return s
end

-- Sorts by the chosen column, items without a value last whichever way, then
-- by name, items whose name hasn't loaded last.
function Table:Sort(items)
	local s = self:Settings()
	local key, desc = s.sort, s.desc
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

function Table:InitRow(row, item)
	local opts = self.opts
	if not row.cells then
		row:RegisterForClicks("LeftButtonUp", "RightButtonUp")
		ns.UI.RowHighlight(row)
		row.Picked = ns.UI.Selected(row, { 0.25, 0.5, 1, 0.25 })
		row.Icon = row:CreateTexture(nil, "ARTWORK")
		row.Icon:SetSize(ROW - 4, ROW - 4)
		row.Icon:SetPoint("LEFT", 2, 0)
		row.cells = {}
		local x = 0
		for i, column in ipairs(COLUMNS) do
			local fs = ns.UI.Text(row, i == 1 and "body" or "small") -- colored by InitRow
			fs:SetWordWrap(false)
			fs:SetJustifyH(i == 1 and "LEFT" or "RIGHT")
			local left = x + (i == 1 and ROW + 2 or 0)
			fs:SetPoint("LEFT", row, "LEFT", left, 0)
			fs:SetWidth(column.width - (left - x) - 6)
			row.cells[i] = fs
			x = x + column.width
		end
		row:SetScript("OnEnter", function(r)
			GameTooltip:SetOwner(r, "ANCHOR_RIGHT")
			GameTooltip:SetItemByID(r.item.id)
			if opts.hint then GameTooltip:AddLine(opts.hint, 0.6, 0.6, 0.6) end
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(r, button)
			local link = button == "LeftButton" and IsModifierKeyDown() and itemLink(r.item.id)
			if link then return HandleModifiedItemClick(link) end
			if opts.onClick then opts.onClick(r.item.id, button) end
		end)
		row:SetScript("OnReceiveDrag", function() if opts.onDrop then opts.onDrop() end end)
	end
	row.item = item
	if not item.name then ns.ItemName(item.id) end
	row.Picked:SetShown(opts.isSelected ~= nil and opts.isSelected(item.id))
	row.Icon:SetTexture(C_Item.GetItemIconByID(item.id))
	local quality = C_Item.GetItemQualityByID(item.id)
	local color = quality and ITEM_QUALITY_COLORS and ITEM_QUALITY_COLORS[quality]
	row.cells[1]:SetText(item.name or ("item " .. item.id))
	if color and item.name then
		row.cells[1]:SetTextColor(color.r, color.g, color.b)
	else
		local off = ns.UI.Color("off")
		row.cells[1]:SetTextColor(off[1], off[2], off[3])
	end
	for i = 2, #COLUMNS do
		local text, c = formatCell(COLUMNS[i], item.stats)
		row.cells[i]:SetText(text)
		local rgb = c or ns.UI.Color("value")
		row.cells[i]:SetTextColor(rgb[1], rgb[2], rgb[3])
	end
end

function Table:UpdateHeaders()
	local s = self:Settings()
	for i, header in ipairs(self.headers) do
		local on = COLUMNS[i].key == s.sort
		header.Arrow:SetShown(on)
		if on and s.desc then
			header.Arrow:SetTexCoord(0, 1, 0, 1)
		elseif on then
			header.Arrow:SetTexCoord(0, 1, 1, 0)
		end
	end
end

-- Shows these item IDs, sorted. Names are asked for as their rows show.
function Table:SetItems(ids)
	self.ids = ids
	self:Refresh()
end

-- Shows only the items whose name has text in it, any letter case ("" for
-- every item), from the next SetItems or Refresh. Only a loaded name can
-- match, so the first search of a list asks for every name in it; they show
-- as they arrive. Each item's name is asked for once: the Trends tab's every
-- item is a new list each time, and asking for thousands again on each key
-- churned the game's item cache.
function Table:SetFilter(text)
	self.filter = (text or ""):lower():gsub("^%s+", ""):gsub("%s+$", "")
	if self.filter == "" then return end
	self.asked = self.asked or {}
	for _, id in ipairs(self.ids or {}) do
		if not self.asked[id] then
			self.asked[id] = true
			ns.ItemName(id)
		end
	end
end

-- Sorts and shows the items again: their names may have loaded, the sort,
-- filter or selection changed.
function Table:Refresh()
	local items, filter = {}, self.filter or ""
	for _, id in ipairs(self.ids or {}) do
		-- names load as their rows show (InitRow), not all at once for every item
		local name = ns.ItemName(id, true)
		if filter == "" or (name and name:lower():find(filter, 1, true)) then
			items[#items + 1] = { id = id, name = name, stats = AD.GetStats(id) }
		end
	end
	self:Sort(items)
	self.items = items
	self.box:SetDataProvider(CreateDataProvider(items), ScrollBoxConstants.RetainScrollPosition)
	self:UpdateHeaders()
end

-- Shows the same items in the same order again, for a change of selection.
function Table:Redraw()
	self.box:SetDataProvider(CreateDataProvider(self.items or {}), ScrollBoxConstants.RetainScrollPosition)
end

-- The item IDs in the order shown.
function Table:Shown()
	local ids = {}
	for i, it in ipairs(self.items or {}) do ids[i] = it.id end
	return ids
end

function ns.CreateItemTable(parent, opts)
	local t = setmetatable({ opts = opts, headers = {} }, Table)
	local f = CreateFrame("Frame", nil, parent)
	t.frame = f
	local x = 0
	for i, column in ipairs(COLUMNS) do
		local h = ns.UI.HeaderButton(f, column.title)
		h:SetSize(column.width, 20)
		h:SetPoint("TOPLEFT", f, "TOPLEFT", x, 0)
		local text = h:GetFontString()
		text:ClearAllPoints()
		h.Arrow = h:CreateTexture(nil, "OVERLAY")
		h.Arrow:SetAtlas("auctionhouse-ui-sortarrow", true)
		if i == 1 then
			text:SetPoint("LEFT", h, "LEFT", ROW + 2, 0)
			h.Arrow:SetPoint("LEFT", text, "RIGHT", 3, 0)
		else
			text:SetPoint("RIGHT", h, "RIGHT", -6, 0)
			h.Arrow:SetPoint("RIGHT", text, "LEFT", -3, 0)
		end
		h:SetScript("OnClick", function()
			local s = t:Settings()
			if s.sort == column.key then
				s.desc = not s.desc
			else
				-- Numbers start biggest first, names A to Z.
				s.sort, s.desc = column.key, column.key ~= "name"
			end
			t:Refresh()
		end)
		t.headers[i] = h
		x = x + column.width
	end
	t.box = ns.ScrollList(f, function(row, item) t:InitRow(row, item) end)
	t.box:SetPoint("TOPLEFT", f, "TOPLEFT", 0, -22)
	t.box:SetPoint("BOTTOMRIGHT", f, "BOTTOMRIGHT", -18, 0)

	-- Names and icons arrive after the game loads an item: ITEM_DATA_LOAD_RESULT for the loads ns.ItemName
	-- asks for, GET_ITEM_INFO_RECEIVED for GetItemInfo's.
	local pending = false
	f:RegisterEvent("ITEM_DATA_LOAD_RESULT")
	f:RegisterEvent("GET_ITEM_INFO_RECEIVED")
	f:SetScript("OnEvent", function()
		if pending then return end
		pending = true
		C_Timer.After(0.2, function()
			pending = false
			if f:IsVisible() then
				t:Refresh()
				if opts.onNames then opts.onNames() end
			end
		end)
	end)
	return t
end

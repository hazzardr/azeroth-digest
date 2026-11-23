-- The window's Ledger tab: the ledger (Ledger.lua), picked by period and
-- character and searched by name, two ways:
--
--   Entries  each entry, newest first, picked by kind too, with what they add
--            up to under them. Hover over one for its item's totals across
--            the whole ledger.
--   By item  a row for each item: what it sold and was bought for, the margin
--            and profit, and how much of what was put up sold, sortable by
--            column (profit first: the best flips). Under it, a chart of gold
--            in less gold out, added up day by day over the last 30 days: for
--            every item shown, or the one clicked.

local _, ns = ...
local UI = ns.UI

local ROW = ns.ROW
local DAY = 24 * 3600
local CHART_DAYS = 30
local CHART_HEIGHT = 150

local VIEWS = { { key = "entries", label = "Entries" }, { key = "items", label = "By item" } }
local KINDS = { { key = "all", label = "Everything" }, { key = "sold", label = "Sold" }, { key = "bought", label = "Bought" },
	{ key = "posted", label = "Posted" }, { key = "cancelled", label = "Cancelled" }, { key = "expired", label = "Expired" } }
local PERIODS = { { key = "all", label = "All time" }, { key = "day", label = "Last 24 hours", span = DAY },
	{ key = "week", label = "Last 7 days", span = 7 * DAY }, { key = "month", label = "Last 30 days", span = 30 * DAY } }
local ALL_CHARS = { key = "all", label = "All characters" }
local KIND_WORDS = { sold = "Sold", bought = "Bought", posted = "Posted", cancelled = "Cancelled", expired = "Expired" }
local KIND_ROLE = { sold = "good", bought = "warn", posted = "value", cancelled = "off", expired = "off" }
local ENTRY_COLUMNS = {
	{ title = "When", width = 100 }, { title = "What", width = 76 }, { title = "Item", width = 230 },
	{ title = "Count", width = 60, right = true }, { title = "Each", width = 110, right = true },
	{ title = "Total", width = 120, right = true }, { title = "Character", width = 150 },
}
local ITEM_COLUMNS = {
	{ key = "name", title = "Item", width = 220 },
	{ key = "sold", title = "Sold", width = 66, kind = "count" },
	{ key = "soldEach", title = "Sold each", width = 110, kind = "money",
		tip = "What each sold for on average, after the auction house's cut" },
	{ key = "bought", title = "Bought", width = 66, kind = "count" },
	{ key = "boughtEach", title = "Bought each", width = 110, kind = "money", tip = "What you paid each on average" },
	{ key = "margin", title = "Margin", width = 100, kind = "signed", tip = "Sold each less bought each" },
	{ key = "profit", title = "Profit", width = 120, kind = "signed",
		tip = "What the sales brought after the cut, less what you paid for that many (for an item you bought)" },
	{ key = "sells", title = "Sells", width = 70, kind = "share",
		tip = "How much of what sold or expired sold (cancels don't count: they're mostly reposts)" },
}

local panel, entriesPane, itemsPane, entryList, itemList, chart, chartTitle, totals, empty
local viewDropdown, kindDropdown, periodDropdown, charDropdown
local itemHeaders = {}
local filter = ""
local picked -- the By item row clicked: its key

local function settings()
	AzerothDigestDB.ledgerTab = AzerothDigestDB.ledgerTab or {}
	local s = AzerothDigestDB.ledgerTab
	s.view = s.view or "entries"
	s.kind = s.kind or "all"
	s.period = s.period or "all"
	s.char = s.char or "all"
	if s.sort == nil then s.sort, s.desc = "profit", true end
	return s
end

local function money(v) return v and ns.FormatMoney(v) or "" end

-- Copper with a minus sign when it's under nothing.
local function signedMoney(v)
	if not v then return "" end
	return (v < 0 and "-" or "") .. ns.FormatMoney(math.abs(v))
end

-- An item's totals across the ledger, by its ID or, without one, its name:
-- sold and bought { count, total, net (sold, after the cut) }.
function ns.LedgerTotals(item, name)
	local out = { sold = { count = 0, total = 0, net = 0 }, bought = { count = 0, total = 0 } }
	for _, e in ipairs(ns.LedgerEntries()) do
		local same = (item and e.item == item) or (not item and name and e.name == name)
		local t = same and out[e.kind]
		if t and e.total then
			t.count = t.count + (e.count or 0)
			t.total = t.total + e.total
			if t.net then t.net = t.net + e.total - (e.cut or 0) end
		end
	end
	return out
end

-- Which item an entry is about: its ID, or, for an entry with only the name
-- (a sale's mail, say), the ID another entry in the ledger or in entries has
-- with that name, or else the name. fn(e) -> key, item ID or nil.
local function itemKeys(entries)
	local idOf = {}
	for _, list in ipairs({ ns.LedgerEntries(), entries }) do
		for _, e in ipairs(list) do
			if e.item and e.name then idOf[e.name] = e.item end
		end
	end
	return function(e)
		local id = e.item or (e.name and idOf[e.name])
		return id or e.name, id
	end
end

-- Entries summed up by item, in the order they first show: { key (see
-- itemKeys), item, name, sold, soldNet (after the cut), soldEach, bought,
-- boughtTotal, boughtEach, margin, profit, posted, cancelled, expired, sells
-- (the share of sold and expired units that sold) }. Counts are units.
function ns.LedgerSummary(entries)
	local keyOf = itemKeys(entries)
	local byKey, out = {}, {}
	for _, e in ipairs(entries) do
		local key, id = keyOf(e)
		if key then
			local s = byKey[key]
			if not s then
				s = { key = key, item = id, sold = 0, soldNet = 0, bought = 0, boughtTotal = 0, posted = 0, cancelled = 0,
					expired = 0 }
				byKey[key] = s
				out[#out + 1] = s
			end
			s.name = s.name or e.name
			local n = e.count or 1
			if e.kind == "sold" and e.total then
				s.sold, s.soldNet = s.sold + n, s.soldNet + e.total - (e.cut or 0)
			elseif e.kind == "bought" and e.total then
				s.bought, s.boughtTotal = s.bought + n, s.boughtTotal + e.total
			elseif s[e.kind] then
				s[e.kind] = s[e.kind] + n
			end
		end
	end
	for _, s in ipairs(out) do
		if s.sold > 0 then
			s.soldEach = math.floor(s.soldNet / s.sold)
			s.profit = s.soldNet - (s.bought > 0 and math.floor(s.boughtTotal * s.sold / s.bought) or 0)
		end
		if s.bought > 0 then s.boughtEach = math.floor(s.boughtTotal / s.bought) end
		if s.soldEach and s.boughtEach then s.margin = s.soldEach - s.boughtEach end
		if s.sold + s.expired > 0 then s.sells = s.sold / (s.sold + s.expired) end
	end
	return out
end

-- The start of t's day, local time.
local function dayStart(t)
	local d = date("*t", t)
	return t - (d.hour * 3600 + d.min * 60 + d.sec)
end

-- Gold in less gold out over the last 30 days and today, from entries: { from
-- (when the first day starts), values (slot -> the sum through that day: 0-29
-- the days, 30 today; none without a sale or purchase), days (slot -> { sold
-- (after the cut), bought }) }.
function ns.LedgerDaily(entries, now)
	local from = dayStart(now) - CHART_DAYS * DAY
	local days, any = {}, false
	for slot = 0, CHART_DAYS do days[slot] = { sold = 0, bought = 0 } end
	for _, e in ipairs(entries) do
		local slot = e.t and e.total and math.floor((e.t - from) / DAY)
		local d = slot and days[math.min(slot, CHART_DAYS)]
		if d and slot >= 0 and (e.kind == "sold" or e.kind == "bought") then
			any = true
			if e.kind == "sold" then d.sold = d.sold + e.total - (e.cut or 0) else d.bought = d.bought + e.total end
		end
	end
	local values, sum = {}, 0
	if any then
		for slot = 0, CHART_DAYS do
			sum = sum + days[slot].sold - days[slot].bought
			values[slot] = sum
		end
	end
	return { from = from, values = values, days = days }
end

-- Filtering ------------------------------------------------------------------------------

-- The characters in the ledger, A to Z.
local function characters()
	local seen, out = {}, {}
	for _, e in ipairs(ns.LedgerEntries()) do
		if e.char and not seen[e.char] then
			seen[e.char] = true
			out[#out + 1] = e.char
		end
	end
	table.sort(out)
	return out
end

-- The character picked, or "all" (for one that's not in the ledger now too).
local function pickedChar()
	local want = settings().char
	for _, c in ipairs(characters()) do
		if c == want then return want end
	end
	return "all"
end

local function spanOf(key)
	for _, p in ipairs(PERIODS) do
		if p.key == key then return p.span end
	end
	return nil
end

-- The entries for the character and search picked, oldest first; with
-- opts.kind, of the kind picked too, and with opts.period, in the period.
local function pickedEntries(opts)
	local s, out = settings(), {}
	local char = pickedChar()
	local span = opts.period and spanOf(s.period)
	local since = span and (time() - span)
	for _, e in ipairs(ns.LedgerEntries()) do
		local name = (e.name or ""):lower()
		if (char == "all" or e.char == char) and (filter == "" or name:find(filter, 1, true))
			and (not opts.kind or s.kind == "all" or e.kind == s.kind)
			and (not since or (e.t or 0) >= since) then
			out[#out + 1] = e
		end
	end
	return out
end

-- "sold $X after a $Y cut, bought $Z" for entries, as parts.
local function moneyParts(entries, parts)
	local sold, cut, bought = 0, 0, 0
	for _, e in ipairs(entries) do
		if e.kind == "sold" and e.total then sold, cut = sold + e.total, cut + (e.cut or 0) end
		if e.kind == "bought" and e.total then bought = bought + e.total end
	end
	if sold > 0 then parts[#parts + 1] = "sold " .. ns.FormatMoney(sold - cut) .. " after a " .. ns.FormatMoney(cut) .. " cut" end
	if bought > 0 then parts[#parts + 1] = "bought " .. ns.FormatMoney(bought) end
	return parts
end

-- Rows -----------------------------------------------------------------------------------

local function paint(fs, text, role)
	fs:SetText(text or "")
	local c = UI.Color(role or "value")
	fs:SetTextColor(c[1], c[2], c[3])
end

-- A row's cells under columns, left to right.
local function makeCells(row, columns, bodyColumn)
	row.cells = {}
	local x = 0
	for i, column in ipairs(columns) do
		local fs = UI.Text(row, i == bodyColumn and "body" or "small")
		fs:SetWordWrap(false)
		local right = column.right or (column.kind ~= nil)
		fs:SetJustifyH(right and "RIGHT" or "LEFT")
		fs:SetPoint("LEFT", row, "LEFT", x + 4, 0)
		fs:SetWidth(column.width - 10)
		row.cells[i] = fs
		x = x + column.width
	end
end

local function itemLink(id)
	local _, link = C_Item.GetItemInfo(id)
	return link
end

local function initEntryRow(row, e)
	if not row.cells then
		UI.RowHighlight(row)
		makeCells(row, ENTRY_COLUMNS, 3)
		row:SetScript("OnEnter", function(self)
			local en = self.e
			GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
			if en.item then GameTooltip:SetItemByID(en.item) else GameTooltip:AddLine(tostring(en.name)) end
			local t = ns.LedgerTotals(en.item, en.name)
			GameTooltip:AddLine(" ")
			if t.sold.count > 0 then
				GameTooltip:AddDoubleLine(string.format("Sold %s", ns.FormatCount(t.sold.count)),
					ns.FormatMoney(math.floor(t.sold.net / t.sold.count)) .. " each after the cut")
			end
			if t.bought.count > 0 then
				GameTooltip:AddDoubleLine(string.format("Bought %s", ns.FormatCount(t.bought.count)),
					ns.FormatMoney(math.floor(t.bought.total / t.bought.count)) .. " each")
			end
			if t.sold.count > 0 and t.bought.count > 0 then
				local margin = math.floor(t.sold.net / t.sold.count) - math.floor(t.bought.total / t.bought.count)
				GameTooltip:AddDoubleLine("Margin", signedMoney(margin) .. " each")
			end
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
	end
	row.e = e
	local cells = row.cells
	paint(cells[1], date("%b %d %H:%M", e.t), "off")
	paint(cells[2], KIND_WORDS[e.kind] or e.kind, KIND_ROLE[e.kind])
	paint(cells[3], e.name or (e.item and ns.ItemName(e.item)) or ("item " .. tostring(e.item)))
	paint(cells[4], e.count and ns.FormatCount(e.count) or "")
	paint(cells[5], money(e.unit))
	paint(cells[6], money(e.total))
	paint(cells[7], e.char, "off")
end

local refresh

local function itemCell(column, s)
	local v = s[column.key]
	if column.key == "name" then return s.name or (s.item and ns.ItemName(s.item)) or ("item " .. tostring(s.item)), nil end
	if v == nil or (column.kind == "count" and v == 0) then return "", "off" end
	if column.kind == "count" then return ns.FormatCount(v), nil end
	if column.kind == "money" then return ns.FormatMoney(v), nil end
	if column.kind == "share" then return math.floor(v * 100 + 0.5) .. "%", nil end
	return signedMoney(v), v > 0 and "good" or v < 0 and "bad" or nil
end

local function initItemRow(row, s)
	if not row.cells then
		row:RegisterForClicks("LeftButtonUp")
		UI.RowHighlight(row)
		row.Picked = UI.Selected(row, { 0.25, 0.5, 1, 0.25 })
		makeCells(row, ITEM_COLUMNS, 1)
		row:SetScript("OnEnter", function(self)
			local it = self.s
			GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
			if it.item then GameTooltip:SetItemByID(it.item) else GameTooltip:AddLine(tostring(it.name)) end
			GameTooltip:AddLine(" ")
			for _, k in ipairs({ "posted", "sold", "expired", "cancelled", "bought" }) do
				if it[k] > 0 then GameTooltip:AddDoubleLine(KIND_WORDS[k], ns.FormatCount(it[k])) end
			end
			GameTooltip:AddLine(picked == it.key and "Click to chart every item again" or "Click to chart it alone",
				0.6, 0.6, 0.6)
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(self, button)
			local link = button == "LeftButton" and IsModifierKeyDown() and self.s.item and itemLink(self.s.item)
			if link then return HandleModifiedItemClick(link) end
			picked = picked ~= self.s.key and self.s.key or nil
			refresh()
		end)
	end
	row.s = s
	row.Picked:SetShown(picked == s.key)
	for i, column in ipairs(ITEM_COLUMNS) do
		local text, role = itemCell(column, s)
		paint(row.cells[i], text, role)
	end
end

-- Sorts by the column picked, items without a value last whichever way, then
-- by name.
local function sortItems(items)
	local s = settings()
	local key, desc = s.sort, s.desc
	local function name(it) return (it.name or ""):lower() end
	table.sort(items, function(a, b)
		local va, vb
		if key == "name" then va, vb = name(a), name(b) else va, vb = a[key], b[key] end
		if va ~= nil and vb ~= nil and va ~= vb then
			if desc then return va > vb end
			return va < vb
		end
		if (va == nil) ~= (vb == nil) then return va ~= nil end
		if name(a) ~= name(b) then return name(a) < name(b) end
		return tostring(a.key) < tostring(b.key)
	end)
end

local function updateHeaders()
	local s = settings()
	for i, h in ipairs(itemHeaders) do
		local on = ITEM_COLUMNS[i].key == s.sort
		h.Arrow:SetShown(on)
		if on and s.desc then h.Arrow:SetTexCoord(0, 1, 0, 1) elseif on then h.Arrow:SetTexCoord(0, 1, 1, 0) end
	end
end

-- Drawing --------------------------------------------------------------------------------

local function dayLabel(from, slot)
	if slot == CHART_DAYS then return "Today" end
	local t = from + slot * DAY + DAY / 2 -- midday: a clock change can't push it into the next day
	return date("%b ", t) .. tonumber(date("%d", t))
end

local function drawChart(entries, items)
	local of
	for _, it in ipairs(items) do
		if it.key == picked then of = it end
	end
	if picked and not of then picked = nil end -- not shown now
	local mine = entries
	if of then
		local keyOf = itemKeys(entries)
		mine = {}
		for _, e in ipairs(entries) do
			if keyOf(e) == of.key then mine[#mine + 1] = e end
		end
	end
	local daily = ns.LedgerDaily(mine, time())
	chartTitle:SetText(string.format("%s: gold in less gold out, last 30 days%s",
		of and (of.name or ("item " .. tostring(of.item))) or "Every item shown",
		of and "" or " (click an item to chart it alone)"))
	chart:Draw({
		from = daily.from,
		values = daily.values,
		baseline = { value = 0, label = "Even" },
		format = signedMoney,
		label = function(slot) return dayLabel(daily.from, slot) end,
		none = "nothing sold or bought",
		detail = function(slot)
			local d = daily.days[slot]
			if d.sold == 0 and d.bought == 0 then return "Nothing sold or bought" end
			return string.format("Sold %s after the cut, bought %s", ns.FormatMoney(d.sold), ns.FormatMoney(d.bought))
		end,
		empty = "Nothing sold or bought in the last 30 days",
	})
end

local function showEntries()
	local rows = {}
	local entries = pickedEntries({ kind = true, period = true })
	for i = #entries, 1, -1 do rows[#rows + 1] = entries[i] end
	entryList:SetDataProvider(CreateDataProvider(rows), ScrollBoxConstants.RetainScrollPosition)
	totals:SetText(table.concat(moneyParts(rows, { string.format("%d entr%s", #rows, #rows == 1 and "y" or "ies") }), ", "))
	return #rows
end

local function showItems()
	local items = ns.LedgerSummary(pickedEntries({ period = true }))
	sortItems(items)
	drawChart(pickedEntries({}), items)
	itemList:SetDataProvider(CreateDataProvider(items), ScrollBoxConstants.RetainScrollPosition)
	updateHeaders()
	local profit = 0
	for _, it in ipairs(items) do profit = profit + (it.profit or 0) end
	local parts = { string.format("%d item%s", #items, #items == 1 and "" or "s") }
	if profit ~= 0 then parts[#parts + 1] = "profit " .. signedMoney(profit) end
	totals:SetText(table.concat(moneyParts(pickedEntries({ period = true }), parts), ", "))
	return #items
end

function refresh()
	if not panel or not panel:IsVisible() then return end
	local s = settings()
	local byItem = s.view == "items"
	entriesPane:SetShown(not byItem)
	itemsPane:SetShown(byItem)
	kindDropdown.frame:SetShown(not byItem)
	periodDropdown.frame:ClearAllPoints()
	periodDropdown.frame:SetPoint("LEFT", (byItem and viewDropdown or kindDropdown).frame, "RIGHT", 8, 0)
	charDropdown:Refresh()
	local n = byItem and showItems() or showEntries()
	if #ns.LedgerEntries() == 0 then
		empty:SetText("Nothing yet. What you post, cancel, buy and sell at the auction house shows here;"
			.. " sales and purchases once you open your mailbox.")
	elseif n == 0 then
		empty:SetText(byItem and "No items like that." or "No entries like that.")
	else
		empty:SetText("")
	end
end

-- Building -------------------------------------------------------------------------------

local function dropdown(p, width, items, key)
	return UI.Dropdown(p, width, {
		items = items,
		current = function() return settings()[key] end,
		pick = function(k)
			settings()[key] = k
			refresh()
		end,
	})
end

local function buildEntries(pane)
	local x = 0
	for _, column in ipairs(ENTRY_COLUMNS) do
		local h = UI.Text(pane, "tiny", "label")
		h:SetText(UI.Caps(column.title))
		h:SetWidth(column.width - 10)
		h:SetJustifyH(column.right and "RIGHT" or "LEFT")
		h:SetPoint("TOPLEFT", pane, "TOPLEFT", x + 4, -8)
		x = x + column.width
	end
	entryList = ns.ScrollList(pane, initEntryRow)
	entryList:SetPoint("TOPLEFT", pane, "TOPLEFT", 0, -24)
	entryList:SetPoint("BOTTOMRIGHT", pane, "BOTTOMRIGHT", -20, 0)
end

local function buildItems(pane)
	local x = 0
	for i, column in ipairs(ITEM_COLUMNS) do
		local h = UI.HeaderButton(pane, column.title)
		h:SetSize(column.width, 20)
		h:SetPoint("TOPLEFT", pane, "TOPLEFT", x, -2)
		local text = h:GetFontString()
		text:ClearAllPoints()
		h.Arrow = h:CreateTexture(nil, "OVERLAY")
		h.Arrow:SetAtlas("auctionhouse-ui-sortarrow", true)
		if column.kind then
			text:SetPoint("RIGHT", h, "RIGHT", -6, 0)
			h.Arrow:SetPoint("RIGHT", text, "LEFT", -3, 0)
		else
			text:SetPoint("LEFT", h, "LEFT", 4, 0)
			h.Arrow:SetPoint("LEFT", text, "RIGHT", 3, 0)
		end
		h:SetScript("OnClick", function()
			local s = settings()
			if s.sort == column.key then
				s.desc = not s.desc
			else
				s.sort, s.desc = column.key, column.key ~= "name" -- numbers biggest first, names A to Z
			end
			refresh()
		end)
		if column.tip then
			h:HookScript("OnEnter", function(self)
				GameTooltip:SetOwner(self, "ANCHOR_TOP")
				GameTooltip:AddLine(column.title, 1, 1, 1)
				GameTooltip:AddLine(column.tip, nil, nil, nil, true)
				GameTooltip:Show()
			end)
			h:HookScript("OnLeave", function() GameTooltip:Hide() end)
		end
		itemHeaders[i] = h
		x = x + column.width
	end
	chart = ns.CreateChart(pane)
	chart.frame:SetPoint("BOTTOMLEFT", pane, "BOTTOMLEFT", 0, 0)
	chart.frame:SetPoint("BOTTOMRIGHT", pane, "BOTTOMRIGHT", 0, 0)
	chart.frame:SetHeight(CHART_HEIGHT)
	chartTitle = UI.Text(pane, "small", "label")
	chartTitle:SetPoint("BOTTOMLEFT", chart.frame, "TOPLEFT", 2, 4)
	chartTitle:SetPoint("BOTTOMRIGHT", chart.frame, "TOPRIGHT", -2, 4)
	chartTitle:SetJustifyH("LEFT")
	chartTitle:SetWordWrap(false)
	itemList = ns.ScrollList(pane, initItemRow)
	itemList:SetPoint("TOPLEFT", pane, "TOPLEFT", 0, -24)
	itemList:SetPoint("BOTTOMRIGHT", chart.frame, "TOPRIGHT", -20, 22)
end

local function build(p)
	panel = p
	local label = UI.Text(p, "body", "label")
	label:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -6)
	label:SetText("Show")
	viewDropdown = dropdown(p, 100, function() return VIEWS end, "view")
	viewDropdown.frame:SetPoint("LEFT", label, "RIGHT", 8, 0)
	kindDropdown = dropdown(p, 120, function() return KINDS end, "kind")
	kindDropdown.frame:SetPoint("LEFT", viewDropdown.frame, "RIGHT", 8, 0)
	periodDropdown = dropdown(p, 130, function() return PERIODS end, "period")
	periodDropdown.frame:SetPoint("LEFT", kindDropdown.frame, "RIGHT", 8, 0)
	charDropdown = UI.Dropdown(p, 170, {
		items = function()
			local out = { ALL_CHARS }
			for _, c in ipairs(characters()) do out[#out + 1] = { key = c, label = c } end
			return out
		end,
		current = pickedChar,
		pick = function(k)
			settings().char = k
			refresh()
		end,
	})
	charDropdown.frame:SetPoint("LEFT", periodDropdown.frame, "RIGHT", 8, 0)
	local search = UI.Search(p, 170, "Item name", function(text)
		filter = (text or ""):lower():gsub("^%s+", ""):gsub("%s+$", "")
		refresh()
	end)
	search:SetPoint("LEFT", charDropdown.frame, "RIGHT", 16, 0)

	for _, make in ipairs({ buildEntries, buildItems }) do
		local pane = CreateFrame("Frame", nil, p)
		pane:SetPoint("TOPLEFT", p, "TOPLEFT", 0, -30)
		pane:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", 0, 22)
		make(pane)
		if make == buildEntries then entriesPane = pane else itemsPane = pane end
	end
	totals = UI.Text(p, "small", "off")
	totals:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 4)
	empty = UI.Text(p, "body", "off")
	empty:SetPoint("TOPLEFT", p, "TOPLEFT", 20, -94)
	empty:SetPoint("TOPRIGHT", p, "TOPRIGHT", -20, -94)
end

ns.AddTab("Ledger", { build = build, show = refresh })
ns.WhenLedgerChanged(refresh)

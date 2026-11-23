-- The window's Ledger tab: the ledger's entries (Ledger.lua), newest first,
-- picked by kind and searched by name, with what they add up to under them.
-- Hover over one for its item's totals: what it sold and was bought for on
-- average, and the margin between them.

local _, ns = ...
local UI = ns.UI

local ROW = ns.ROW
local KINDS = { { key = "all", label = "Everything" }, { key = "sold", label = "Sold" }, { key = "bought", label = "Bought" },
	{ key = "posted", label = "Posted" }, { key = "cancelled", label = "Cancelled" }, { key = "expired", label = "Expired" } }
local KIND_WORDS = { sold = "Sold", bought = "Bought", posted = "Posted", cancelled = "Cancelled", expired = "Expired" }
local KIND_ROLE = { sold = "good", bought = "warn", posted = "value", cancelled = "off", expired = "off" }
local COLUMNS = {
	{ title = "When", width = 100 }, { title = "What", width = 76 }, { title = "Item", width = 230 },
	{ title = "Count", width = 60, right = true }, { title = "Each", width = 110, right = true },
	{ title = "Total", width = 120, right = true }, { title = "Character", width = 150 },
}

local panel, list, kindDropdown, totals, empty
local filter = ""

local function settings()
	AzerothDigestDB.ledgerTab = AzerothDigestDB.ledgerTab or {}
	local s = AzerothDigestDB.ledgerTab
	s.kind = s.kind or "all"
	return s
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

local function money(v) return v and ns.FormatMoney(v) or "" end

local function initRow(row, e)
	if not row.cells then
		UI.RowHighlight(row)
		row.cells = {}
		local x = 0
		for i, column in ipairs(COLUMNS) do
			local fs = UI.Text(row, i == 3 and "body" or "small")
			fs:SetWordWrap(false)
			fs:SetJustifyH(column.right and "RIGHT" or "LEFT")
			fs:SetPoint("LEFT", row, "LEFT", x + 4, 0)
			fs:SetWidth(column.width - 10)
			row.cells[i] = fs
			x = x + column.width
		end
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
				GameTooltip:AddDoubleLine("Margin", (margin < 0 and "-" or "") .. ns.FormatMoney(math.abs(margin)) .. " each")
			end
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
	end
	row.e = e
	local cells = row.cells
	local function set(i, text, role)
		cells[i]:SetText(text or "")
		local c = UI.Color(role or "value")
		cells[i]:SetTextColor(c[1], c[2], c[3])
	end
	set(1, date("%b %d %H:%M", e.t), "off")
	set(2, KIND_WORDS[e.kind] or e.kind, KIND_ROLE[e.kind])
	set(3, e.name or (e.item and ns.ItemName(e.item)) or ("item " .. tostring(e.item)), "value")
	set(4, e.count and ns.FormatCount(e.count) or "")
	set(5, money(e.unit))
	set(6, money(e.total))
	set(7, e.char, "off")
end

-- The entries shown: the kind picked, the search, newest first.
local function shown()
	local kind, out = settings().kind, {}
	local entries = ns.LedgerEntries()
	for i = #entries, 1, -1 do
		local e = entries[i]
		local name = (e.name or ""):lower()
		if (kind == "all" or e.kind == kind) and (filter == "" or name:find(filter, 1, true)) then
			out[#out + 1] = e
		end
	end
	return out
end

local function refresh()
	if not panel or not panel:IsVisible() then return end
	local rows = shown()
	list:SetDataProvider(CreateDataProvider(rows), ScrollBoxConstants.RetainScrollPosition)
	local sold, cut, bought = 0, 0, 0
	for _, e in ipairs(rows) do
		if e.kind == "sold" and e.total then sold, cut = sold + e.total, cut + (e.cut or 0) end
		if e.kind == "bought" and e.total then bought = bought + e.total end
	end
	local parts = { string.format("%d entr%s", #rows, #rows == 1 and "y" or "ies") }
	if sold > 0 then parts[#parts + 1] = "sold " .. ns.FormatMoney(sold - cut) .. " after a " .. ns.FormatMoney(cut) .. " cut" end
	if bought > 0 then parts[#parts + 1] = "bought " .. ns.FormatMoney(bought) end
	totals:SetText(table.concat(parts, ", "))
	if #ns.LedgerEntries() == 0 then
		empty:SetText("Nothing yet. What you post, cancel, buy and sell at the auction house shows here;"
			.. " sales and purchases once you open your mailbox.")
	elseif #rows == 0 then
		empty:SetText("No entries like that.")
	else
		empty:SetText("")
	end
end

local function build(p)
	panel = p
	local label = UI.Text(p, "body", "label")
	label:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -6)
	label:SetText("Show")
	kindDropdown = UI.Dropdown(p, 140, {
		items = function() return KINDS end,
		current = function() return settings().kind end,
		pick = function(key)
			settings().kind = key
			refresh()
		end,
	})
	kindDropdown.frame:SetPoint("LEFT", label, "RIGHT", 8, 0)
	local search = UI.Search(p, 180, "Item name", function(text)
		filter = (text or ""):lower():gsub("^%s+", ""):gsub("%s+$", "")
		refresh()
	end)
	search:SetPoint("LEFT", kindDropdown.frame, "RIGHT", 16, 0)

	local x = 0
	for _, column in ipairs(COLUMNS) do
		local h = UI.Text(p, "tiny", "label")
		h:SetText(UI.Caps(column.title))
		h:SetWidth(column.width - 10)
		h:SetJustifyH(column.right and "RIGHT" or "LEFT")
		h:SetPoint("TOPLEFT", p, "TOPLEFT", x + 4, -38)
		x = x + column.width
	end
	list = ns.ScrollList(p, initRow)
	list:SetPoint("TOPLEFT", p, "TOPLEFT", 0, -54)
	list:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", -20, 22)
	totals = UI.Text(p, "small", "off")
	totals:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 4)
	empty = UI.Text(p, "body", "off")
	empty:SetPoint("TOPLEFT", list, "TOPLEFT", 20, -40)
	empty:SetPoint("TOPRIGHT", list, "TOPRIGHT", -20, -40)
end

ns.AddTab("Ledger", { build = build, show = refresh })
ns.WhenLedgerChanged(refresh)

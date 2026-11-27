-- The window's Shuffles tab: the shuffles (Shuffles.lua), by the column
-- picked (profit to start), the ones you can do first among equals. Show the profitable
-- ones (over a profit typed in) or every one, every recipe or the ones your
-- characters know, any materials or the ones you have (with how many times
-- they make it, and the profit in all), and search by name or material. Hover
-- over one for what goes in and comes out; click it to chart it on Trends.
-- Forget drops a character's profession.

local _, ns = ...
local AD = ns.AD
local UI = ns.UI

local ROW = ns.ROW

local SHOWS = { { key = "profitable", label = "Profitable" }, { key = "all", label = "Everything" } }
local RECIPES = { { key = "all", label = "All recipes" }, { key = "known", label = "Recipes I know" } }
local USES = { { key = "any", label = "Any materials" }, { key = "mine", label = "My materials" } }
local COLUMNS = {
	{ key = "name", title = "Make", width = 220 },
	{ key = "who", title = "Known by", width = 90 },
	{ key = "canMake", title = "Can make", width = 60, kind = "count",
		tip = "How many times your bags and bank make it: by the materials you have (thread and the like you'd buy don't count), so none without its main material" },
	{ key = "cost", title = "Cost", width = 95, kind = "money",
		tip = "What goes in, at the usual prices (the 7-day median): for a craft, the bot's cost of its materials (with vendors' prices) when it has one" },
	{ key = "worth", title = "Comes out", width = 95, kind = "money",
		tip = "What comes out at the usual prices, after the auction house's cut. Disenchanting's is an estimate." },
	{ key = "profit", title = "Profit", width = 95, kind = "signed", tip = "Comes out less the cost, each time" },
	{ key = "total", title = "In all", width = 95, kind = "signed", tip = "The profit for as many as you can make" },
	{ key = "margin", title = "Margin", width = 55, kind = "share", tip = "Profit as a share of the cost" },
	{ key = "sold", title = "Sells a day", width = 70, kind = "count",
		tip = "How many sell a day of what comes out (for disenchanting, what it's worth most for)" },
}

local panel, list, totals, empty
local headers = {}
local filter = ""

local function settings()
	AzerothDigestDB.shufflesTab = AzerothDigestDB.shufflesTab or {}
	local s = AzerothDigestDB.shufflesTab
	s.show = s.show or "profitable"
	s.recipes = s.recipes or "all"
	s.uses = s.uses or "any"
	if s.sort == nil then s.sort, s.desc = "profit", true end
	return s
end

-- A count or chance with its half: 1.5, 99.5, 3.
local function amount(n)
	if n == math.floor(n) then return ns.FormatCount(n) end
	return (string.format("%.1f", n):gsub("0$", ""):gsub("%.$", ""))
end

local function name(id) return ns.ItemName(id) or ("item " .. id) end
local function shortChar(c) return (c:gsub("%-.*$", "")) end

-- A shuffle's name and who can do it, for its row and search.
local function nameOf(r)
	if r.kind == "essence" then return r.count == 3 and "Combine: " .. name(r.item) or "Split: 3 " .. name(r.item) end
	if r.makes ~= 1 then return string.format("%s x%s", name(r.item), amount(r.makes)) end
	return name(r.item)
end
local function whoOf(r)
	if not r.knownBy then return "" end
	local first = shortChar(r.knownBy[1])
	return #r.knownBy > 1 and string.format("%s +%d", first, #r.knownBy - 1) or first
end

-- Whether search is in a shuffle's name or one of its materials' names.
local function matches(r, search)
	if search == "" or r.name:lower():find(search, 1, true) then return true end
	for _, id in ipairs(r.kind == "essence" and { r.from } or {}) do
		if name(id):lower():find(search, 1, true) then return true end
	end
	for _, m in ipairs(r.mats or {}) do
		if name(m[1]):lower():find(search, 1, true) then return true end
	end
	return false
end

-- The shuffles shown: the filters applied, by the column picked (those
-- without a value last), then the ones you can do first, then by name.
function ns.ShufflesShown(rows, s, search)
	local out = {}
	for _, r in ipairs(rows) do
		r.name, r.who = nameOf(r), whoOf(r)
		local stats = AD.GetStats(r.main)
		r.sold = stats and stats.sold
		r.canMake = ns.CanMake(r)
		r.total = r.profit and r.canMake and r.canMake > 0 and r.profit * r.canMake or nil
		local ok = (s.recipes ~= "known" or r.known)
			and (s.show == "all" or (r.profit and r.profit > (s.minProfit or 0)))
			and (s.uses ~= "mine" or (r.canMake or 0) > 0)
			and matches(r, search)
		if ok then out[#out + 1] = r end
	end
	local key, desc = s.sort, s.desc
	table.sort(out, function(a, b)
		local va, vb = a[key], b[key]
		if key == "name" or key == "who" then va, vb = va:lower(), vb:lower() end
		if va ~= nil and vb ~= nil and va ~= vb then
			if desc then return va > vb end
			return va < vb
		end
		if (va == nil) ~= (vb == nil) then return va ~= nil end
		if a.known ~= b.known then return a.known end
		if a.name ~= b.name then return a.name < b.name end
		return a.key < b.key
	end)
	return out
end

local function money(v) return v and ns.FormatMoney(v) or "" end
local function signedMoney(v)
	if not v then return "" end
	return (v < 0 and "-" or "") .. ns.FormatMoney(math.abs(v))
end

local function cell(column, r)
	local v = r[column.key]
	if column.kind == nil then return v or "", column.key == "who" and "off" or nil end
	if v == nil then return "", "off" end
	if column.kind == "money" then return money(v), nil end
	if column.kind == "share" then return math.floor(v * 100 + 0.5) .. "%", nil end
	if column.key == "canMake" then return v > 0 and ns.FormatCount(v) or "", v > 0 and nil or "off" end
	if column.kind == "count" then return "~" .. ns.FormatCount(v), nil end
	return signedMoney(v), v > 0 and "good" or v < 0 and "bad" or nil
end

local function paint(fs, text, role)
	fs:SetText(text or "")
	local c = UI.Color(role or "value")
	fs:SetTextColor(c[1], c[2], c[3])
end

-- ", you have 12" for a material in your bags and bank.
local function having(id)
	local n = C_Item.GetItemCount(id, true) or 0
	return n > 0 and (", you have " .. ns.FormatCount(n)) or ""
end

-- Hover: what goes in and what comes out.
local function tooltip(owner, r)
	local tt = GameTooltip
	tt:SetOwner(owner, "ANCHOR_RIGHT")
	tt:SetItemByID(r.item)
	tt:AddLine(" ")
	if r.kind == "essence" then
		tt:AddDoubleLine(string.format("In: %d %s%s", r.count, name(r.from), having(r.from)), money(r.cost))
		tt:AddDoubleLine(string.format("Out: %d %s", r.makes, name(r.item)), money(r.worth) .. " after the cut")
		tt:AddLine("Right-click the essences in your bags to combine or split them.", 0.6, 0.6, 0.6, true)
	else
		for _, m in ipairs(r.mats or {}) do
			local each, made = ns.ShuffleMaterialCost(r, m[1])
			tt:AddDoubleLine(string.format("%s %s%s", ns.FormatCount(m[2]), name(m[1]), having(m[1])),
				each and money(math.floor(each * m[2] + 0.5)) or "no price")
			local v = r.via and r.via[m[1]]
			if v then
				local parts = {}
				for _, vm in ipairs(v.mats) do
					parts[#parts + 1] = string.format("%s %s%s", ns.FormatCount(vm[2]), name(vm[1]), having(vm[1]))
				end
				tt:AddLine(string.format("    %s from %s%s", made and "made" or "or made", table.concat(parts, ", "),
					v.makes ~= 1 and string.format(" (makes %s)", amount(v.makes)) or ""), 0.6, 0.6, 0.6, true)
			end
		end
		tt:AddDoubleLine("Cost" .. (r.costFrom == "data" and " (with vendors' prices)" or ""),
			r.cost and money(r.cost) or "not known")
		if r.makes ~= 1 then tt:AddDoubleLine("Makes", "about " .. amount(r.makes)) end
		tt:AddLine("Disenchants into, about:")
		for _, o in ipairs(r.outcomes) do
			tt:AddDoubleLine(string.format("  %s%% %s %s", amount(o.chance), amount(o.count), name(o.item)),
				money(o.price) .. " each")
		end
		tt:AddDoubleLine("Comes out", money(r.worth) .. " after the cut")
		if r.knownBy then
			local names = {}
			for i, c in ipairs(r.knownBy) do names[i] = shortChar(c) end
			tt:AddDoubleLine("Known by", table.concat(names, ", "))
		else
			tt:AddLine("None of your characters knows it, as far as their profession windows have shown.",
				0.6, 0.6, 0.6, true)
		end
	end
	if r.profit then
		tt:AddDoubleLine("Profit", signedMoney(r.profit))
		local main = r.kind == "essence" and { r.from, r.count } or r.dearest
		if main and main[2] > 1 then
			tt:AddDoubleLine("For each " .. name(main[1]), signedMoney(math.floor(r.profit / main[2] + 0.5)))
		end
		if r.total then tt:AddDoubleLine(string.format("Making %s", ns.FormatCount(r.canMake)), signedMoney(r.total) .. " in all") end
	end
	tt:AddLine("Click to chart it on Trends", 0.6, 0.6, 0.6)
	tt:Show()
end

local function initRow(row, r)
	if not row.cells then
		row:RegisterForClicks("LeftButtonUp")
		UI.RowHighlight(row)
		row.Icon = row:CreateTexture(nil, "ARTWORK")
		row.Icon:SetSize(ROW - 4, ROW - 4)
		row.Icon:SetPoint("LEFT", 2, 0)
		row.cells = {}
		local x = 0
		for i, column in ipairs(COLUMNS) do
			local fs = UI.Text(row, i == 1 and "body" or "small")
			fs:SetWordWrap(false)
			fs:SetJustifyH(column.kind and "RIGHT" or "LEFT")
			local left = x + (i == 1 and ROW + 2 or 4)
			fs:SetPoint("LEFT", row, "LEFT", left, 0)
			fs:SetWidth(column.width - (left - x) - 6)
			row.cells[i] = fs
			x = x + column.width
		end
		row:SetScript("OnEnter", function(self) tooltip(self, self.r) end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(self, button)
			local _, link = C_Item.GetItemInfo(self.r.item)
			if button == "LeftButton" and IsModifierKeyDown() and link then return HandleModifiedItemClick(link) end
			ns.ChartItem(self.r.item)
		end)
	end
	row.r = r
	row.Icon:SetTexture(C_Item.GetItemIconByID(r.item))
	for i, column in ipairs(COLUMNS) do
		local text, role = cell(column, r)
		paint(row.cells[i], text, role)
	end
end

local function updateHeaders()
	local s = settings()
	for i, h in ipairs(headers) do
		local on = COLUMNS[i].key == s.sort
		h.Arrow:SetShown(on)
		if on and s.desc then h.Arrow:SetTexCoord(0, 1, 0, 1) elseif on then h.Arrow:SetTexCoord(0, 1, 1, 0) end
	end
end

-- "Shuggie's Tailoring (12)" for each profession read, or how to read one.
local function readText()
	local parts = {}
	for _, p in ipairs(ns.ProfessionsRead()) do
		parts[#parts + 1] = string.format("%s's %s (%d)", shortChar(p.char), p.name or "?", p.count)
	end
	if #parts == 0 then return "Open a profession window and its recipes that make gear show as yours." end
	return "Recipes read: " .. table.concat(parts, ", ") .. ". Open a profession again after learning one."
end

local function refresh()
	if not panel or not panel:IsVisible() then return end
	local s = settings()
	local rows = ns.ShufflesShown(ns.CachedShuffles(), s, filter)
	list:SetDataProvider(CreateDataProvider(rows), ScrollBoxConstants.RetainScrollPosition)
	updateHeaders()
	totals:SetText(string.format("%d shuffle%s. %s", #rows, #rows == 1 and "" or "s", readText()))
	if ns.DataProblem() then
		empty:SetText(ns.DataProblem())
	elseif #rows == 0 then
		empty:SetText(s.show == "profitable" and "None turn a profit at the usual prices now. Everything shows them all."
			or "No shuffles like that.")
	else
		empty:SetText("")
	end
end

local function dropdown(p, width, items, key)
	return UI.Dropdown(p, width, {
		items = function() return items end,
		current = function() return settings()[key] end,
		pick = function(k)
			settings()[key] = k
			refresh()
		end,
	})
end

local function build(p)
	panel = p
	local label = UI.Text(p, "body", "label")
	label:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -6)
	label:SetText("Show")
	local show = dropdown(p, 110, SHOWS, "show")
	show.frame:SetPoint("LEFT", label, "RIGHT", 8, 0)
	local over = UI.Text(p, "body", "label")
	over:SetPoint("LEFT", show.frame, "RIGHT", 10, 0)
	over:SetText("over")
	local minBox = UI.Input(p, 90, "0c", function(text)
		local v = ns.ParseMoney(text)
		if v or (text or ""):match("^%s*$") then
			settings().minProfit = v
			refresh()
		end
	end)
	minBox:SetPoint("LEFT", over, "RIGHT", 8, 0)
	if settings().minProfit then minBox:SetText(ns.PlainMoney(settings().minProfit)) end
	local recipes = dropdown(p, 140, RECIPES, "recipes")
	recipes.frame:SetPoint("LEFT", minBox, "RIGHT", 16, 0)
	local uses = dropdown(p, 130, USES, "uses")
	uses.frame:SetPoint("LEFT", recipes.frame, "RIGHT", 8, 0)
	local search = UI.Search(p, 170, "Item or material", function(text)
		filter = (text or ""):lower():gsub("^%s+", ""):gsub("%s+$", "")
		refresh()
	end)
	search:SetPoint("LEFT", uses.frame, "RIGHT", 16, 0)
	local forget
	forget = UI.Button(p, "Forget", 70, function()
		local read, items = ns.ProfessionsRead(), {}
		for i, pr in ipairs(read) do
			items[i] = { key = i, label = string.format("%s's %s", shortChar(pr.char), pr.name or "?") }
		end
		if #items == 0 then return end
		UI.PopupMenu(forget, items, function(i) ns.ForgetProfession(read[i].char, read[i].id) end, 180)
	end)
	forget:SetPoint("TOPRIGHT", p, "TOPRIGHT", -2, -4)
	forget:HookScript("OnEnter", function(self)
		GameTooltip:SetOwner(self, "ANCHOR_TOP")
		GameTooltip:AddLine("Forget a profession's recipes", 1, 1, 1)
		GameTooltip:AddLine("For a character gone, or one you can't log into. A profession a character drops is"
			.. " forgotten the next time it logs in; opening a profession window reads it again.", nil, nil, nil, true)
		GameTooltip:Show()
	end)
	forget:HookScript("OnLeave", function() GameTooltip:Hide() end)

	local x = 0
	for i, column in ipairs(COLUMNS) do
		local h = UI.HeaderButton(p, column.title)
		h:SetSize(column.width, 20)
		h:SetPoint("TOPLEFT", p, "TOPLEFT", x, -32)
		local text = h:GetFontString()
		text:ClearAllPoints()
		h.Arrow = h:CreateTexture(nil, "OVERLAY")
		h.Arrow:SetAtlas("auctionhouse-ui-sortarrow", true)
		if column.kind then
			text:SetPoint("RIGHT", h, "RIGHT", -6, 0)
			h.Arrow:SetPoint("RIGHT", text, "LEFT", -3, 0)
		else
			text:SetPoint("LEFT", h, "LEFT", i == 1 and ROW + 2 or 4, 0)
			h.Arrow:SetPoint("LEFT", text, "RIGHT", 3, 0)
		end
		h:SetScript("OnClick", function()
			local s = settings()
			if s.sort == column.key then
				s.desc = not s.desc
			else
				s.sort, s.desc = column.key, column.kind ~= nil -- numbers biggest first, words A to Z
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
		headers[i] = h
		x = x + column.width
	end
	list = ns.ScrollList(p, initRow)
	list:SetPoint("TOPLEFT", p, "TOPLEFT", 0, -54)
	list:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", -20, 22)
	totals = UI.Text(p, "small", "off")
	totals:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 4)
	totals:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", -2, 4)
	totals:SetJustifyH("LEFT")
	totals:SetWordWrap(false)
	empty = UI.Text(p, "body", "off")
	empty:SetPoint("TOPLEFT", p, "TOPLEFT", 20, -90)
	empty:SetPoint("TOPRIGHT", p, "TOPRIGHT", -20, -90)

	-- Item details arrive after the game loads them (disenchanting needs their level and quality).
	local waiting = false
	p:RegisterEvent("GET_ITEM_INFO_RECEIVED")
	p:RegisterEvent("ITEM_DATA_LOAD_RESULT")
	p:RegisterEvent("BAG_UPDATE_DELAYED")
	p:SetScript("OnEvent", function(_, event)
		if event == "BAG_UPDATE_DELAYED" then return refresh() end -- what you have: no need to work it all out again
		if waiting then return end
		waiting = true
		C_Timer.After(0.5, function()
			waiting = false
			if p:IsVisible() then
				ns.ForgetShuffles()
				refresh()
			end
		end)
	end)
end

ns.AddTab("Shuffles", { build = build, show = refresh })
ns.WhenRecipesChanged(refresh)

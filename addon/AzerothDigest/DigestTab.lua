-- The window's Digest tab, its first: what /digest would send you (your most
-- profitable crafts, recipes worth learning, what's worth farming and the
-- time-of-day tip), from the digest in your download. Clicking an item
-- charts it on the Trends tab.

local _, ns = ...
local AD = ns.AD

-- Each line of the tab is one element: a heading, a note, or an item.
local HEIGHTS = { heading = 30, note = 34, item = 46 }

local panel, header, sub, box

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
	return "about " .. ns.FormatCount(perDay) .. " sold a day"
end

local function stock(days)
	if days < 1 then return "under a day of stock" end
	local n = math.floor(days + 0.5)
	return ns.FormatCount(days) .. (n == 1 and " day" or " days") .. " of stock"
end

-- Each compared window's change, " · +30c vs yesterday · ...", by fmt.
local VS = { { "vsYesterday", "yesterday" }, { "vsWeek", "7 days" }, { "vsMonth", "30 days" } }
local function changes(t, fmt)
	local out = ""
	for _, w in ipairs(VS) do
		if t[w[1]] then out = out .. "  ·  " .. fmt(t[w[1]]) .. " vs " .. w[2] end
	end
	return out
end

local function craftLines(out, crafts)
	for i, c in ipairs(crafts) do
		local each = "each"
		if c.makes and c.makes ~= 1 then each = "per craft (makes " .. c.makes .. ")" end
		local line = "Profit " .. ns.FormatMoney(c.profit or 0) .. " " .. each
		if c.perDay and c.perDay > 0 then line = line .. "  ·  about " .. ns.FormatMoney(c.perDay) .. " a day" end
		local detail = "Sells for " .. ns.FormatMoney(c.sell or 0) .. " after the auction house cut  ·  materials "
			.. ns.FormatMoney(c.cost or 0)
		if c.made and #c.made > 0 then detail = detail .. ", making your own " .. table.concat(c.made, " and ") end
		if c.sold then detail = detail .. "  ·  " .. sold(c.sold) end
		out[#out + 1] = {
			kind = "item", id = c.item, name = c.name,
			title = i .. ". " .. (c.name or "?") .. "  ·  " .. (c.profession or ""),
			line = line .. changes(c, moneyChange), detail = detail,
		}
	end
end

local function materialLines(out, materials)
	for i, m in ipairs(materials) do
		local detail = ns.FormatCount(m.listed or 0) .. " listed"
		if m.supplyVs then detail = detail .. "  ·  " .. ns.FormatTrend(m.supplyVs) .. " vs " .. m.supplyWindow end
		if m.sold then detail = detail .. "  ·  " .. sold(m.sold) end
		if m.stockDays then detail = detail .. "  ·  " .. stock(m.stockDays) end
		out[#out + 1] = {
			kind = "item", id = m.item, name = m.name,
			title = i .. ". " .. (m.name or "?") .. "  ·  " .. (m.profession or ""),
			line = ns.FormatMoney(m.price or 0) .. " each" .. changes(m, ns.FormatTrend), detail = detail,
		}
	end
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

-- The digest as the tab's lines, in the digest's order.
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
		craftLines(out, d.crafts or {})
		if d.pending then
			out[#out + 1] = { kind = "note", text = "Some of your recipes are still being looked up from Battle.net, "
				.. "so they're left out for up to an hour." }
		end
	end
	if #(d.learnable or {}) > 0 then
		out[#out + 1] = { kind = "heading", text = "Recipes worth learning" }
		out[#out + 1] = { kind = "note", text = "Recipes none of your characters know yet, within reach of your "
			.. "skill, from a trainer or a pattern." }
		craftLines(out, d.learnable)
	end
	if d.gathering then
		out[#out + 1] = { kind = "heading", text = "Worth farming" }
		if #(d.materials or {}) == 0 then
			out[#out + 1] = { kind = "note", text = "None of the materials you gather is listed often enough to "
				.. "follow yet." }
		end
		materialLines(out, d.materials or {})
	end
	if not d.crafting and not d.gathering and not d.pending then
		out[#out + 1] = { kind = "note", text = "None of your chosen professions crafts or gathers anything sold on "
			.. "the auction house. Choose others with /link." }
	end
	local t = d.tip
	if t then
		local pct = math.floor(math.abs(t.change or 0) * 100 + 0.5)
		local text = t.change < 0
			and string.format("%s is usually %d%% cheaper %s.", t.name or "?", pct, upcoming(t.part, t.tomorrow))
			or string.format("%s usually sells for %d%% more %s.", t.name or "?", pct, upcoming(t.part, t.tomorrow))
		out[#out + 1] = { kind = "heading", text = "When to buy and sell" }
		out[#out + 1] = { kind = "note", text = text, id = t.item }
	end
	return out
end

local function initLine(row, line)
	local UI = ns.UI
	if not row.Title then
		row:RegisterForClicks("LeftButtonUp")
		row.Icon = row:CreateTexture(nil, "ARTWORK")
		row.Icon:SetSize(32, 32)
		row.Icon:SetPoint("LEFT", 4, 0)
		row.Title = UI.Text(row, "body", "value")
		row.Line = UI.Text(row, "small", "text")
		row.Detail = UI.Text(row, "small", "off")
		-- a heading, and with Daylight UI a thin line under it, as its own section headings have
		row.Heading = UI.Text(row, "head", "accent")
		row.Heading:SetPoint("BOTTOMLEFT", row, "BOTTOMLEFT", 4, 6)
		row.Rule = UI.Rule(row)
		row.Rule:SetPoint("BOTTOMLEFT", row, "BOTTOMLEFT", 4, 2)
		row.Rule:SetPoint("BOTTOMRIGHT", row, "BOTTOMRIGHT", -4, 2)
		row.Note = UI.Text(row, "body", "text")
		row.Note:SetPoint("LEFT", row, "LEFT", 4, 0)
		row.Note:SetPoint("RIGHT", row, "RIGHT", -4, 0)
		row.Note:SetWordWrap(true)
		for _, fs in ipairs({ row.Title, row.Line, row.Detail, row.Heading, row.Note }) do
			fs:SetJustifyH("LEFT")
			if fs ~= row.Note then fs:SetWordWrap(false) end
		end
		row.Highlight = row:CreateTexture(nil, "HIGHLIGHT")
		row.Highlight:SetAllPoints()
		UI.Wash(row.Highlight, 0.1, { 1, 1, 1, 0.06 })
		row:SetScript("OnEnter", function(r)
			if not r.line.id then return end
			GameTooltip:SetOwner(r, "ANCHOR_RIGHT")
			GameTooltip:SetItemByID(r.line.id)
			GameTooltip:AddLine("Click to chart it on the Trends tab", 0.6, 0.6, 0.6)
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(r)
			if r.line.id then ns.ChartItem(r.line.id) end
		end)
	end
	row.line = line
	local item, heading = line.kind == "item", line.kind == "heading"
	for _, part in ipairs({ row.Icon, row.Title, row.Line, row.Detail }) do part:SetShown(item) end
	row.Heading:SetShown(heading)
	row.Rule:SetShown(heading)
	row.Note:SetShown(not item and not heading)
	row.Highlight:SetShown(line.id ~= nil)
	if item then
		row.Icon:SetTexture(C_Item.GetItemIconByID(line.id))
		row.Title:SetPoint("TOPLEFT", row, "TOPLEFT", 44, -4)
		row.Title:SetPoint("RIGHT", row, "RIGHT", -4, 0)
		row.Title:SetText(line.title)
		row.Line:SetPoint("TOPLEFT", row.Title, "BOTTOMLEFT", 0, -3)
		row.Line:SetPoint("RIGHT", row, "RIGHT", -4, 0)
		row.Line:SetText(line.line)
		row.Detail:SetPoint("TOPLEFT", row.Line, "BOTTOMLEFT", 0, -3)
		row.Detail:SetPoint("RIGHT", row, "RIGHT", -4, 0)
		row.Detail:SetText(line.detail)
	elseif heading then
		row.Heading:SetText(UI.Caps(line.text))
	else
		row.Note:SetText(line.text)
	end
end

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
	box:SetDataProvider(CreateDataProvider(ns.DigestLines(d)), ScrollBoxConstants.RetainScrollPosition)
end

local function build(p)
	panel = p
	header = ns.UI.Text(p, "title", "title")
	header:SetPoint("TOPLEFT", p, "TOPLEFT", 6, -4)
	sub = ns.UI.Text(p, "tiny", "off")
	sub:SetPoint("TOPLEFT", header, "BOTTOMLEFT", 0, -4)
	sub:SetPoint("RIGHT", p, "RIGHT", -6, 0)
	sub:SetJustifyH("LEFT")
	sub:SetWordWrap(false)

	box = CreateFrame("Frame", nil, p, "WowScrollBoxList")
	local bar = CreateFrame("EventFrame", nil, p, "MinimalScrollBar")
	box:SetPoint("TOPLEFT", p, "TOPLEFT", 0, -52)
	box:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", -18, 2)
	bar:SetPoint("TOPLEFT", box, "TOPRIGHT", 6, 0)
	bar:SetPoint("BOTTOMLEFT", box, "BOTTOMRIGHT", 6, 0)
	local view = CreateScrollBoxListLinearView()
	view:SetElementExtentCalculator(function(_, line)
		-- a long note wraps onto a third line
		if line.kind == "note" and #line.text > 140 then return 50 end
		return HEIGHTS[line.kind] or 30
	end)
	view:SetElementInitializer("Button", initLine)
	ScrollUtil.InitScrollBoxListWithScrollBar(box, bar, view)
end

ns.AddTab("Digest", { build = build, show = refresh })

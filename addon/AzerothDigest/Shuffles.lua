-- Shuffles: conversions that turn a profit at the usual prices. Buy the
-- inputs, convert them, sell what comes out:
--
--   craft   craft gear, disenchant it, sell what it turns into (the Black
--           Mageweave kind). Recipes your characters know come from their
--           profession windows (read when one opens, kept per character);
--           other gear a recipe makes comes from the data's cost.
--   essence 3 lesser essences combine into 1 greater, and 1 greater splits
--           into 3 lesser.
--
-- Inputs are priced at their 7-day medians (the 30-day's without one), and a
-- craft at the data's cost when it has one (it knows vendor prices); what
-- comes out at the same, less the auction house's 5% cut. Disenchanting's
-- chances are an estimate (Disenchant.lua).

local _, ns = ...
local AD = ns.AD

local CUT = 0.95
local TRADE_GOODS = 7 -- item class: cloth, bolts, leather, bars

local function character()
	local name = UnitName and UnitName("player") or "?"
	local realm = GetRealmName and GetRealmName() or ""
	return realm ~= "" and (name .. "-" .. realm) or name
end

-- Reading professions ------------------------------------------------------------------------------

local listeners = {}
-- fn() after a profession's recipes are read.
function ns.WhenRecipesChanged(fn) listeners[#listeners + 1] = fn end

-- Every character's recipes: [char] = { [professionID] = { name, read (time),
-- recipes = { [recipeID] = { item, makes, mats = { { item, count }, ... } } } } }.
-- Only recipes whose item is armor or a weapon, the ones that can disenchant,
-- or a trade good, which another recipe may use (a bolt from cloth).
local function saved()
	AzerothDigestDB.recipes = AzerothDigestDB.recipes or {}
	return AzerothDigestDB.recipes
end

-- C_TradeSkillUI[name](...), nil when it's missing or fails (undocumented calls
-- may not be there).
local function ts(name, ...)
	local fn = C_TradeSkillUI and C_TradeSkillUI[name]
	if type(fn) ~= "function" then return nil end
	local ok, a, b = pcall(fn, ...)
	if ok then return a, b end
	return nil
end

-- The item, how many one craft makes on average, and the materials of a
-- learned recipe that makes armor, a weapon or a trade good; nil for any other.
local function readRecipe(id)
	local info = ts("GetRecipeInfo", id)
	if type(info) ~= "table" or info.learned ~= true or info.isDummyRecipe == true then return nil end
	local s = ts("GetRecipeSchematic", id, false)
	local item = type(s) == "table" and s.outputItemID
	if type(item) ~= "number" then return nil end
	local classID = select(6, C_Item.GetItemInfoInstant(item))
	if not ns.DE_CLASSES[classID] and classID ~= TRADE_GOODS then return nil end
	local lo, hi = s.quantityMin or 1, s.quantityMax or s.quantityMin or 1
	if lo < 1 then lo = 1 end
	if hi < lo then hi = lo end
	local mats = {}
	for _, slot in ipairs(type(s.reagentSlotSchematics) == "table" and s.reagentSlotSchematics or {}) do
		local first = type(slot.reagents) == "table" and slot.reagents[1]
		if type(first) == "table" and type(first.itemID) == "number" and slot.hiddenInCraftingForm ~= true
			and slot.required ~= false then
			mats[#mats + 1] = { first.itemID, slot.quantityRequired or 1 }
		end
	end
	if #mats == 0 then return nil end
	return { item = item, makes = (lo + hi) / 2, mats = mats }
end

-- Reads the open profession's learned recipes into the character's, unless
-- it's someone else's (a link, a guild member's) or an NPC's, or the list is
-- still loading. True when it read them.
function ns.ReadProfession()
	if not AzerothDigestDB or ts("IsTradeSkillLinked") == true or ts("IsTradeSkillGuild") == true
		or ts("IsTradeSkillGuildMember") == true or ts("IsNPCCrafting") == true
		or ts("IsDataSourceChanging") == true then
		return false
	end
	local prof = ts("GetBaseProfessionInfo")
	local profID = type(prof) == "table" and prof.professionID
	if type(profID) ~= "number" or profID == 0 then return false end
	local ids = ts("GetAllRecipeIDs")
	if type(ids) ~= "table" then return false end
	local recipes = {}
	for _, id in ipairs(ids) do
		-- the open profession's (as Daylight UI's list reads them)
		if ts("IsRecipeInSkillLine", id, profID) ~= false then recipes[id] = readRecipe(id) end
	end
	local mine = saved()[character()] or {}
	saved()[character()] = mine
	mine[profID] = { name = prof.professionName, read = time(), recipes = recipes }
	for _, fn in ipairs(listeners) do fn() end
	return true
end

-- The professions read so far, as { { char, id, name, count }, ... }.
function ns.ProfessionsRead()
	local out = {}
	for char, profs in pairs(AzerothDigestDB and AzerothDigestDB.recipes or {}) do
		for id, p in pairs(profs) do
			local n = 0
			for _ in pairs(p.recipes or {}) do n = n + 1 end
			out[#out + 1] = { char = char, id = id, name = p.name, count = n }
		end
	end
	table.sort(out, function(a, b) return a.char .. (a.name or "") < b.char .. (b.name or "") end)
	return out
end

-- Forgets one character's profession, for one dropped or a character gone.
function ns.ForgetProfession(char, profID)
	local profs = AzerothDigestDB and AzerothDigestDB.recipes and AzerothDigestDB.recipes[char]
	if not (profs and profs[profID]) then return false end
	profs[profID] = nil
	if next(profs) == nil then AzerothDigestDB.recipes[char] = nil end
	for _, fn in ipairs(listeners) do fn() end
	return true
end

-- Forgets this character's professions it no longer has (by ID or name, in
-- case the two IDs differ).
function ns.ForgetDroppedProfessions()
	if type(GetProfessions) ~= "function" or type(GetProfessionInfo) ~= "function" then return end
	local mine = AzerothDigestDB and AzerothDigestDB.recipes and AzerothDigestDB.recipes[character()]
	if not mine then return end
	local ids, names = {}, {}
	for _, index in pairs({ GetProfessions() }) do
		local profName, _, _, _, _, _, skillLine = GetProfessionInfo(index)
		if skillLine then ids[skillLine] = true end
		if profName then names[profName] = true end
	end
	for profID, p in pairs(mine) do
		if not ids[profID] and not (p.name and names[p.name]) then ns.ForgetProfession(character(), profID) end
	end
end

local reader = CreateFrame("Frame", nil, UIParent)
reader:RegisterEvent("TRADE_SKILL_SHOW")
reader:RegisterEvent("TRADE_SKILL_LIST_UPDATE")
reader:RegisterEvent("NEW_RECIPE_LEARNED")
reader:RegisterEvent("PLAYER_LOGIN")
reader:RegisterEvent("SKILL_LINES_CHANGED")
local pending = false
reader:SetScript("OnEvent", function(_, event)
	if event == "PLAYER_LOGIN" or event == "SKILL_LINES_CHANGED" then
		-- a while after login: the professions may not be there at once
		C_Timer.After(event == "PLAYER_LOGIN" and 5 or 0.5, ns.ForgetDroppedProfessions)
		return
	end
	if pending then return end
	pending = true
	-- a beat later: the list comes in several updates
	C_Timer.After(0.5, function()
		pending = false
		ns.ReadProfession()
	end)
end)

-- Working them out ------------------------------------------------------------------------------

local function priced(row)
	if row.cost and row.worth then
		row.profit = row.worth - row.cost
		row.margin = row.cost > 0 and row.profit / row.cost or nil
	end
	return row
end

-- What a craft's disenchanting gives: the outcomes with each one's price, its
-- worth (after the cut) and the outcome worth most (whose sales show).
local function disenchanting(item, makes)
	local outcomes = ns.DisenchantOutcomesOf(item)
	if not outcomes then return nil end
	local out, value, best, bestValue = {}, 0, nil, -1
	for _, o in ipairs(outcomes) do
		local price = ns.MaterialPrice(o[1])
		if not price then return nil end
		local v = price * o[2] / 100 * o[3]
		value = value + v
		if v > bestValue then best, bestValue = o[1], v end
		out[#out + 1] = { item = o[1], chance = o[2], count = o[3], price = price }
	end
	return out, math.floor(value * makes * CUT + 0.5), best
end

-- What one of a material costs: its price, or what a recipe you know makes
-- it from (via[item]: { makes, mats, each }), whichever is less; nil with
-- neither. True as the second value when it's the recipe's.
local function materialCost(id, via)
	local price, made = ns.MaterialPrice(id), via and via[id] and via[id].each
	if made and (not price or made < price) then return made, true end
	return price, false
end

-- The material that costs a craft most (the first without a cost): the one
-- you'd have, the cloth or leather, not the thread.
local function dearest(mats, via)
	local best, most
	for _, m in ipairs(mats or {}) do
		local each = materialCost(m[1], via)
		local v = each and each * m[2] or -1
		if not most or v > most then best, most = m, v end
	end
	return best
end

-- A craft's cost: the data's, for everything it makes (it knows vendors'
-- prices), or its materials at their costs (materialCost: a bolt you'd weave
-- from cloth), whichever is less; nil with neither.
local function craftCost(item, makes, mats, via)
	local s = AD.GetStats(item)
	local data = s and s.cost and math.floor(s.cost * makes + 0.5)
	local own = mats and 0
	for _, m in ipairs(mats or {}) do
		local each = materialCost(m[1], via)
		own = own and each and own + each * m[2] or nil
	end
	own = own and math.floor(own + 0.5)
	if own and (not data or own < data) then return own, "materials" end
	if data then return data, "data" end
	return nil
end

local function craftRow(key, item, makes, mats, knownBy, makers)
	local outcomes, worth, main = disenchanting(item, makes)
	if not outcomes then return nil end
	local via
	for _, m in ipairs(mats or {}) do
		if makers and makers[m[1]] then
			via = via or {}
			via[m[1]] = makers[m[1]]
		end
	end
	local cost, costFrom = craftCost(item, makes, mats, via)
	return priced({ key = key, kind = "craft", item = item, makes = makes, mats = mats, knownBy = knownBy,
		known = knownBy ~= nil, outcomes = outcomes, worth = worth, cost = cost, costFrom = costFrom, main = main,
		dearest = dearest(mats, via), via = via })
end

-- A material's cost for a shuffle's tooltip: what one costs and whether it's
-- made by a recipe you know (r.via[item]).
function ns.ShuffleMaterialCost(r, id) return materialCost(id, r.via) end

local function have(id) return C_Item.GetItemCount(id, true) or 0 end

-- How many times mats make something: by the ones you have (count(item)), so
-- thread and the like you'd buy don't count, but none without main.
local function times(mats, main, count)
	local n
	for _, m in ipairs(mats) do
		local got = count(m[1])
		if got > 0 or m == main then
			local t = math.floor(got / m[2])
			n = n and math.min(n, t) or t
		end
	end
	return n or 0
end

-- How many times you could do a shuffle with what's in your bags and bank:
-- by the materials you have, so thread and the like you'd buy don't count,
-- but none without its dearest material (or an essence's). A material a
-- recipe you know makes counts what you could make of it too (bolts from your
-- cloth). Nil for crafts whose materials aren't known (recipes you don't
-- know).
function ns.CanMake(r)
	if r.kind == "essence" then return math.floor(have(r.from) / r.count) end
	if not r.dearest then return nil end
	return times(r.mats, r.dearest, function(id)
		local v = r.via and r.via[id]
		return have(id) + (v and math.floor(times(v.mats, v.dearest, have) * v.makes) or 0)
	end)
end

-- Every shuffle, in no order: { key, kind ("craft" or "essence"), item (what
-- it makes, or the essence that comes out), makes, cost, worth (what comes
-- out, after the cut), profit, margin (profit / cost), main (the item whose
-- sales show), known (a character of yours can do it: a recipe one knows,
-- or an essence), and for crafts mats ({ { item, count } }, for recipes you
-- know), dearest (the one of mats that costs most), via (the mats a recipe
-- you know makes: [item] = { makes, mats, each (what one costs that way),
-- dearest }), knownBy (the characters, A to Z), costFrom ("data" or
-- "materials"),
-- outcomes ({ { item, chance %, count, price } }); for essences from (the
-- essence that goes in) and count (how many go in). Profit and margin are nil
-- when the cost or worth isn't known.
function ns.Shuffles()
	local out, made = {}, {}
	-- recipes your characters know, once each
	local byRecipe = {}
	for char, profs in pairs(AzerothDigestDB and AzerothDigestDB.recipes or {}) do
		for _, p in pairs(profs) do
			for id, r in pairs(p.recipes or {}) do
				local e = byRecipe[id] or { r = r, chars = {} }
				byRecipe[id] = e
				e.chars[#e.chars + 1] = char
			end
		end
	end
	-- what they make that another may use, by what one costs that way (the cheapest)
	local makers = {}
	for _, e in pairs(byRecipe) do
		local r, each = e.r, 0
		for _, m in ipairs(r.mats) do
			local price = ns.MaterialPrice(m[1])
			each = each and price and each + price * m[2] / r.makes or nil
		end
		local old = makers[r.item]
		if not old or (each and (not old.each or each < old.each)) then
			makers[r.item] = { makes = r.makes, mats = r.mats, each = each, dearest = dearest(r.mats) }
		end
	end
	for id, e in pairs(byRecipe) do
		table.sort(e.chars)
		made[e.r.item] = true
		local row = craftRow("r" .. id, e.r.item, e.r.makes, e.r.mats, e.chars, makers)
		if row then out[#out + 1] = row end
	end
	-- other gear a recipe makes: the data has its cost
	for _, id in ipairs(ns.ItemIDs()) do
		local s = not made[id] and AD.GetStats(id)
		if s and s.cost and ns.DE_CLASSES[select(6, C_Item.GetItemInfoInstant(id))] then
			local row = craftRow("i" .. id, id, 1)
			if row then out[#out + 1] = row end
		end
	end
	-- essences, both ways
	for _, pair in ipairs(ns.ESSENCES) do
		local lesser, greater = pair[1], pair[2]
		local pl, pg = ns.MaterialPrice(lesser), ns.MaterialPrice(greater)
		out[#out + 1] = priced({ key = "c" .. greater, kind = "essence", item = greater, makes = 1, from = lesser,
			count = 3, cost = pl and pl * 3, worth = pg and math.floor(pg * CUT + 0.5), main = greater, known = true })
		out[#out + 1] = priced({ key = "s" .. greater, kind = "essence", item = lesser, makes = 3, from = greater,
			count = 1, cost = pg, worth = pl and math.floor(pl * 3 * CUT + 0.5), main = lesser, known = true })
	end
	return out
end

-- ns.Shuffles(), kept until the data or the recipes change, or
-- ns.ForgetShuffles() (item details that arrived).
local cached
function ns.CachedShuffles()
	cached = cached or ns.Shuffles()
	return cached
end
function ns.ForgetShuffles() cached = nil end
-- before the window's own redraw (Window.lua loads later)
ns.WhenData(ns.ForgetShuffles)
ns.WhenRecipesChanged(ns.ForgetShuffles)

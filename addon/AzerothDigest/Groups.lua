-- Item groups: named lists of items, kept in AzerothDigestDB.groups and
-- managed with /azdg group or the window's Groups tab (GroupsTab.lua).
-- Daylight.lua shows each one in Daylight UI's bags.
--
--   AzerothDigestDB.groups[name] = { items = { [itemID] = true, ... } }

local _, ns = ...
local AD = ns.AD

-- Words /azdg group takes, so they can't be group names.
local RESERVED = { new = true, add = true, remove = true, delete = true, import = true, export = true }

-- Longest group name: it has to fit a bag group header and the window's list.
local MAX_NAME = 40

-- Listeners for changes, for Daylight.lua's bag groups and the window:
-- fn(what, name, old), what being "new", "delete", "rename" (old is the name
-- it had) or "items".
local listeners = {}
function ns.WhenGroupsChanged(fn) listeners[#listeners + 1] = fn end

local function groups() return AzerothDigestDB and AzerothDigestDB.groups or {} end

local function changed(what, name, old)
	for _, fn in ipairs(listeners) do fn(what, name, old) end
end

-- The saved name of a group, matched without case.
local function find(name)
	if not name or name == "" then return nil end
	local lower = name:lower()
	for saved in pairs(groups()) do
		if saved:lower() == lower then return saved end
	end
	return nil
end
ns.FindGroup = find

-- Every item ID in a chat line (shift-clicked links), in order, once each.
local function itemIDs(text)
	local ids, seen = {}, {}
	for digits in text:gmatch("|Hitem:(%d+)") do
		local id = tonumber(digits)
		if id and not seen[id] then
			seen[id] = true
			ids[#ids + 1] = id
		end
	end
	return ids
end

-- "<name> <links...>": the name is everything before the first link.
local function nameAndLinks(rest)
	local at = rest:find("|c", 1, true) or rest:find("|H", 1, true)
	local name = (at and rest:sub(1, at - 1) or rest):gsub("^%s+", ""):gsub("%s+$", "")
	return name, at and rest:sub(at) or ""
end

-- Names seen this session. The game's item cache can drop a name again when
-- thousands are asked for at once (a search of every item), which made the
-- Trends tab's results come and go.
local names = {}

-- An item's name, asking the game to load it when it isn't yet (it arrives
-- with ITEM_DATA_LOAD_RESULT), unless noLoad.
function ns.ItemName(id, noLoad)
	local name = names[id] or C_Item.GetItemNameByID(id)
	if name then
		names[id] = name
	elseif not noLoad and C_Item.RequestLoadItemDataByID then
		C_Item.RequestLoadItemDataByID(id)
	end
	return name
end
local function itemName(id) return ns.ItemName(id) or ("item " .. id) end

-- Pasted text's item IDs, in order, once each, and how many of its parts
-- weren't items. It takes chat item links, Wowhead item URLs ("item=2589"),
-- TSM's "i:2589" (bonus IDs after it ignored) and "item:2589", and bare IDs,
-- separated by commas, semicolons, spaces or lines. Anything else (TSM's
-- "group:" and "p:" pets, words) is skipped.
function ns.ParseItemList(text)
	text = (text or ""):gsub("|c%x%x%x%x%x%x%x%x", ""):gsub("|cn[%w_]+:", ""):gsub("|r", "")
	-- links first: their names have spaces
	text = text:gsub("|H(%a+):(%d*)[^|]*|h.-|h", function(kind, id)
		return kind == "item" and (" i:" .. id .. " ") or " ? "
	end)
	text = text:gsub("[^%s,;]*item=(%d+)[^%s,;]*", " i:%1 ")
	local ids, seen, skipped = {}, {}, 0
	for token in text:gmatch("[^%s,;]+") do
		local id = tonumber(token:match("^i:(%d+)") or token:match("^item:(%d+)") or token:match("^(%d+)$"))
		if id and id > 0 then
			if not seen[id] then
				seen[id] = true
				ids[#ids + 1] = id
			end
		else
			skipped = skipped + 1
		end
	end
	return ids, skipped
end

-- A group's items as TSM's list ("i:2589,i:2592"), which TSM's import and
-- ours read.
function ns.ExportGroup(name)
	local saved = find(name)
	if not saved then return nil, "no group called " .. tostring(name) end
	local parts = {}
	for i, id in ipairs(AD.GroupItems(saved)) do parts[i] = "i:" .. id end
	return table.concat(parts, ","), saved
end

local function count(t)
	local n = 0
	for _ in pairs(t) do n = n + 1 end
	return n
end

-- Changing groups ----------------------------------------------------------------
-- Each returns what it did, or nil and why not, for the commands and the window.

-- A trimmed name that a group can have, or nil and why not. except is the
-- group being renamed, which may keep its name in other letter case.
local function validName(name, except)
	name = (name or ""):gsub("^%s+", ""):gsub("%s+$", "")
	if name == "" then return nil, "a group needs a name" end
	-- Letters, not bytes, as the name dialog's limit counts them: each letter starts with one byte that
	-- isn't a UTF-8 continuation byte.
	if select(2, name:gsub("[^\128-\191]", "")) > MAX_NAME then
		return nil, "a group's name can be at most " .. MAX_NAME .. " letters"
	end
	if name:find("|", 1, true) then return nil, "a group's name can't have | in it" end
	if RESERVED[name:lower()] then return nil, "a group can't be called " .. name end
	local taken = find(name)
	if taken and taken ~= except then return nil, "there's already a group called " .. taken end
	return name
end

function ns.NewGroup(name)
	local valid, why = validName(name)
	if not valid then return nil, why end
	groups()[valid] = { items = {} }
	changed("new", valid)
	return valid
end

function ns.RenameGroup(name, newName)
	local saved = find(name)
	if not saved then return nil, "no group called " .. tostring(name) end
	local valid, why = validName(newName, saved)
	if not valid then return nil, why end
	if valid == saved then return saved end
	local all = groups()
	all[valid], all[saved] = all[saved], nil
	changed("rename", valid, saved)
	return valid
end

function ns.DeleteGroup(name)
	local saved = find(name)
	if not saved then return nil, "no group called " .. tostring(name) end
	groups()[saved] = nil
	changed("delete", saved)
	return saved
end

-- Adds (or with removing, takes out) item IDs; returns how many changed and
-- the group's saved name.
function ns.ChangeGroupItems(name, ids, removing)
	local saved = find(name)
	if not saved then return nil, "no group called " .. tostring(name) end
	local items, n = groups()[saved].items, 0
	for _, id in ipairs(ids) do
		if removing and items[id] then
			items[id], n = nil, n + 1
		elseif not removing and not items[id] then
			items[id], n = true, n + 1
		end
	end
	if n > 0 then changed("items", saved) end
	return n, saved
end

-- Adds the items to the group called name, making it when there's none;
-- returns its saved name and how many were new to it, or nil and why not.
function ns.ImportGroup(name, ids)
	if #ids == 0 then return nil, "there are no items to import" end
	local saved = find(name)
	if not saved then
		local why
		saved, why = ns.NewGroup(name)
		if not saved then return nil, why end
	end
	local n = ns.ChangeGroupItems(saved, ids, false)
	return saved, n
end

-- What importing ids (skipped parts that weren't items) into the group
-- called name would do, in a line or two, and whether it can.
function ns.ImportPreview(name, ids, skipped)
	local lines = {}
	if #ids == 0 then
		lines[1] = skipped > 0 and "No items in that: paste item IDs, TSM's i:2589 or item links."
			or "Paste a list of items above."
	else
		local known = 0
		for _, id in ipairs(ids) do
			if AD.GetStats(id) then known = known + 1 end
		end
		local line = string.format("%d item%s", #ids, #ids == 1 and "" or "s")
		if AD.MarketName() then line = line .. string.format(", %d with history on %s", known, AD.MarketName()) end
		if skipped > 0 then line = line .. string.format(" (skipped %d that aren't items)", skipped) end
		lines[1] = line
	end
	local saved, ok, why = find(name), true, nil
	if saved then
		local new = 0
		for _, id in ipairs(ids) do
			if not groups()[saved].items[id] then new = new + 1 end
		end
		lines[2] = string.format("Adds %d new to %s (%d in it now).", new, saved, ns.GroupSize(saved))
	else
		ok, why = validName(name)
		lines[2] = ok and ("Makes a new group, " .. ok .. ".") or (why:gsub("^%l", string.upper) .. ".")
	end
	return table.concat(lines, "\n"), (ok and #ids > 0) and true or false
end

-- What a new group can start from: the bot's starter groups, then your
-- digest's crafts and materials. Each is { name, items = { itemID, ... } }.
function ns.StarterChoices()
	local out = {}
	for _, g in ipairs(ns.StarterGroups()) do out[#out + 1] = g end
	local digest = AD.GetDigest()
	if digest and digest.state == "ok" then
		for _, part in ipairs({ { "crafts", "My digest's crafts" }, { "materials", "My digest's materials" } }) do
			local items = {}
			for _, it in ipairs(type(digest[part[1]]) == "table" and digest[part[1]] or {}) do
				if type(it.item) == "number" then items[#items + 1] = it.item end
			end
			if #items > 0 then out[#out + 1] = { name = part[2], items = items } end
		end
	end
	return out
end

function ns.GroupSize(name)
	local saved = find(name)
	return saved and count(groups()[saved].items) or 0
end

-- Public: the groups an item is in, sorted, and a group's item IDs.
function AD.GroupsOf(item)
	local id = ns.ItemID(item)
	local names = {}
	if not id then return names end
	for name, g in pairs(groups()) do
		if g.items[id] then names[#names + 1] = name end
	end
	table.sort(names)
	return names
end

function AD.GroupItems(name)
	local saved = find(name)
	local ids = {}
	if not saved then return ids end
	for id in pairs(groups()[saved].items) do ids[#ids + 1] = id end
	table.sort(ids)
	return ids
end

function AD.GroupNames()
	local names = {}
	for name in pairs(groups()) do names[#names + 1] = name end
	table.sort(names, function(a, b) return a:lower() < b:lower() end)
	return names
end

-- Commands ---------------------------------------------------------------------

local function new(name)
	if name == "" then return ns.Print("/azdg group new <name>") end
	local saved, why = ns.NewGroup(name)
	if not saved then return ns.Print(why) end
	ns.Print("made group " .. saved .. ". Add items with /azdg group add " .. saved
		.. " <shift-click items>, or drag them onto it in /azdg")
end

local function add(rest, removing)
	local name, links = nameAndLinks(rest)
	local ids = itemIDs(links)
	if #ids == 0 then
		return ns.Print("/azdg group " .. (removing and "remove" or "add")
			.. " <name> <items>: shift-click the items into the line after the group's name")
	end
	local n, saved = ns.ChangeGroupItems(name, ids, removing)
	if not n then return ns.Print(saved) end
	ns.Print(string.format("%s %d item%s %s %s (%d in it)", removing and "took" or "added", n, n == 1 and "" or "s",
		removing and "from" or "to", saved, ns.GroupSize(saved)))
end

local function delete(name)
	if name == "" then return ns.Print("/azdg group delete <name>") end
	local saved, why = ns.DeleteGroup(name)
	if not saved then return ns.Print(why) end
	ns.Print("deleted group " .. saved)
end

local function list()
	local names = AD.GroupNames()
	if #names == 0 then return ns.Print("no groups yet: /azdg group new <name>") end
	ns.Print("groups:")
	for _, name in ipairs(names) do
		print(string.format("  %s - %d items", name, count(groups()[name].items)))
	end
end

local function show(name)
	local saved = find(name)
	if not saved then return ns.Print("no group called " .. name) end
	local ids = AD.GroupItems(saved)
	ns.Print(string.format("%s, %d items (30-day median, trend against 30 days):", saved, #ids))
	for _, id in ipairs(ids) do
		local stats = AD.GetStats(id)
		local price = stats and stats.month and ns.FormatMoney(stats.month) or "no history"
		local trend = stats and stats.trendMonth and ("  " .. ns.FormatTrend(stats.trendMonth)) or ""
		print("  " .. itemName(id) .. " - " .. price .. trend)
	end
end

-- The Groups tab's paste box, to import into name or export it.
local function importExport(name, exporting)
	if exporting then
		if name == "" then return ns.Print("/azdg group export <name>") end
		if not find(name) then return ns.Print("no group called " .. name) end
	end
	ns.ToggleWindow("Groups")
	ns.ShowGroupText(exporting and "export" or "import", name)
end

ns.commands.group = {
	help = "group new|add|remove|delete|import|export <name> [items], or group <name> to list one",
	fn = function(rest)
		local word, tail = rest:match("^(%S+)%s*(.*)$")
		if not word then return list() end
		word = word:lower()
		if word == "new" then return new((tail:gsub("%s+$", ""))) end
		if word == "add" then return add(tail, false) end
		if word == "remove" then return add(tail, true) end
		if word == "delete" then return delete((tail:gsub("%s+$", ""))) end
		if word == "import" then return importExport((tail:gsub("%s+$", "")), false) end
		if word == "export" then return importExport((tail:gsub("%s+$", "")), true) end
		return show((rest:gsub("%s+$", "")))
	end,
}

ns.commands.groups = { help = "groups - your groups", fn = list }

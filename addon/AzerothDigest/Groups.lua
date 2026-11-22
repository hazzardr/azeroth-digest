-- Item groups: named lists of items, kept in AzerothDigestDB.groups and
-- managed with /azdg group. Daylight.lua shows each one in Daylight UI's bags.
--
--   AzerothDigestDB.groups[name] = { items = { [itemID] = true, ... } }

local _, ns = ...
local AD = ns.AD

-- Words /azdg group takes, so they can't be group names.
local RESERVED = { new = true, add = true, remove = true, delete = true }

-- Daylight.lua sets this to hear about changes: fn(what, name), what being
-- "new", "delete" or "items".
ns.OnGroupsChanged = nil

local function groups() return AzerothDigestDB and AzerothDigestDB.groups or {} end

local function changed(what, name)
	if ns.OnGroupsChanged then ns.OnGroupsChanged(what, name) end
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

local function itemName(id)
	local name = C_Item.GetItemNameByID(id)
	if not name and C_Item.RequestLoadItemDataByID then C_Item.RequestLoadItemDataByID(id) end
	return name or ("item " .. id)
end

local function count(t)
	local n = 0
	for _ in pairs(t) do n = n + 1 end
	return n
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
	table.sort(names)
	return names
end

-- Commands ---------------------------------------------------------------------

local function new(name)
	if name == "" then return ns.Print("/azdg group new <name>") end
	if RESERVED[name:lower()] then return ns.Print("a group can't be called " .. name) end
	if find(name) then return ns.Print("there's already a group called " .. find(name)) end
	groups()[name] = { items = {} }
	ns.Print("made group " .. name .. ". Add items with /azdg group add " .. name .. " <shift-click items>")
	changed("new", name)
end

local function add(rest, removing)
	local name, links = nameAndLinks(rest)
	local ids = itemIDs(links)
	if #ids == 0 then
		return ns.Print("/azdg group " .. (removing and "remove" or "add")
			.. " <name> <items>: shift-click the items into the line after the group's name")
	end
	local saved = find(name)
	if not saved then return ns.Print("no group called " .. name) end
	local items, n = groups()[saved].items, 0
	for _, id in ipairs(ids) do
		if removing and items[id] then
			items[id], n = nil, n + 1
		elseif not removing and not items[id] then
			items[id], n = true, n + 1
		end
	end
	ns.Print(string.format("%s %d item%s %s %s (%d in it)", removing and "took" or "added", n, n == 1 and "" or "s",
		removing and "from" or "to", saved, count(items)))
	if n > 0 then changed("items", saved) end
end

local function delete(name)
	local saved = find(name)
	if not saved then return ns.Print(name == "" and "/azdg group delete <name>" or ("no group called " .. name)) end
	groups()[saved] = nil
	ns.Print("deleted group " .. saved)
	changed("delete", saved)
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

ns.commands.group = {
	help = "group new|add|remove|delete <name> [items], or group <name> to list one",
	fn = function(rest)
		local word, tail = rest:match("^(%S+)%s*(.*)$")
		if not word then return list() end
		word = word:lower()
		if word == "new" then return new((tail:gsub("%s+$", ""))) end
		if word == "add" then return add(tail, false) end
		if word == "remove" then return add(tail, true) end
		if word == "delete" then return delete((tail:gsub("%s+$", ""))) end
		return show((rest:gsub("%s+$", "")))
	end,
}

ns.commands.groups = { help = "groups - your groups", fn = list }

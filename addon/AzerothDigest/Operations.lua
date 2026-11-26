-- Operations: named price rules that groups share, for Pricing.lua. Each
-- group can use one (AzerothDigestDB.groups[name].operation, nil for
-- Default); an item is priced by the first of its groups, by name, whose
-- operation isn't Default, or by Default when none has one.
--
--   AzerothDigestDB.operations[name] = { basis = "week", floorPct = 90, ... }
--
-- Default always exists and starts with the numbers the addon has always
-- used. An operation missing a field (one added since it was saved) takes
-- Default's.

local _, ns = ...
local AD = ns.AD

local DEFAULT = "Default"
ns.DEFAULT_OPERATION = DEFAULT

local MAX_NAME = 40

-- The fields, in the editor's order. A choice field's value is one of its
-- choices' keys; a number, money or count field's a whole number from min
-- to max (money in copper; a number is a %).
ns.OPERATION_FIELDS = {
	{ key = "basis", label = "Usual price", kind = "choice", default = "week", choices = {
		{ key = "week", label = "7-day median", text = "the 7-day median" },
		{ key = "month", label = "30-day median", text = "the 30-day median" },
		{ key = "day", label = "Last day's median", text = "the last day's median" },
	} },
	{ key = "floorPct", label = "Floor, % of the 30-day median", kind = "number", default = 90, min = 0, max = 100 },
	{ key = "floorMin", label = "Floor at least", kind = "money", default = 0, min = 0, max = 99999999 },
	{ key = "costFloor", label = "Floor at the materials", kind = "choice", default = "off", choices = {
		{ key = "off", label = "Off", text = "off" },
		{ key = "on", label = "On", text = "on" },
	} },
	{ key = "costPct", label = "Materials plus, %", kind = "number", default = 10, min = 0, max = 500 },
	{ key = "paidFloor", label = "Floor at what you paid", kind = "choice", default = "off", choices = {
		{ key = "off", label = "Off", text = "off" },
		{ key = "on", label = "On", text = "on" },
	} },
	{ key = "paidPct", label = "Paid plus, %", kind = "number", default = 10, min = 0, max = 500 },
	{ key = "deFloor", label = "Floor at disenchanting", kind = "choice", default = "off", choices = {
		{ key = "off", label = "Off", text = "off" },
		{ key = "on", label = "On", text = "on" },
	} },
	{ key = "capPct", label = "Cap, % of the usual price", kind = "number", default = 150, min = 100, max = 1000 },
	{ key = "undercut", label = "Undercut by", kind = "money", default = 1, min = 0, max = 99999999 },
	{ key = "under", label = "Cheapest under the floor", kind = "choice", default = "hold", choices = {
		{ key = "hold", label = "Hold (usual price)", text = "the usual price, to hold" },
		{ key = "floor", label = "Post at the floor", text = "the floor" },
	} },
	{ key = "none", label = "No one else selling", kind = "choice", default = "usual", choices = {
		{ key = "usual", label = "The usual price", text = "the usual price" },
		{ key = "cap", label = "The cap", text = "the cap" },
	} },
	-- how many: for the post planner and Daylight UI's Sell tab
	{ key = "keep", label = "Keep in your bags", kind = "count", default = 0, min = 0, max = 99999 },
	{ key = "postCap", label = "At most up at once (0: any)", kind = "count", default = 0, min = 0, max = 99999 },
}

local FIELDS = {}
for _, f in ipairs(ns.OPERATION_FIELDS) do FIELDS[f.key] = f end
ns.OperationField = function(key) return FIELDS[key] end

-- A choice field's text for its value, for the sentences saying why.
function ns.ChoiceText(key, value)
	for _, c in ipairs(FIELDS[key].choices) do
		if c.key == value then return c.text end
	end
end

local listeners = {}
-- fn(what, name, old) after a change: what is "new", "delete", "rename" (old
-- is the name it had), "edit" or "group" (name is the group whose operation
-- changed).
function ns.WhenOperationsChanged(fn) listeners[#listeners + 1] = fn end
local function changed(what, name, old)
	for _, fn in ipairs(listeners) do fn(what, name, old) end
end

local function defaults()
	local out = {}
	for _, f in ipairs(ns.OPERATION_FIELDS) do out[f.key] = f.default end
	return out
end

local function operations()
	if not AzerothDigestDB then return { [DEFAULT] = defaults() } end
	AzerothDigestDB.operations = AzerothDigestDB.operations or {}
	local ops = AzerothDigestDB.operations
	if type(ops[DEFAULT]) ~= "table" then ops[DEFAULT] = defaults() end
	return ops
end
ns.WhenSaved(operations)

local function groups() return AzerothDigestDB and AzerothDigestDB.groups or {} end

-- The saved name of an operation, matched without case.
local function find(name)
	if not name or name == "" then return nil end
	local lower = name:lower()
	for saved in pairs(operations()) do
		if saved:lower() == lower then return saved end
	end
	return nil
end
ns.FindOperation = find

function ns.OperationNames()
	local names = {}
	for name in pairs(operations()) do
		if name ~= DEFAULT then names[#names + 1] = name end
	end
	table.sort(names, function(a, b) return a:lower() < b:lower() end)
	table.insert(names, 1, DEFAULT)
	return names
end

-- A field's value is good: a choice's key, or a whole number in range.
local function valid(key, value)
	local f = FIELDS[key]
	if not f then return false end
	if f.kind == "choice" then
		for _, c in ipairs(f.choices) do
			if c.key == value then return true end
		end
		return false
	end
	return type(value) == "number" and value == math.floor(value) and value >= f.min and value <= f.max
end

-- An operation's rules, every field set (Default's, then each field's own
-- default, for one it lacks or has bad), as a new table: change it with
-- SetOperationField, not by hand.
function ns.OperationRules(name)
	local ops = operations()
	local saved = find(name) or DEFAULT
	local op, base = ops[saved], ops[DEFAULT]
	local out = {}
	for _, f in ipairs(ns.OPERATION_FIELDS) do
		local v = op[f.key]
		if not valid(f.key, v) then v = base[f.key] end
		if not valid(f.key, v) then v = f.default end
		out[f.key] = v
	end
	return out, saved
end

-- A group's operation's saved name, Default when it has none (or one
-- that's gone).
function ns.GroupOperation(group)
	local g = groups()[group]
	return g and find(g.operation) or DEFAULT
end

-- What prices an item: its operation's rules, the operation's name, the
-- group it came from (nil for Default), and another of the item's groups
-- with a different operation, when there is one (otherGroup, otherOp), to
-- warn about.
function ns.OperationFor(id)
	local names = AD.GroupsOf(id)
	table.sort(names, function(a, b) return a:lower() < b:lower() end)
	local chosen, from, otherGroup, otherOp
	for _, group in ipairs(names) do
		local op = ns.GroupOperation(group)
		if op ~= DEFAULT then
			if not chosen then
				chosen, from = op, group
			elseif op ~= chosen and not otherGroup then
				otherGroup, otherOp = group, op
			end
		end
	end
	local rules, name = ns.OperationRules(chosen)
	return rules, name, from, otherGroup, otherOp
end

-- The groups using an operation, by name.
function ns.GroupsUsing(name)
	local saved, out = find(name), {}
	for _, group in ipairs(AD.GroupNames()) do
		if ns.GroupOperation(group) == saved then out[#out + 1] = group end
	end
	return out
end

-- Money typed in: "1g 20s 5c", "20s", "5c" or plain copper ("125"). Nil for
-- anything else.
function ns.ParseMoney(text)
	text = (text or ""):lower():gsub("%s+", "")
	if text == "" then return nil end
	if text:match("^%d+$") then return tonumber(text) end
	local total, rest = 0, text
	for _, unit in ipairs({ { "g", 10000 }, { "s", 100 }, { "c", 1 } }) do
		local n, after = rest:match("^(%d+)" .. unit[1] .. "(.*)$")
		if n then total, rest = total + tonumber(n) * unit[2], after end
	end
	if rest ~= "" then return nil end
	return total
end

-- Copper as "1g 20s 5c", for text boxes (FormatMoney's coin icons don't
-- type).
function ns.PlainMoney(copper)
	copper = math.floor(copper or 0)
	local g, s, c = math.floor(copper / 10000), math.floor(copper / 100) % 100, copper % 100
	local parts = {}
	if g > 0 then parts[#parts + 1] = g .. "g" end
	if s > 0 then parts[#parts + 1] = s .. "s" end
	if c > 0 or #parts == 0 then parts[#parts + 1] = c .. "c" end
	return table.concat(parts, " ")
end

-- Changing them ------------------------------------------------------------------------
-- Each returns what it did, or nil and why not, for the commands and the window.

local function validName(name, except)
	name = (name or ""):gsub("^%s+", ""):gsub("%s+$", "")
	if name == "" then return nil, "an operation needs a name" end
	if select(2, name:gsub("[^\128-\191]", "")) > MAX_NAME then
		return nil, "an operation's name can be at most " .. MAX_NAME .. " letters"
	end
	if name:find("|", 1, true) then return nil, "an operation's name can't have | in it" end
	local taken = find(name)
	if taken and taken ~= except then return nil, "there's already an operation called " .. taken end
	return name
end

-- A new operation, a copy of from's rules (Default's without one).
function ns.NewOperation(name, from)
	local ok, why = validName(name)
	if not ok then return nil, why end
	operations()[ok] = ns.OperationRules(from)
	changed("new", ok)
	return ok
end

function ns.RenameOperation(name, newName)
	local saved = find(name)
	if not saved then return nil, "no operation called " .. tostring(name) end
	if saved == DEFAULT then return nil, "Default can't be renamed" end
	local ok, why = validName(newName, saved)
	if not ok then return nil, why end
	if ok == saved then return saved end
	local ops = operations()
	ops[ok], ops[saved] = ops[saved], nil
	for _, g in pairs(groups()) do
		if g.operation and g.operation:lower() == saved:lower() then g.operation = ok end
	end
	changed("rename", ok, saved)
	return ok
end

-- Deletes an operation; its groups go back to Default.
function ns.DeleteOperation(name)
	local saved = find(name)
	if not saved then return nil, "no operation called " .. tostring(name) end
	if saved == DEFAULT then return nil, "Default can't be deleted" end
	operations()[saved] = nil
	for _, g in pairs(groups()) do
		if g.operation and g.operation:lower() == saved:lower() then g.operation = nil end
	end
	changed("delete", saved)
	return saved
end

-- Sets one of an operation's rules; returns the operation's saved name.
function ns.SetOperationField(name, key, value)
	local saved = find(name)
	if not saved then return nil, "no operation called " .. tostring(name) end
	local f = FIELDS[key]
	if not f then return nil, "no rule called " .. tostring(key) end
	if not valid(key, value) then
		if f.kind == "choice" then return nil, "that isn't one of the choices" end
		local show = f.kind == "money" and ns.PlainMoney or tostring
		return nil, string.format("%s must be from %s to %s", f.label:lower(), show(f.min), show(f.max))
	end
	operations()[saved][key] = value
	changed("edit", saved)
	return saved
end

-- Puts a group on an operation (Default takes it off any).
function ns.SetGroupOperation(group, name)
	local g = groups()[ns.FindGroup(group) or ""]
	if not g then return nil, "no group called " .. tostring(group) end
	local saved = find(name)
	if not saved then return nil, "no operation called " .. tostring(name) end
	g.operation = saved ~= DEFAULT and saved or nil
	changed("group", ns.FindGroup(group))
	return saved
end

-- Commands -----------------------------------------------------------------------------

local function describe(name)
	local rules, saved = ns.OperationRules(name)
	local using = ns.GroupsUsing(saved)
	ns.Print(saved .. (saved == DEFAULT and " (groups without an operation)" or "")
		.. (#using > 0 and (", used by " .. table.concat(using, ", ")) or ""))
	for _, f in ipairs(ns.OPERATION_FIELDS) do
		local v = rules[f.key]
		local text = f.kind == "choice" and ns.ChoiceText(f.key, v) or f.kind == "money" and ns.PlainMoney(v)
			or f.kind == "count" and tostring(v) or (v .. "%")
		print("  " .. f.label .. ": " .. text)
	end
end

ns.commands.op = {
	help = "op [name] - your operations (price rules for groups), or one's rules; edit them on /azdg's Operations tab",
	fn = function(rest)
		rest = (rest or ""):gsub("^%s+", ""):gsub("%s+$", "")
		if rest ~= "" then
			if not find(rest) then return ns.Print("no operation called " .. rest) end
			return describe(rest)
		end
		ns.Print("operations:")
		for _, name in ipairs(ns.OperationNames()) do
			local using = ns.GroupsUsing(name)
			print("  " .. name .. (#using > 0 and (" - " .. table.concat(using, ", ")) or ""))
		end
	end,
}

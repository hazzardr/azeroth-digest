-- Daylight UI integration. Everything here goes through DaylightUI.API (its
-- documented plugin API, API.md in the DaylightUI folder) and does nothing
-- when Daylight UI isn't installed.
--
--   * The tooltip lines on Daylight UI's tooltips (Rich or Simple), while its
--     tooltips are on; the game's tooltip gets them otherwise (Tooltip.lua).
--   * Each group as a bag group in Daylight UI's bags (Categories view).
--   * Our prices on its auction house's Sell tab: DaylightAH.lua.
--
-- The window wears Daylight UI's look through UI.lua.

local _, ns = ...

local API = DaylightUI and DaylightUI.API
-- 1.7: tooltip lines and bag groups
if not API or API.major ~= 1 or (API.minor or 0) < 7 then return end

local me = API.For("AzerothDigest")
ns.daylightMe = me -- DaylightAH.lua's too

-- Tooltips ---------------------------------------------------------------------

-- API.TooltipStyle (1.12) is nil while Daylight UI's tooltips are off. Before
-- 1.12 there's no asking, so its tooltips are taken to be on.
ns.tooltipsByDaylight = function()
	if API.TooltipStyle then return API.TooltipStyle() ~= nil end
	return true
end

local function plain(v) return v ~= nil and not (issecretvalue and issecretvalue(v)) end

me.AddTooltipLines("item", function(lines, data)
	local id = plain(data.itemID) and data.itemID or (plain(data.link) and ns.ItemID(data.link))
	if type(id) ~= "number" then return end
	local out = ns.TooltipLines(id)
	if #out == 0 then return end
	if lines.Section then lines.Section("Azeroth Digest") end -- 1.12
	for _, line in ipairs(out) do
		if line.hint then lines.Hint(line.hint) else lines.Line(line[1], line[2]) end
	end
end)

-- Bag groups -------------------------------------------------------------------

local function bagGroup(name)
	me.AddBagGroup("g:" .. name, {
		label = name,
		match = function(item)
			local g = AzerothDigestDB and AzerothDigestDB.groups[name]
			return g ~= nil and item.itemID ~= nil and g.items[item.itemID] == true
		end,
	})
end

ns.WhenSaved(function()
	for name in pairs(AzerothDigestDB.groups) do bagGroup(name) end
end)

ns.WhenGroupsChanged(function(what, name, old)
	if what == "new" then
		bagGroup(name)
	elseif what == "delete" then
		me.RemoveBagGroup("g:" .. name)
	elseif what == "rename" then
		me.RemoveBagGroup("g:" .. old)
		bagGroup(name)
	elseif API.RefreshBags then
		API.RefreshBags()
	end
end)

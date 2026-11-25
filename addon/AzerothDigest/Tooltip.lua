-- Item tooltip lines: an item's history and trends, never its price right
-- now. Daylight.lua draws them on Daylight UI's tooltips when those are on;
-- otherwise they go on the game's tooltip here.

local _, ns = ...
local AD = ns.AD

-- Data older than this gets a hint: the sync has probably stopped.
local STALE_AFTER = 3 * 3600

-- The lines for an item, as { label, value } pairs plus hints ({ hint = text }).
-- Empty when there's nothing to say.
function ns.TooltipLines(itemID)
	local out = {}
	if not itemID then return out end
	local stats = AD.GetStats(itemID)
	if stats then
		if stats.month then out[#out + 1] = { "30-day median", ns.FormatMoney(stats.month) } end
		if stats.week then out[#out + 1] = { "7-day median", ns.FormatMoney(stats.week) } end
		-- The last day against each median, one line each like the medians.
		if stats.trendMonth then out[#out + 1] = { "30-day trend", ns.FormatTrend(stats.trendMonth) } end
		if stats.trendWeek then out[#out + 1] = { "7-day trend", ns.FormatTrend(stats.trendWeek) } end
		if stats.sold then
			local listed = stats.supply and (", " .. ns.FormatCount(stats.supply) .. " listed") or ""
			out[#out + 1] = { "Sold a day", "~" .. ns.FormatCount(stats.sold) .. listed }
		elseif stats.supply then
			out[#out + 1] = { "Listed", ns.FormatCount(stats.supply) }
		end
		-- what the materials for one are worth, for an item a recipe makes
		if stats.cost then out[#out + 1] = { "Materials", ns.FormatMoney(stats.cost) } end
		local cheap = stats.cheapPart and ns.PART_NAMES[stats.cheapPart]
		if cheap then
			local change = stats.cheapChange and (", " .. stats.cheapChange .. "%") or ""
			out[#out + 1] = { "Cheapest", cheap .. " ET" .. change }
		end
		local dear = stats.dearPart and ns.PART_NAMES[stats.dearPart]
		if dear then
			local change = stats.dearChange and (", +" .. stats.dearChange .. "%") or ""
			out[#out + 1] = { "Dearest", dear .. " ET" .. change }
		end
	end
	local groups = AD.GroupsOf(itemID)
	if #groups > 0 then out[#out + 1] = { #groups == 1 and "Group" or "Groups", table.concat(groups, ", ") } end
	-- its operation, unless Default; and another of its groups with a different one
	if #groups > 1 or (groups[1] and ns.GroupOperation(groups[1]) ~= ns.DEFAULT_OPERATION) then
		local _, op, _, otherGroup, otherOp = ns.OperationFor(itemID)
		if op ~= ns.DEFAULT_OPERATION then
			out[#out + 1] = { "Operation", op .. (otherGroup and string.format(" (%s uses %s)", otherGroup, otherOp) or "") }
		end
	end
	if #out > 0 and stats then
		local age = AD.DataAge()
		if age and age > STALE_AFTER then
			out[#out + 1] = { hint = "Azeroth Digest data is " .. ns.FormatAge(age) .. " old: is the sync running?" }
		end
	end
	return out
end

-- The game's tooltip -------------------------------------------------------------

local HEADER = { 0.4, 0.73, 1 }
local LABEL = { 0.8, 0.8, 0.8 }
local HINT = { 0.6, 0.6, 0.6 }

-- Daylight.lua sets this to true while Daylight UI's tooltips are drawing the
-- lines instead, so they aren't added twice.
ns.tooltipsByDaylight = function() return false end

local function onItem(tooltip, data)
	if ns.tooltipsByDaylight() then return end
	if tooltip ~= GameTooltip and tooltip ~= ItemRefTooltip then return end
	if type(data) ~= "table" then return end
	local id = data.id
	if id == nil or (issecretvalue and issecretvalue(id)) or type(id) ~= "number" then return end
	local lines = ns.TooltipLines(id)
	if #lines == 0 then return end
	tooltip:AddLine("Azeroth Digest", HEADER[1], HEADER[2], HEADER[3])
	for _, line in ipairs(lines) do
		if line.hint then
			tooltip:AddLine(line.hint, HINT[1], HINT[2], HINT[3], true)
		else
			tooltip:AddDoubleLine(line[1], line[2], LABEL[1], LABEL[2], LABEL[3], 1, 1, 1)
		end
	end
end

if TooltipDataProcessor and TooltipDataProcessor.AddTooltipPostCall and Enum and Enum.TooltipDataType then
	TooltipDataProcessor.AddTooltipPostCall(Enum.TooltipDataType.Item, onItem)
end

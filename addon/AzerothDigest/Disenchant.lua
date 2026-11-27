-- What disenchanting an item is worth, about: each thing it can turn into,
-- times its chance and how many on average, at its 7-day median (the
-- 30-day's without one). For uncommon, rare and epic armor and weapons, by
-- quality and item level, from the vanilla disenchanting tables
-- (warcraft.wiki.gg's "Disenchanting tables", item levels up to 65, epics
-- to 88). The chances are what players measured, not the game's own
-- numbers, and WoW: Forever may differ: an estimate.

local _, ns = ...
local AD = ns.AD

local STRANGE, SOUL, VISION, DREAM, ILLUSION = 10940, 11083, 11137, 11176, 16204
local LESSER_MAGIC, GREATER_MAGIC = 10938, 10939
local LESSER_ASTRAL, GREATER_ASTRAL = 10998, 11082
local LESSER_MYSTIC, GREATER_MYSTIC = 11134, 11135
local LESSER_NETHER, GREATER_NETHER = 11174, 11175
local LESSER_ETERNAL, GREATER_ETERNAL = 16202, 16203
local SMALL_GLIMMERING, LARGE_GLIMMERING = 10978, 11084
local SMALL_GLOWING, LARGE_GLOWING = 11138, 11139
local SMALL_RADIANT, LARGE_RADIANT = 11177, 11178
local SMALL_BRILLIANT, LARGE_BRILLIANT = 14343, 14344
local NEXUS = 20725

local ARMOR, WEAPON = 4, 2 -- item class IDs
ns.DE_CLASSES = { [ARMOR] = true, [WEAPON] = true }

-- The essences, { lesser, greater }: 3 lesser combine into 1 greater, and 1
-- greater splits into 3 lesser.
ns.ESSENCES = {
	{ LESSER_MAGIC, GREATER_MAGIC }, { LESSER_ASTRAL, GREATER_ASTRAL }, { LESSER_MYSTIC, GREATER_MYSTIC },
	{ LESSER_NETHER, GREATER_NETHER }, { LESSER_ETERNAL, GREATER_ETERNAL },
}
local UNCOMMON, RARE, EPIC = 2, 3, 4

-- Uncommon: item levels, the dust and how many on average, the essence and
-- how many, the shard (one), then armor's % chances of dust, essence and
-- shard, and weapons'.
local GREENS = {
	{ 5, 15, STRANGE, 1.5, LESSER_MAGIC, 1.5, nil, { 80, 20, 0 }, { 20, 80, 0 } },
	{ 16, 20, STRANGE, 2.5, GREATER_MAGIC, 1.5, SMALL_GLIMMERING, { 75, 20, 5 }, { 20, 75, 5 } },
	{ 21, 25, STRANGE, 5, LESSER_ASTRAL, 1.5, SMALL_GLIMMERING, { 75, 15, 10 }, { 15, 75, 10 } },
	{ 26, 30, SOUL, 1.5, GREATER_ASTRAL, 1.5, LARGE_GLIMMERING, { 75, 20, 5 }, { 20, 75, 5 } },
	{ 31, 35, SOUL, 3.5, LESSER_MYSTIC, 1.5, SMALL_GLOWING, { 75, 20, 5 }, { 20, 75, 5 } },
	{ 36, 40, VISION, 1.5, GREATER_MYSTIC, 1.5, LARGE_GLOWING, { 75, 20, 5 }, { 20, 75, 5 } },
	{ 41, 45, VISION, 3.5, LESSER_NETHER, 1.5, SMALL_RADIANT, { 75, 20, 5 }, { 20, 75, 5 } },
	{ 46, 50, DREAM, 1.5, GREATER_NETHER, 1.5, LARGE_RADIANT, { 75, 20, 5 }, { 20, 75, 5 } },
	{ 51, 55, DREAM, 3.5, LESSER_ETERNAL, 1.5, SMALL_BRILLIANT, { 75, 20, 5 }, { 22, 75, 3 } },
	{ 56, 60, ILLUSION, 1.5, GREATER_ETERNAL, 1.5, LARGE_BRILLIANT, { 75, 20, 5 }, { 22, 75, 3 } },
	{ 61, 65, ILLUSION, 3.5, GREATER_ETERNAL, 2.5, LARGE_BRILLIANT, { 75, 20, 5 }, { 22, 75, 3 } },
}

-- Rare and epic: item levels and { item, % chance, how many on average }, ...
local BLUES = {
	{ 1, 25, { { SMALL_GLIMMERING, 100, 1 } } },
	{ 26, 30, { { LARGE_GLIMMERING, 100, 1 } } },
	{ 31, 35, { { SMALL_GLOWING, 100, 1 } } },
	{ 36, 40, { { LARGE_GLOWING, 100, 1 } } },
	{ 41, 45, { { SMALL_RADIANT, 100, 1 } } },
	{ 46, 50, { { LARGE_RADIANT, 100, 1 } } },
	{ 51, 55, { { SMALL_BRILLIANT, 100, 1 } } },
	{ 56, 65, { { LARGE_BRILLIANT, 99.5, 1 }, { NEXUS, 0.5, 1 } } },
}
local PURPLES = {
	{ 40, 45, { { SMALL_RADIANT, 100, 3 } } },
	{ 46, 50, { { LARGE_RADIANT, 100, 3 } } },
	{ 51, 55, { { SMALL_BRILLIANT, 100, 3 } } },
	{ 56, 60, { { NEXUS, 100, 1 } } },
	{ 61, 88, { { NEXUS, 100, 1.5 } } },
}

-- What an item disenchants into, as { { item, % chance, how many }, ... };
-- nil when it doesn't (or its level is past the tables).
function ns.DisenchantOutcomes(quality, level, classID)
	if (classID ~= ARMOR and classID ~= WEAPON) or not level then return nil end
	if quality == UNCOMMON then
		for _, b in ipairs(GREENS) do
			if level >= b[1] and level <= b[2] then
				local pct = classID == WEAPON and b[9] or b[8]
				local out = { { b[3], pct[1], b[4] }, { b[5], pct[2], b[6] } }
				if b[7] and pct[3] > 0 then out[3] = { b[7], pct[3], 1 } end
				return out
			end
		end
		return nil
	end
	local bands = quality == RARE and BLUES or quality == EPIC and PURPLES or nil
	for _, b in ipairs(bands or {}) do
		if level >= b[1] and level <= b[2] then return b[3] end
	end
	return nil
end

-- What item id disenchants into (ns.DisenchantOutcomes), nil when it doesn't
-- or its details haven't loaded yet.
function ns.DisenchantOutcomesOf(id)
	local _, _, quality, level, _, _, _, _, _, _, _, classID = C_Item.GetItemInfo(id)
	return ns.DisenchantOutcomes(quality, level, classID)
end

-- A material's price for disenchanting and shuffles: its 7-day median, else
-- its 30-day's, else nil.
function ns.MaterialPrice(id)
	local s = AD.GetStats(id)
	return s and (s.week or s.month)
end

-- About what disenchanting an item is worth in copper, or nil: not
-- disenchantable, its details not loaded yet, or a material it can turn
-- into has no price in the data.
function ns.DisenchantValue(id)
	local outcomes = ns.DisenchantOutcomesOf(id)
	if not outcomes then return nil end
	local value = 0
	for _, o in ipairs(outcomes) do
		local price = ns.MaterialPrice(o[1])
		if not price then return nil end
		value = value + price * o[2] / 100 * o[3]
	end
	return math.floor(value + 0.5)
end

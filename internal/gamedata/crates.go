package gamedata

// Crate is a Waylaid Crate: an empty one drops or is bought on the auction house, and filling it with one of its
// Options turns it into a sealed crate that pays Favor Merchant's Favor and Reward copper at the faction's trade
// representative (Dokimi at the Crossroads, Marcy Baker in Redridge). Level is the level a character needs to
// fill it. Crafted crates (Fabrics, Ingots, Parts) pay twice what raw ones do.
type Crate struct {
	ID      int64
	Name    string
	Level   int
	Crafted bool
	Favor   int
	Reward  int64
	Options []CrateOption
}

// CrateOption is one way to fill a crate: Count of one item.
type CrateOption struct {
	ItemID int64
	Name   string
	Count  int64
}

// What each tier's raw crates pay; crafted ones pay double.
const (
	apprenticeFavor, apprenticeReward = 5, 250
	journeymanFavor, journeymanReward = 10, 500
	expertFavor, expertReward         = 15, 750
)

// Crates are the Waylaid Crates. The client doesn't say what fills them (the server scripts it), so this is kept
// by hand:
//
//   - Each option's count is checked against the crate's "Stock Crate" spell in Forever's client data (spells
//     1247426 to 1247457 on wago.tools, one effect per option, in this order), as is each crate's level.
//   - Which item each option takes, and the rewards, come from fan sites' reading of the beta client
//     (wow-professions.com, theforeverguides.com, foreverspec.com, November 2026); the item IDs are the
//     client's for those names.
//   - Journeyman Textiles' Wool Cloth is 40, as its own fill spell (1316595) takes and checked in game on
//     2026-11-16, though the crate's spell says 20.
//   - Artisan crates (level 35) are left out until their rewards are known.
var Crates = []Crate{
	{248682, "Waylaid Crate: Apprentice Herbs", 10, false, apprenticeFavor, apprenticeReward, []CrateOption{
		{2447, "Peacebloom", 20}, {765, "Silverleaf", 20}, {2449, "Earthroot", 10}, {785, "Mageroyal", 10},
		{2450, "Briarthorn", 10},
	}},
	{248683, "Waylaid Crate: Apprentice Ore", 10, false, apprenticeFavor, apprenticeReward, []CrateOption{
		{2770, "Copper Ore", 20}, {2771, "Tin Ore", 20},
	}},
	{248684, "Waylaid Crate: Apprentice Textiles", 10, false, apprenticeFavor, apprenticeReward, []CrateOption{
		{2589, "Linen Cloth", 40}, {2318, "Light Leather", 20},
	}},
	{248685, "Waylaid Crate: Apprentice Curiosities", 10, false, apprenticeFavor, apprenticeReward, []CrateOption{
		{10940, "Strange Dust", 20}, {10939, "Greater Magic Essence", 4}, {10978, "Small Glimmering Shard", 6},
		{11084, "Large Glimmering Shard", 2},
	}},
	{248702, "Waylaid Crate: Apprentice Fabrics", 10, true, 2 * apprenticeFavor, 2 * apprenticeReward, []CrateOption{
		{4231, "Cured Light Hide", 2}, {2996, "Bolt of Linen Cloth", 20},
	}},
	{248703, "Waylaid Crate: Apprentice Ingots", 10, true, 2 * apprenticeFavor, 2 * apprenticeReward, []CrateOption{
		{2840, "Copper Bar", 20}, {3576, "Tin Bar", 20}, {2841, "Bronze Bar", 10},
	}},
	{248704, "Waylaid Crate: Apprentice Parts", 10, true, 2 * apprenticeFavor, 2 * apprenticeReward, []CrateOption{
		{4359, "Handful of Copper Bolts", 16}, {4361, "Copper Tube", 16}, {4363, "Copper Modulator", 4},
	}},

	{248686, "Waylaid Crate: Journeyman Herbs", 10, false, journeymanFavor, journeymanReward, []CrateOption{
		{3820, "Stranglekelp", 10}, {2453, "Bruiseweed", 10}, {3355, "Wild Steelbloom", 10}, {3369, "Grave Moss", 10},
		{3356, "Kingsblood", 10},
	}},
	{248687, "Waylaid Crate: Journeyman Ore", 10, false, journeymanFavor, journeymanReward, []CrateOption{
		{2775, "Silver Ore", 10}, {2772, "Iron Ore", 20},
	}},
	{248688, "Waylaid Crate: Journeyman Textiles", 10, false, journeymanFavor, journeymanReward, []CrateOption{
		{2592, "Wool Cloth", 40}, {4306, "Silk Cloth", 40}, {2319, "Medium Leather", 20},
	}},
	{248689, "Waylaid Crate: Journeyman Curiosities", 10, false, journeymanFavor, journeymanReward, []CrateOption{
		{11083, "Soul Dust", 20}, {11082, "Greater Astral Essence", 4}, {11138, "Small Glowing Shard", 6},
		{11139, "Large Glowing Shard", 2},
	}},
	{248705, "Waylaid Crate: Journeyman Fabrics", 10, true, 2 * journeymanFavor, 2 * journeymanReward, []CrateOption{
		{2997, "Bolt of Woolen Cloth", 6}, {4305, "Bolt of Silk Cloth", 10}, {4233, "Cured Medium Hide", 2},
	}},
	{248706, "Waylaid Crate: Journeyman Ingots", 10, true, 2 * journeymanFavor, 2 * journeymanReward, []CrateOption{
		{2842, "Silver Bar", 10}, {3575, "Iron Bar", 20},
	}},
	{248707, "Waylaid Crate: Journeyman Parts", 10, true, 2 * journeymanFavor, 2 * journeymanReward, []CrateOption{
		{4371, "Bronze Tube", 8}, {4375, "Whirring Bronze Gizmo", 7}, {4382, "Bronze Framework", 4},
		{10558, "Gold Power Core", 45},
	}},

	{248690, "Waylaid Crate: Earthly Expert Herbs", 20, false, expertFavor, expertReward, []CrateOption{
		{3357, "Liferoot", 20}, {3818, "Fadeleaf", 10}, {3821, "Goldthorn", 10}, {3358, "Khadgar's Whisker", 10},
	}},
	{248691, "Waylaid Crate: Flowering Expert Herbs", 20, false, expertFavor, expertReward, []CrateOption{
		{3819, "Wintersbite", 10}, {4625, "Firebloom", 10}, {8831, "Purple Lotus", 20}, {8836, "Arthas' Tears", 10},
	}},
	{248692, "Waylaid Crate: Expert Ore", 20, false, expertFavor, expertReward, []CrateOption{
		{2776, "Gold Ore", 10}, {3858, "Mithril Ore", 20},
	}},
	{248693, "Waylaid Crate: Expert Textiles", 20, false, expertFavor, expertReward, []CrateOption{
		{4338, "Mageweave Cloth", 40}, {4234, "Heavy Leather", 20},
	}},
	{248694, "Waylaid Crate: Expert Curiosities", 20, false, expertFavor, expertReward, []CrateOption{
		{11137, "Vision Dust", 20}, {11135, "Greater Mystic Essence", 4}, {11177, "Small Radiant Shard", 6},
		{11178, "Large Radiant Shard", 2},
	}},
	{248708, "Waylaid Crate: Expert Fabrics", 20, true, 2 * expertFavor, 2 * expertReward, []CrateOption{
		{4339, "Bolt of Mageweave", 8}, {4236, "Cured Heavy Hide", 2},
	}},
	{248709, "Waylaid Crate: Expert Ingots", 20, true, 2 * expertFavor, 2 * expertReward, []CrateOption{
		{3860, "Mithril Bar", 20}, {3859, "Steel Bar", 15}, {3577, "Gold Bar", 10},
	}},
	{248710, "Waylaid Crate: Expert Parts", 20, true, 2 * expertFavor, 2 * expertReward, []CrateOption{
		{4387, "Iron Strut", 8}, {10559, "Mithril Tube", 5}, {10560, "Unstable Trigger", 12},
		{10561, "Mithril Casing", 5},
	}},
}

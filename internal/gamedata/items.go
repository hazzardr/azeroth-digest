package gamedata

// Gathering profession IDs, as the profile API numbers them.
const (
	ProfessionHerbalism = 182
	ProfessionMining    = 186
	ProfessionSkinning  = 393
)

// Gathered is a material a gathering profession collects. Level is the item's level, which tracks the skill
// it needs (Copper Ore and Light Leather 10, Iron Ore and Heavy Leather 30, Mithril Ore and Thick Leather 40).
type Gathered struct {
	ID    int64
	Name  string
	Level int
}

// Gathers lists what each gathering profession collects. The item API's categories can't tell gathered
// materials from drops and crafts that share them (Raptor Hide, Cured Light Hide, grinding stones, herb seeds),
// so the lists are kept by hand. Each entry was checked against the Forever item API on 2026-11-07. Mining
// includes the bars miners smelt.
var Gathers = map[int][]Gathered{
	ProfessionSkinning: {
		{2934, "Ruined Leather Scraps", 5}, {2318, "Light Leather", 10}, {783, "Light Hide", 10},
		{2319, "Medium Leather", 20}, {4232, "Medium Hide", 20},
		// The item API gives the scales level 1; these are the levels of the mobs they're skinned from.
		{6470, "Deviate Scale", 20}, {6471, "Perfect Deviate Scale", 20},
		{7286, "Black Whelp Scale", 22}, {7287, "Red Whelp Scale", 22}, {7392, "Green Whelp Scale", 30},
		{4234, "Heavy Leather", 30}, {4235, "Heavy Hide", 30}, {8167, "Turtle Scale", 35},
		{4304, "Thick Leather", 40}, {8169, "Thick Hide", 40},
		{8165, "Worn Dragonscale", 45}, {8154, "Scorpid Scale", 45},
		{8170, "Rugged Leather", 50}, {8171, "Rugged Hide", 50}, {15412, "Green Dragonscale", 50},
		{15415, "Blue Dragonscale", 50}, {15417, "Devilsaur Leather", 50}, {15423, "Chimera Leather", 50},
		{15419, "Warbear Leather", 50}, {15416, "Black Dragonscale", 55}, {15408, "Heavy Scorpid Scale", 55},
		{15414, "Red Dragonscale", 60}, {17012, "Core Leather", 60},
	},
	ProfessionMining: {
		{2835, "Rough Stone", 5}, {2770, "Copper Ore", 10}, {2840, "Copper Bar", 10},
		{2775, "Silver Ore", 10}, {2842, "Silver Bar", 10}, {2836, "Coarse Stone", 15},
		{2771, "Tin Ore", 20}, {3576, "Tin Bar", 20}, {2841, "Bronze Bar", 20},
		{2776, "Gold Ore", 25}, {2838, "Heavy Stone", 25}, {2772, "Iron Ore", 30}, {3575, "Iron Bar", 30},
		{3577, "Gold Bar", 30}, {7912, "Solid Stone", 35}, {3859, "Steel Bar", 35},
		{3858, "Mithril Ore", 40}, {3860, "Mithril Bar", 40}, {7911, "Truesilver Ore", 40},
		{10620, "Thorium Ore", 40}, {12365, "Dense Stone", 45}, {6037, "Truesilver Bar", 50},
		{12359, "Thorium Bar", 50}, {11370, "Dark Iron Ore", 50}, {11371, "Dark Iron Bar", 50},
	},
	ProfessionHerbalism: {
		{2447, "Peacebloom", 5}, {765, "Silverleaf", 5}, {2449, "Earthroot", 5}, {785, "Mageroyal", 10},
		{2450, "Briarthorn", 15}, {2452, "Swiftthistle", 15}, {3820, "Stranglekelp", 20}, {2453, "Bruiseweed", 20},
		{3355, "Wild Steelbloom", 22}, {3369, "Grave Moss", 24}, {3356, "Kingsblood", 24}, {3357, "Liferoot", 30},
		{3818, "Fadeleaf", 32}, {3821, "Goldthorn", 34}, {3358, "Khadgar's Whisker", 37}, {3819, "Wintersbite", 39},
		{8153, "Wildvine", 40}, {4625, "Firebloom", 41}, {8831, "Purple Lotus", 42}, {8836, "Arthas' Tears", 44},
		{8838, "Sungrass", 46}, {8839, "Blindweed", 47}, {8845, "Ghost Mushroom", 47}, {8846, "Gromsblood", 50},
		{13464, "Golden Sansam", 52}, {13463, "Dreamfoil", 54}, {13465, "Mountain Silversage", 56},
		{13466, "Plaguebloom", 57}, {13467, "Icecap", 58}, {13468, "Black Lotus", 60},
	},
}

// VendorItems are the crafting materials trade-supply vendors sell, at the item's purchase_price. The static API
// has no "sold by a vendor" flag, so this list is kept by hand. Each entry was checked against the Forever item
// API on 2026-11-07. Materials that are also gathered (Coal) are left out: their vendor isn't everywhere.
var VendorItems = map[int64]string{
	159:   "Refreshing Spring Water",
	1179:  "Ice Cold Milk",
	2320:  "Coarse Thread",
	2321:  "Fine Thread",
	2324:  "Bleach",
	2325:  "Black Dye",
	2604:  "Red Dye",
	2605:  "Green Dye",
	2678:  "Mild Spices",
	2692:  "Hot Spices",
	2880:  "Weak Flux",
	2894:  "Rhapsody Malt",
	3371:  "Empty Vial",
	3372:  "Leaded Vial",
	3466:  "Strong Flux",
	3713:  "Soothing Spices",
	4289:  "Salt",
	4291:  "Silken Thread",
	4340:  "Gray Dye",
	4341:  "Yellow Dye",
	4342:  "Purple Dye",
	4399:  "Wooden Stock",
	4400:  "Heavy Stock",
	4470:  "Simple Wood",
	6217:  "Copper Rod",
	6260:  "Blue Dye",
	6261:  "Orange Dye",
	8343:  "Heavy Silken Thread",
	8925:  "Crystal Vial",
	10290: "Pink Dye",
	11291: "Star Wood",
	14341: "Rune Thread",
	18256: "Imbued Vial",
}

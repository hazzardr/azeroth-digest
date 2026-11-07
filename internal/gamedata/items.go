package gamedata

// Item classes and Trade Goods subclasses, as the static API numbers them.
const (
	ClassTradeGoods = 7

	SubclassCloth      = 5
	SubclassLeather    = 6 // hides and leather, from Skinning
	SubclassMetalStone = 7 // ore, stone and bars, from Mining
	SubclassCooking    = 8 // meat, eggs and the like
	SubclassHerb       = 9 // from Herbalism
)

// Gathering profession IDs, as the profile API numbers them.
const (
	ProfessionHerbalism = 182
	ProfessionMining    = 186
	ProfessionSkinning  = 393
)

// Gathers maps each gathering profession to the Trade Goods subclass of what it gathers. The subclasses also
// hold a few crafted or vendor-sold items (bars, cured hides, Salt); VendorItems tells the vendor ones apart.
var Gathers = map[int]int{
	ProfessionHerbalism: SubclassHerb,
	ProfessionMining:    SubclassMetalStone,
	ProfessionSkinning:  SubclassLeather,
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

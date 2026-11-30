package gamedata

// WritTier is a Craftsman's Writ's tier, which sets the reputation it pays.
type WritTier int

// The writ tiers. There are no Apprentice writs.
const (
	Journeyman WritTier = iota + 1
	Expert
	Artisan
)

func (t WritTier) String() string {
	switch t {
	case Journeyman:
		return "Journeyman"
	case Expert:
		return "Expert"
	case Artisan:
		return "Artisan"
	}
	return "unknown"
}

// Rep is the reputation a writ of the tier pays with the faction's supply camp (Durotar Supply and Logistics,
// or the Azeroth Commerce Authority).
func (t WritTier) Rep() int {
	return [...]int{0, 75, 125, 200}[t]
}

// WritLevel is the level a character needs to take a writ.
const WritLevel = 10

// Writ is a named Craftsman's Writ ("Craftsman's Writ: Heavy Quiver"): an order for Count of one crafted item,
// delivered to To for reputation (and a little silver), once a day per order. It drops (or opens from a sealed writ)
// and trades, so it's sold on the auction house. Writs pay no Merchant's Favor.
type Writ struct {
	ID   int64
	Name string // the order, after "Craftsman's Writ: "
	Tier WritTier
	// Profession is the profession that crafts the item.
	Profession string
	ItemID     int64
	ItemName   string
	Count      int64
	// To is who takes the delivery and where, when the guides name them.
	To string
}

// Writs are the 150 named Craftsman's Writs, 30 per profession (9 Journeyman, 12 Expert, 9 Artisan). The game
// doesn't say what an order takes (the server scripts it), so this is kept by hand from fan sites' lists
// (wow.gg, foreverchanges.pro and conquestcapped.com, November 2026), which agree on every item. The writs' IDs
// are wow.gg's, checked against Wowhead's item names. Every order is one item but Crafted Solid Shot's 200.
// Recipients come mostly from conquestcapped.com alone, and some are only a zone.
var Writs = []Writ{
	// Alchemy
	{264012, "Elixir of Wisdom", Journeyman, "Alchemy", 3383, "Elixir of Wisdom", 1,
		"Muggol Breezebeard (Arathi Highlands)"},
	{264019, "Draught of Water Breathing", Journeyman, "Alchemy", 5996, "Draught of Water Breathing", 1,
		"Kixxle (Wetlands)"},
	{264013, "Lesser Mana Potion", Journeyman, "Alchemy", 3385, "Lesser Mana Potion", 1, "Ash'alari (Ashenvale)"},
	{264017, "Lesser Troll's Blood Elixir", Journeyman, "Alchemy", 3388, "Lesser Troll's Blood Elixir", 1,
		"Short John Mithril (Stranglethorn Vale)"},
	{264014, "Shadow Protection Potion", Journeyman, "Alchemy", 6048, "Shadow Protection Potion", 1, "Kzixx (Duskwood)"},
	{264016, "Elixir of Lesser Agility", Journeyman, "Alchemy", 3390, "Elixir of Lesser Agility", 1,
		"Ziz Fizziks (Stonetalon Mountains)"},
	{264011, "Elixir of Ogre's Strength", Journeyman, "Alchemy", 3391, "Elixir of Ogre Strength", 1,
		"Sos'mol (Alterac Mountains)"},
	{264015, "Free Action Potion", Journeyman, "Alchemy", 5634, "Free Action Potion", 1,
		"Webbed Mudsnout Gnoll (Hillsbrad Foothills)"},
	{264018, "Elixir of Defense", Journeyman, "Alchemy", 8951, "Elixir of Defense", 1,
		"Rizzle Brassbolts (Thousand Needles)"},
	{264062, "Mana Potion", Expert, "Alchemy", 3827, "Mana Potion", 1, "Spek (Riverglades)"},
	{264057, "Lesser Invisibility Potion", Expert, "Alchemy", 3823, "Lesser Invisibility Potion", 1,
		"Centaur Pariah (Desolace)"},
	{264064, "Shadow Oil", Expert, "Alchemy", 3824, "Shadow Oil", 1, "Mukomonji (Swamp of Sorrows)"},
	{264061, "Great Rage Potion", Expert, "Alchemy", 5633, "Great Rage Potion", 1, "Dendrite Starblaze (Moonglade)"},
	{264056, "Frost Protection Potion", Expert, "Alchemy", 6050, "Frost Protection Potion", 1,
		"Lotwil Veriatus (Badlands)"},
	{264066, "Elixir of Agility", Expert, "Alchemy", 8949, "Elixir of Agility", 1, "Juo (Hinterlands)"},
	{264059, "Nature Protection Potion", Expert, "Alchemy", 6052, "Nature Protection Potion", 1,
		"Greta Mosshoof (Felwood)"},
	{264063, "Fire Protection Potion", Expert, "Alchemy", 6049, "Fire Protection Potion", 1, "Durganon (Searing Gorge)"},
	{264060, "Catseye Draught", Expert, "Alchemy", 10592, "Catseye Draught", 1, "Scout Raroul (Feralas)"},
	{264065, "Goblin Rocket Fuel", Expert, "Alchemy", 9061, "Goblin Rocket Fuel", 1, "Alchemist Pestlezugg (Tanaris)"},
	{264067, "Wildvine Potion", Expert, "Alchemy", 9144, "Wildvine Potion", 1, "Spark Nilminer (Un'Goro Crater)"},
	{264058, "Lesser Stoneshield Potion", Expert, "Alchemy", 4623, "Lesser Stoneshield Potion", 1,
		"Mudcrush Durtfeet (Dustwallow Marsh)"},
	{264117, "Dreamless Sleep Potion", Artisan, "Alchemy", 12190, "Dreamless Sleep Potion", 1,
		"Kum'isha the Collector (Blasted Lands)"},
	{264120, "Gift of Arthas", Artisan, "Alchemy", 9088, "Gift of Arthas", 1, "Adon (Eastern Plaguelands)"},
	{264124, "Distilled Firewater", Artisan, "Alchemy", 246948, "Distilled Firewater", 1, ""},
	{264116, "Potion of Demonslaying", Artisan, "Alchemy", 9224, "Potion of Demon Slaying", 1, "Archmage Xylem (Azshara)"},
	{264119, "Draught of Detect Demon", Artisan, "Alchemy", 9233, "Draught of Detect Demon", 1,
		"Hastings (Deadwind Pass)"},
	{264122, "Limited Invulnerability Potion", Artisan, "Alchemy", 3387, "Limited Invulnerability Potion", 1, ""},
	{264118, "Greater Fire Protection Potion", Artisan, "Alchemy", 13457, "Greater Fire Protection Potion", 1, ""},
	{264123, "Major Rejuvenation Potion", Artisan, "Alchemy", 18253, "Major Rejuvenation Potion", 1, ""},
	{264121, "Flask of Chromatic Resistance", Artisan, "Alchemy", 13513, "Flask of Chromatic Resistance", 1, ""},

	// Blacksmithing
	{264023, "Silver Skeleton Key", Journeyman, "Blacksmithing", 15869, "Silver Skeleton Key", 1,
		"Battered Trunk (Duskwood)"},
	{264027, "Big Bronze Knife", Journeyman, "Blacksmithing", 3848, "Big Bronze Knife", 1,
		"Plucky Johnson (Thousand Needles)"},
	{264020, "Pearl-Handled Dagger", Journeyman, "Blacksmithing", 5540, "Pearl-handled Dagger", 1,
		"Alan Sneeks (Alterac Mountains)"},
	{264025, "Rough Bronze Leggings", Journeyman, "Blacksmithing", 2865, "Rough Bronze Leggings", 1,
		"Ziz Fizziks (Stonetalon Mountains)"},
	{264021, "Golden Rod", Journeyman, "Blacksmithing", 11128, "Golden Rod", 1, "Muggol Breezebeard (Arathi Highlands)"},
	{264024, "Heavy Bronze Mace", Journeyman, "Blacksmithing", 3491, "Heavy Bronze Mace", 1,
		"Gorgrash (Hillsbrad Foothills)"},
	{264022, "Iridescent Hammer", Journeyman, "Blacksmithing", 5541, "Iridescent Hammer", 1, "Cowardly Peon (Ashenvale)"},
	{264028, "Green Iron Boots", Journeyman, "Blacksmithing", 3484, "Green Iron Boots", 1, "Kixxle (Wetlands)"},
	{264026, "Green Iron Gauntlets", Journeyman, "Blacksmithing", 3485, "Green Iron Gauntlets", 1,
		"\"Sea Wolf\" MacKinley (Stranglethorn Vale)"},
	{264075, "Solid Sharpening Stone", Expert, "Blacksmithing", 7964, "Solid Sharpening Stone", 1,
		"Master Smith Burninate (Searing Gorge)"},
	{264073, "Moonsteel Broadsword", Expert, "Blacksmithing", 3853, "Moonsteel Broadsword", 1, "Meliri (Moonglade)"},
	{264077, "Truesilver Rod", Expert, "Blacksmithing", 11144, "Truesilver Rod", 1, "Spigot Operator Luglunket (Tanaris)"},
	{264070, "Steel Weapon Chain", Expert, "Blacksmithing", 6041, "Steel Weapon Chain", 1, "Ugbert (Dustwallow Marsh)"},
	{264074, "Golden Scale Coif", Expert, "Blacksmithing", 3837, "Golden Scale Coif", 1, "Spek (Riverglades)"},
	{264069, "Inlaid Mithril Cylinder", Expert, "Blacksmithing", 9060, "Inlaid Mithril Cylinder", 1,
		"Bibbly F'utzbuckle (Desolace)"},
	{264078, "Golden Scale Gauntlets", Expert, "Blacksmithing", 9366, "Golden Scale Gauntlets", 1, ""},
	{264068, "Steel Plate Helm", Expert, "Blacksmithing", 7922, "Steel Plate Helm", 1,
		"Furious Shadowforge Digger (Badlands)"},
	{264079, "Heavy Mithril Axe", Expert, "Blacksmithing", 7941, "Heavy Mithril Axe", 1,
		"Torwa Pathfinder (Un'Goro Crater)"},
	{264071, "Ornate Mithril Shoulders", Expert, "Blacksmithing", 7928, "Ornate Mithril Shoulders", 1,
		"Taronn Redfeather (Felwood)"},
	{264072, "Blue Glittering Axe", Expert, "Blacksmithing", 7942, "Blue Glittering Axe", 1, "Scout Raroul (Feralas)"},
	{264076, "Wicked Mithril Blade", Expert, "Blacksmithing", 7943, "Wicked Mithril Blade", 1, ""},
	{264127, "Orcish War Leggings", Artisan, "Blacksmithing", 7929, "Orcish War Leggings", 1, ""},
	{264128, "Mithril Spurs", Artisan, "Blacksmithing", 7969, "Mithril Spurs", 1, "Deadwind Pass"},
	{264132, "Arcanite Skeleton Key", Artisan, "Blacksmithing", 15872, "Arcanite Skeleton Key", 1, ""},
	{264126, "Radiant Belt", Artisan, "Blacksmithing", 12416, "Radiant Belt", 1, "Kum'isha the Collector (Blasted Lands)"},
	{264133, "Ebon Shiv", Artisan, "Blacksmithing", 7947, "Ebon Shiv", 1, ""},
	{264131, "Huge Thorium Battleaxe", Artisan, "Blacksmithing", 12775, "Huge Thorium Battleaxe", 1, ""},
	{264125, "Radiant Circlet", Artisan, "Blacksmithing", 12417, "Radiant Circlet", 1, ""},
	{264129, "Imperial Plate Chest", Artisan, "Blacksmithing", 12422, "Imperial Plate Chest", 1, ""},
	{264130, "Darkrune Gauntlets", Artisan, "Blacksmithing", 20549, "Darkrune Gauntlets", 1, ""},

	// Engineering
	{264033, "Practice Lock", Journeyman, "Engineering", 6712, "Practice Lock", 1, "Gorgrash (Hillsbrad Foothills)"},
	{264037, "Crafted Solid Shot", Journeyman, "Engineering", 8069, "Crafted Solid Shot", 200, "Kixxle (Wetlands)"},
	{264036, "Big Bronze Bomb", Journeyman, "Engineering", 4380, "Big Bronze Bomb", 1, "Razzeric (Thousand Needles)"},
	{264034, "Shadow Goggles", Journeyman, "Engineering", 4373, "Shadow Goggles", 1, "Ziz Fizziks (Stonetalon Mountains)"},
	{264035, "Gnomish Universal Remote", Journeyman, "Engineering", 7506, "Gnomish Universal Remote", 1,
		"Scooty (Stranglethorn Vale)"},
	{264029, "Ornate Spyglass", Journeyman, "Engineering", 5507, "Ornate Spyglass", 1, "Alan Sneeks (Alterac Mountains)"},
	{264032, "Minor Recombobulator", Journeyman, "Engineering", 4381, "Minor Recombobulator", 1, "Kzixx (Duskwood)"},
	{264031, "Moonsight Rifle", Journeyman, "Engineering", 4383, "Moonsight Rifle", 1, "Grembly (Ashenvale)"},
	{264030, "Explosive Sheep", Journeyman, "Engineering", 4384, "Explosive Sheep", 1, "Alyce (Arathi Highlands)"},
	{264089, "Gyromatic Micro-Adjuster", Expert, "Engineering", 10498, "Gyromatic Micro-Adjustor", 1,
		"Jhordy Lapforge (Tanaris)"},
	{264081, "Advanced Target Dummy", Expert, "Engineering", 4392, "Advanced Target Dummy", 1,
		"Bibbly F'utzbuckle (Desolace)"},
	{264086, "Flash Bomb", Expert, "Engineering", 4852, "Flash Bomb", 1, "Spek (Riverglades)"},
	{264085, "Unstable Trigger", Expert, "Engineering", 10560, "Unstable Trigger", 1, "Narianna (Moonglade)"},
	{264090, "Mechanical Repair Kit", Expert, "Engineering", 11590, "Mechanical Repair Kit", 1,
		"Rhapsody Shindigger (Hinterlands)"},
	{264082, "Craftsman's Monocle", Expert, "Engineering", 4393, "Craftsman's Monocle", 1,
		"The Ravenous (Dustwallow Marsh)"},
	{264083, "Goblin Land Mine", Expert, "Engineering", 4395, "Goblin Land Mine", 1, "Jessir Moonbow (Felwood)"},
	{264088, "Mithril Frag Bomb", Expert, "Engineering", 10514, "Mithril Frag Bomb", 1,
		"Bullets Bigblast (Swamp of Sorrows)"},
	{264080, "Mechanical Dragonling", Expert, "Engineering", 4396, "Mechanical Dragonling", 1, "Badlands"},
	{264087, "Fire Goggles", Expert, "Engineering", 10500, "Fire Goggles", 1, "Durganon (Searing Gorge)"},
	{264084, "Catseye Ultra Goggles", Expert, "Engineering", 10501, "Catseye Ultra Goggles", 1, "Scout Raroul (Feralas)"},
	{264091, "Dark Iron Bomb", Expert, "Engineering", 16005, "Dark Iron Bomb", 1, ""},
	{264141, "Sniper Scope", Artisan, "Engineering", 10548, "Sniper Scope", 1, ""},
	{264135, "Green Lens", Artisan, "Engineering", 10504, "Green Lens", 1, ""},
	{264140, "Truesilver Transformer", Artisan, "Engineering", 18631, "Truesilver Transformer", 1,
		"Khur Hornstriker (Silithus)"},
	{264137, "Gnomish Alarm-O-Bot", Artisan, "Engineering", 18645, "Gnomish Alarm-O-Bot", 1, ""},
	{264136, "Lifelike Mechanical Toad", Artisan, "Engineering", 15996, "Lifelike Mechanical Toad", 1, ""},
	{264138, "Goblin Jumper Cables XL", Artisan, "Engineering", 18587, "Goblin Jumper Cables XL", 1, ""},
	{264134, "Masterwork Target Dummy", Artisan, "Engineering", 16023, "Masterwork Target Dummy", 1, ""},
	{264139, "Field Repair Bot 74A", Artisan, "Engineering", 18232, "Field Repair Bot 74A", 1, ""},
	{264142, "Tranquil Mechanical Yeti", Artisan, "Engineering", 21277, "Tranquil Mechanical Yeti", 1, ""},

	// Leatherworking
	{264041, "Dark Leather Tunic", Journeyman, "Leatherworking", 2317, "Dark Leather Tunic", 1, "Kzixx (Duskwood)"},
	{264039, "Fine Leather Pants", Journeyman, "Leatherworking", 5958, "Fine Leather Pants", 1,
		"Alyce (Arathi Highlands)"},
	{264046, "Red Whelp Gloves", Journeyman, "Leatherworking", 7284, "Red Whelp Gloves", 1, "Kixxle (Wetlands)"},
	{264038, "Heavy Leather Ball", Journeyman, "Leatherworking", 18662, "Heavy Leather Ball", 1,
		"Sos'mol (Alterac Mountains)"},
	{264040, "Herbalist's Gloves", Journeyman, "Leatherworking", 7349, "Herbalist's Gloves", 1, "Murache (Ashenvale)"},
	{264042, "Pilferer's Gloves", Journeyman, "Leatherworking", 7358, "Pilferer's Gloves", 1,
		"Kris Legace (Hillsbrad Foothills)"},
	{264044, "Dark Leather Shoulders", Journeyman, "Leatherworking", 4252, "Dark Leather Shoulders", 1,
		"Narkk (Stranglethorn Vale)"},
	{264043, "Heavy Quiver", Journeyman, "Leatherworking", 7371, "Heavy Quiver", 1, "Ziz Fizziks (Stonetalon Mountains)"},
	{264045, "Barbaric Gloves", Journeyman, "Leatherworking", 4254, "Barbaric Gloves", 1,
		"Goblin Pit Boss (Thousand Needles)"},
	{264093, "Guardian Cloak", Expert, "Leatherworking", 5965, "Guardian Cloak", 1, "Azore Aldamort (Desolace)"},
	{264094, "Dusky Bracers", Expert, "Leatherworking", 7378, "Dusky Bracers", 1, "The Ravenous (Dustwallow Marsh)"},
	{264092, "Comfortable Leather Hat", Expert, "Leatherworking", 8174, "Comfortable Leather Hat", 1, "Garek (Badlands)"},
	{264098, "Swift Boots", Expert, "Leatherworking", 7391, "Swift Boots", 1, "Spek (Riverglades)"},
	{264099, "Nightscape Shoulders", Expert, "Leatherworking", 8192, "Nightscape Shoulders", 1,
		"Evonice Sootsmoker (Searing Gorge)"},
	{264102, "Turtle Scale Breastplate", Expert, "Leatherworking", 8189, "Turtle Scale Breastplate", 1,
		"Juo (Hinterlands)"},
	{264101, "Big Voodoo Robe", Expert, "Leatherworking", 8200, "Big Voodoo Robe", 1, "Yeh'kinya (Tanaris)"},
	{264096, "Wild Leather Shoulders", Expert, "Leatherworking", 8210, "Wild Leather Shoulders", 1, "Feralas"},
	{264100, "Big Voodoo Mask", Expert, "Leatherworking", 8201, "Big Voodoo Mask", 1, "Mukomonji (Swamp of Sorrows)"},
	{264095, "Wild Leather Helmet", Expert, "Leatherworking", 8214, "Wild Leather Helmet", 1, "Ivy Leafrunner (Felwood)"},
	{264097, "Quickdraw Quiver", Expert, "Leatherworking", 8217, "Quickdraw Quiver", 1, "Narianna (Moonglade)"},
	{264103, "Thick Leather Ammo Pouch", Expert, "Leatherworking", 8218, "Thick Leather Ammo Pouch", 1,
		"Nergal (Un'Goro Crater)"},
	{264147, "Wicked Leather Bracers", Artisan, "Leatherworking", 15084, "Wicked Leather Bracers", 1,
		"Quartermaster Miranda Breechlock (Eastern Plaguelands)"},
	{264150, "Runic Leather Bracers", Artisan, "Leatherworking", 15092, "Runic Leather Bracers", 1,
		"Fallen Adventurer (Western Plaguelands)"},
	{264151, "Frostsaber Boots", Artisan, "Leatherworking", 15071, "Frostsaber Boots", 1, ""},
	{264145, "Volcanic Breastplate", Artisan, "Leatherworking", 15053, "Volcanic Breastplate", 1, ""},
	{264143, "Wicked Leather Pants", Artisan, "Leatherworking", 15087, "Wicked Leather Pants", 1, ""},
	{264144, "Gordok Ogre Suit", Artisan, "Leatherworking", 18258, "Gordok Ogre Suit", 1, ""},
	{264146, "Runic Leather Headband", Artisan, "Leatherworking", 15094, "Runic Leather Headband", 1,
		"Hastings (Deadwind Pass)"},
	{264148, "Chimeric Vest", Artisan, "Leatherworking", 15075, "Chimeric Vest", 1, ""},
	{264149, "Heavy Scorpid Helm", Artisan, "Leatherworking", 15080, "Heavy Scorpid Helm", 1, ""},

	// Tailoring
	{264052, "Red Woolen Boots", Journeyman, "Tailoring", 4313, "Red Woolen Boots", 1,
		"Ziz Fizziks (Stonetalon Mountains)"},
	{264053, "Colorful Kilt", Journeyman, "Tailoring", 10048, "Colorful Kilt", 1, "Hekshi (Stranglethorn Vale)"},
	{264048, "Blue Overalls", Journeyman, "Tailoring", 6263, "Blue Overalls", 1, "Alyce (Arathi Highlands)"},
	{264054, "Greater Adept's Robe", Journeyman, "Tailoring", 6264, "Greater Adept's Robe", 1,
		"Magus Tirth (Thousand Needles)"},
	{264051, "Phoenix Pants", Journeyman, "Tailoring", 4317, "Phoenix Pants", 1,
		"Bath'rah the Windwatcher (Alterac Mountains)"},
	{264047, "Lesser Wizard's Robe", Journeyman, "Tailoring", 5766, "Lesser Wizard's Robe", 1,
		"Alan Sneeks (Alterac Mountains)"},
	{264049, "Azure Silk Hood", Journeyman, "Tailoring", 7048, "Azure Silk Hood", 1, "Cowardly Peon (Ashenvale)"},
	{264055, "Spider Silk Slippers", Journeyman, "Tailoring", 4321, "Spider Silk Slippers", 1, "Kixxle (Wetlands)"},
	{264050, "Small Silk Pack", Journeyman, "Tailoring", 4245, "Small Silk Pack", 1, "Kzixx (Duskwood)"},
	{264115, "Earthen Silk Belt", Expert, "Tailoring", 7061, "Earthen Silk Belt", 1, "Petra Grossen (Un'Goro Crater)"},
	{264106, "Crimson Silk Robe", Expert, "Tailoring", 7063, "Crimson Silk Robe", 1, "Tabetha (Dustwallow Marsh)"},
	{264109, "Star Belt", Expert, "Tailoring", 4329, "Star Belt", 1, "Mylentha Riverbend (Moonglade)"},
	{264110, "Black Mageweave Vest", Expert, "Tailoring", 9998, "Black Mageweave Vest", 1, "Spek (Riverglades)"},
	{264113, "White Bandit Mask", Expert, "Tailoring", 10008, "White Bandit Mask", 1, "Vizzklick (Tanaris)"},
	{264112, "Orange Martial Shirt", Expert, "Tailoring", 10052, "Orange Martial Shirt", 1, "Bullets Bigblast"},
	{264107, "Shadoweave Robe", Expert, "Tailoring", 10004, "Shadoweave Robe", 1, "Eridan Bluewind (Felwood)"},
	{264111, "Red Mageweave Pants", Expert, "Tailoring", 10009, "Red Mageweave Pants", 1,
		"Lookout Captain Lolo Longstriker (Searing Gorge)"},
	{264104, "Mageweave Bag", Expert, "Tailoring", 10050, "Mageweave Bag", 1, "Rigglefuzz (Badlands)"},
	{264105, "Shadoweave Gloves", Expert, "Tailoring", 10023, "Shadoweave Gloves", 1, "Willow (Desolace)"},
	{264108, "Enchanted Mageweave Pouch", Expert, "Tailoring", 22246, "Enchanted Mageweave Pouch", 1, ""},
	{264114, "Cindercloth Robe", Expert, "Tailoring", 10042, "Cindercloth Robe", 1, "Atal'ai Exile (Hinterlands)"},
	{264155, "Tuxedo Jacket", Artisan, "Tailoring", 10036, "Tuxedo Jacket", 1, "Hastings (Deadwind Pass)"},
	{264158, "Shadoweave Mask", Artisan, "Tailoring", 10025, "Shadoweave Mask", 1, "Hermit Ortell (Silithus)"},
	{264153, "Runecloth Bag", Artisan, "Tailoring", 14046, "Runecloth Bag", 1, "Kum'isha the Collector (Blasted Lands)"},
	{264160, "Soul Pouch", Artisan, "Tailoring", 21340, "Soul Pouch", 1, "Winterspring"},
	{264159, "Ghostweave Vest", Artisan, "Tailoring", 14141, "Ghostweave Vest", 1, ""},
	{264157, "Cenarion Herb Bag", Artisan, "Tailoring", 22251, "Cenarion Herb Bag", 1, ""},
	{264154, "Runecloth Boots", Artisan, "Tailoring", 13864, "Runecloth Boots", 1, "Gorzeeki Wildeyes (Burning Steppes)"},
	{264156, "Felcloth Boots", Artisan, "Tailoring", 14108, "Felcloth Boots", 1, ""},
	{264152, "Wizardweave Turban", Artisan, "Tailoring", 14130, "Wizardweave Turban", 1, ""},
}

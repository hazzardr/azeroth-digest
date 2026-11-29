-- Azeroth Digest's prices on Daylight UI's own auction house (its
-- DaylightUI_AuctionHouse module), for players who sell through it. Nothing
-- here runs without it; everyone else has the post planner (Planner.lua).
--
--   * Its Sell tab's price follows the item's operation (Operations.lua,
--     priced by Pricing.lua) once the item's search
--     is back: Azeroth Digest's usual price when no one else is selling,
--     the usual price (in the warning color, to hold) when the cheapest is
--     under the floor, the cap when it's far above. Otherwise its own
--     undercut stands (an operation's undercut is the planner's only).
--     The line under it says, in short, whether it's a good post and the
--     numbers: usual, floor, cap, the operation.
--   * Its Sell tab's "How many" starts at what the operation's keep and
--     postCap leave, when either is set.
--   * The post planner docks beside its window while it's up.
--
-- Its Sell tab is changed through me.Wrap, as API.md says to change one of
-- Daylight UI's functions. Those aren't promised across its updates: if one
-- is renamed the wrap does nothing, and an error in ours falls back to
-- Daylight UI's own price.

local _, ns = ...

local API = DaylightUI and DaylightUI.API
local me = ns.daylightMe -- Daylight.lua's, from 1.7
if not API or not me or type(me.Wrap) ~= "function" then return end

local WINDOW = "DaylightUIAuctionHouse"

-- Its window while it's up, else nil.
function ns.DaylightAuctionWindow()
	local f = _G[WINDOW]
	if type(f) == "table" and f.IsShown and f:IsShown() then return f end
	return nil
end

-- The Sell tab's price -----------------------------------------------------------------

-- The hints beside the price are as short as Daylight UI's own ("under half
-- the usual price"): its form has room for no more, and the line under it
-- (DaylightSellWhy) says the whole of it.
--
-- d is Daylight UI's decision for a Sell row r (r.key, r.itemID, r.classID;
-- d.unit, d.fresh, d.mine, d.none, d.lowest, d.failed); this changes it in
-- place, marking d.azdg with why ("none", "floor", "cap") when it does.
-- ah is the module's ns, for its rounding (gear goes in whole silver).
function ns.DaylightSellPrice(r, d, ah)
	if type(d) ~= "table" or d.failed or not d.fresh or d.mine then return end
	-- a random-suffix piece of gear: the history is the plain item's
	if not tostring(r.key):match("^%d+$") then return end
	local b = ns.PriceBasics(r.itemID)
	if not b then return end
	d.azdgBasics = b
	local post, sell = ah and ah.Post, ah and ah.SellPage
	local kind = sell and sell.Kind and sell.Kind(r.key, r.classID)
	local function round(copper, down)
		if post and post.Round then return post.Round(copper, kind, down, r.key) end
		return math.floor(copper)
	end
	local rules = b.rules
	if d.none then
		if rules.none == "cap" then
			d.unit, d.azdg, d.far = round(b.cap, true), "none", false
			d.hint = "no one else selling: AZDG cap"
		else
			d.unit, d.azdg, d.far = round(b.usual, false), "none", false
			d.hint = "no one else selling: AZDG usual"
		end
	elseif d.unit and d.unit < b.floor then
		if rules.under == "floor" then
			d.unit, d.azdg, d.far = round(b.floor, false), "floor", false
			d.hint = "under AZDG floor: at floor"
		else
			d.unit, d.azdg, d.far = round(b.usual, false), "floor", true
			d.hint = "under AZDG floor: hold?"
		end
	elseif d.unit and d.unit > b.cap then
		d.unit, d.azdg, d.far = round(b.cap, true), "cap", false
		d.hint = "far above usual: AZDG cap"
	end
end

-- The Sell tab's line under the price: a verdict, colored, then the numbers
-- behind it, as "Hold: cheapest 95s < floor 1g08s · usual 1g25s · Herbs".
-- The floor is tagged when something other than the 30-day median set it
-- (mats, paid, DE, min); a group's operation other than Default ends it.
-- Daylight UI's own sentence before the search, for your own listing, or
-- without history (no d.azdgBasics).
local GOOD, WARN, BAD = "ff33dd33", "ffffcc00", "ffff4040"
local FLOOR_TAG = { min = "min", cost = "mats", paid = "paid", de = "DE" }

function ns.DaylightSellWhy(d, theirs)
	local b, m = d.azdgBasics, ns.FormatMoney
	if not b then return theirs end
	local r = b.rules
	local tag = FLOOR_TAG[b.floorBy]
	local floor = "floor " .. m(b.floor) .. (tag and " (" .. tag .. ")" or "")
	local usual, cap = "usual " .. m(b.usual), "cap " .. m(b.cap)
	local color, word, parts
	if d.azdg == "none" then
		color, word = WARN, "None listed"
		parts = r.none == "cap" and { cap, usual } or { usual, floor }
	elseif d.azdg == "floor" then
		color, word = BAD, "Hold"
		if r.under == "floor" then color, word = WARN, "At floor" end
		parts = { "cheapest " .. m(d.lowest) .. " < " .. floor, usual }
	elseif d.azdg == "cap" then
		color, word = WARN, "Capped"
		parts = { "cheapest " .. m(d.lowest) .. " > " .. cap, usual }
	elseif type(d.unit) == "number" then
		color, word = GOOD, "Good"
		local at
		if type(d.lowest) ~= "number" then
			at = m(d.unit)
		elseif d.unit < d.lowest then
			at = m(d.lowest - d.unit) .. " under " .. m(d.lowest)
		elseif d.unit == d.lowest then
			at = "matches " .. m(d.lowest)
		else
			at = m(d.unit - d.lowest) .. " over " .. m(d.lowest)
		end
		parts = { at, usual, floor }
	else
		return theirs
	end
	if b.group then parts[#parts + 1] = b.operation end
	return "|c" .. color .. word .. "|r: " .. table.concat(parts, " · ")
end

-- How many the Sell tab starts at: with keep or postCap set, no more than
-- the item's operation leaves (PlanQuantity); else Daylight UI's own (what
-- you last posted of it, or all of it). The plan is kept on the row for the
-- sentence saying why.
function ns.DaylightSellAmount(r, theirs)
	r.azdgQuantity = nil
	local id, have = r.itemID, r.have
	if type(id) ~= "number" or type(have) ~= "number" then return theirs end
	local rules = ns.OperationFor(id)
	if rules.keep == 0 and rules.postCap == 0 then return theirs end
	local q = ns.PlanQuantity(have, rules, ns.Auction.Owned(id))
	if not q then return theirs end -- your auctions not read yet
	r.azdgQuantity = q
	return type(theirs) == "number" and math.min(theirs, q.post) or q.post
end

local function wrapSellPage()
	local ok, mod = pcall(DaylightUI.GetModule, DaylightUI, "AuctionHouse")
	local ah = ok and type(mod) == "table" and mod.ns
	local sell = type(ah) == "table" and ah.SellPage
	if type(sell) ~= "table" or type(sell.Decide) ~= "function" then return end
	me.Wrap(sell, "Decide", function(original, r, ...)
		local d = original(r, ...)
		if type(r) == "table" then ns.DaylightSellPrice(r, d, ah) end
		return d
	end)
	if type(sell.Amount) == "function" then
		me.Wrap(sell, "Amount", function(original, r, ...)
			local theirs = original(r, ...)
			if type(r) ~= "table" then return theirs end
			return ns.DaylightSellAmount(r, theirs)
		end)
	end
	if type(sell.WhyOf) == "function" then
		me.Wrap(sell, "WhyOf", function(original, r, ...)
			local out = original(r, ...)
			if type(r) ~= "table" then return out end
			local d, edit = r.d, sell.edit
			-- a price or amount the player typed is theirs to explain
			if type(d) == "table" and d.azdgBasics and not (edit and edit.unit) then out = ns.DaylightSellWhy(d, out) end
			local q = r.azdgQuantity
			if q and q.why and type(out) == "string" and not (edit and edit.qty) then
				-- after our line, one more part; after Daylight UI's sentence, one more sentence
				local ours = type(d) == "table" and d.azdgBasics and not (edit and edit.unit)
				out = out .. (ours and " · " .. q.why or " " .. q.why .. ".")
			end
			return out
		end)
	end
end

-- The planner beside its window ----------------------------------------------------------

-- Its window is made at login, or later when the player swaps back to it;
-- the holder API.Attach lays over it shows and hides with it.
local attached
local function follow()
	if attached or not API.Attach then return end
	local f = _G[WINDOW]
	local holder = type(f) == "table" and API.Attach(f)
	if not holder then return end
	attached = true
	holder:HookScript("OnShow", function() ns.DockPlanner() end)
	holder:HookScript("OnHide", function() ns.DockPlanner() end)
end

ns.Auction.WhenOpened(function()
	follow()
	ns.DockPlanner()
end)

-- Once this addon has loaded: the auction house module, an optional
-- dependency, has loaded before it.
ns.WhenSaved(wrapSellPage)

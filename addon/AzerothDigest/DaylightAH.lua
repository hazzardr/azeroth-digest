-- Azeroth Digest's prices on Daylight UI's own auction house (its
-- DaylightUI_AuctionHouse module), for players who sell through it. Nothing
-- here runs without it; everyone else has the post planner (Planner.lua).
--
--   * Its Sell tab's price follows the item's operation (Operations.lua,
--     priced by Pricing.lua) once the item's search
--     is back: Azeroth Digest's usual price when no one else is selling,
--     the usual price (in the warning color, to hold) when the cheapest is
--     under the floor, the cap when it's far above. Otherwise its own
--     undercut stands (an operation's undercut is the planner's only), and
--     its line saying why adds the usual price.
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

-- The Sell tab's sentence saying why, for a row whose price we changed
-- (d.azdg); for one we didn't, Daylight UI's own with the usual price after.
-- With an operation other than Default, the sentence ends naming it.
function ns.DaylightSellWhy(d, theirs)
	local b, m = d.azdgBasics, ns.FormatMoney
	if not b then return theirs end
	local r, out = b.rules, nil
	local floorWhat = b.floorWhy
	if d.azdg == "none" then
		if r.none == "cap" then
			out = string.format("%s each: no one else is selling it, so Azeroth Digest's cap (%d%% of the usual %s).",
				m(d.unit), r.capPct, m(b.usual))
		else
			out = string.format("%s each: no one else is selling it, so Azeroth Digest's usual price (%s, never"
				.. " under %d%% of the 30-day).", m(d.unit), ns.ChoiceText("basis", r.basis), r.floorPct)
		end
	elseif d.azdg == "floor" then
		if r.under == "floor" then
			out = string.format("%s each: the cheapest one up (%s) is under Azeroth Digest's floor (%s, %s), so the"
				.. " floor.", m(d.unit), m(d.lowest), m(b.floor), floorWhat)
		else
			out = string.format("%s each: the cheapest one up (%s) is under Azeroth Digest's floor (%s, %s), so the"
				.. " usual price. You may want to hold it.", m(d.unit), m(d.lowest), m(b.floor), floorWhat)
		end
	elseif d.azdg == "cap" then
		out = string.format("%s each: the cheapest one up (%s) is far above usual, so Azeroth Digest's cap"
			.. " (%d%% of the usual %s).", m(d.unit), m(d.lowest), r.capPct, m(b.usual))
	elseif type(theirs) == "string" then
		out = theirs .. " Azeroth Digest's usual price: " .. m(b.usual) .. "."
	else
		return theirs
	end
	if b.group then out = out .. " Operation: " .. b.operation .. "." end
	return out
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
			if q and q.why and type(out) == "string" and not (edit and edit.qty) then out = out .. " " .. q.why .. "." end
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

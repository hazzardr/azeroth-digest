-- The price to post an item at, from its history: one rule for the post
-- planner (Planner.lua) and for Daylight UI's Sell tab (DaylightAH.lua), the
-- same for every group for now.
--
--   usual    the 7-day median (30-day, then the last day's, without one),
--            never under the floor
--   floor    90% of the 30-day median (of the usual price without one)
--   cap      150% of the usual price
--   post at  1c under the cheapest listing, between the floor and the cap;
--            the usual price when none is listed or the cheapest is under the
--            floor (then it says to hold); the cheapest when it's yours

local _, ns = ...
local AD = ns.AD

local FLOOR, CAP, UNDERCUT = 0.9, 1.5, 1

-- An item's usual price, floor and cap in copper ({ usual, floor, cap }), or
-- nil without history to price it from.
function ns.PriceBasics(id)
	local s = AD.GetStats(id)
	local usual = s and (s.week or s.month or s.day)
	if not usual then return nil end
	local floor = math.floor((s.month or usual) * FLOOR)
	usual = math.max(usual, floor)
	return { usual = usual, floor = floor, cap = math.floor(usual * CAP) }
end

-- The plan for an item, given its search result (nil before one; see
-- Auction.lua): its PriceBasics with price, why (a line saying how the price
-- was picked) and hold (true when it's better not to post now). Nil without
-- history.
function ns.PlanPrice(id, now)
	local plan = ns.PriceBasics(id)
	if not plan then return nil end
	if not now then
		plan.price, plan.why = plan.usual, "The usual price: scan for the cheapest listing now"
	elseif not now.cheapest then
		plan.price, plan.why = plan.usual, "None listed: the usual price"
	elseif now.mine then
		plan.price, plan.why = now.cheapest, "The cheapest is yours: the same price"
	elseif now.cheapest - UNDERCUT < plan.floor then
		plan.price, plan.hold = plan.usual, true
		plan.why = "The cheapest is under your floor: hold, or post at the usual price"
	elseif now.cheapest - UNDERCUT > plan.cap then
		plan.price, plan.why = plan.cap, "The cheapest is far above usual: 150% of the usual price"
	else
		plan.price, plan.why = now.cheapest - UNDERCUT, "1c under the cheapest"
	end
	return plan
end

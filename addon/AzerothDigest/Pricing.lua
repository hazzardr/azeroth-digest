-- The price to post an item at, from its history and its operation's rules
-- (Operations.lua): for the post planner (Planner.lua) and for Daylight UI's
-- Sell tab (DaylightAH.lua). Default's rules, as the addon has always had:
--
--   usual    the 7-day median (the basis; then the 7-day, 30-day and last
--            day's, without one), never under the floor
--   floor    90% of the 30-day median (of the usual price without one), and
--            never under floorMin; with costFloor on, never under what the
--            materials cost (the data's cost) plus costPct, after the auction
--            house's cut; with paidFloor on, never under what you paid on
--            average (the ledger's purchases) plus paidPct, after the cut;
--            with deFloor on, never under what disenchanting it is worth
--            (Disenchant.lua), after the cut
--   cap      150% of the usual price
--   post at  1c under the cheapest listing, between the floor and the cap;
--            when none is listed, the usual price (or the cap); when the
--            cheapest is under the floor, the usual price (then it says to
--            hold) or the floor; the cheapest when it's yours

local _, ns = ...
local AD = ns.AD

-- The share of a sale the auction house keeps.
local CUT = 0.05

-- An item's usual price, floor and cap in copper, with what set them:
-- { usual, floor, cap, rules, operation = its name, group = the group it came
-- from (nil for Default), otherGroup, otherOp (another of its groups with a
-- different operation), cost (what its materials cost, when known), paid
-- (what you paid on average, with paidFloor on and purchases), de (what
-- disenchanting it is worth, with deFloor on), floorBy ("median", "min",
-- "cost", "paid" or "de": which part of the rule set the floor), floorWhy
-- (that, in words) }. Nil without history to price it from. rules and
-- operation, when given, are used instead of the item's own.
function ns.PriceBasics(id, rules, operation)
	local group, otherGroup, otherOp
	if not rules then rules, operation, group, otherGroup, otherOp = ns.OperationFor(id) end
	local s = AD.GetStats(id)
	local usual = s and (s[rules.basis] or s.week or s.month or s.day)
	if not usual then return nil end
	local floor, floorBy = math.floor((s.month or usual) * rules.floorPct / 100), "median"
	if rules.floorMin > floor then floor, floorBy = rules.floorMin, "min" end
	local floorWhy = string.format("%d%% of the 30-day median", rules.floorPct)
	-- what clears an amount plus pct once the auction house has its cut (in whole copper: up)
	local function clearing(amount, pct) return math.ceil(amount * (100 + pct) / 100 / (1 - CUT) - 1e-9) end
	if rules.costFloor == "on" and s.cost then
		local byCost = clearing(s.cost, rules.costPct)
		if byCost > floor then floor, floorBy = byCost, "cost" end
	end
	local paid = rules.paidFloor == "on" and ns.AveragePaid and ns.AveragePaid(id) or nil
	if paid then
		local byPaid = clearing(paid, rules.paidPct)
		if byPaid > floor then floor, floorBy = byPaid, "paid" end
	end
	local de = rules.deFloor == "on" and ns.DisenchantValue(id) or nil
	if de then
		local byDe = clearing(de, 0)
		if byDe > floor then floor, floorBy = byDe, "de" end
	end
	if floorBy == "min" then
		floorWhy = floorWhy .. ", at least " .. ns.FormatMoney(rules.floorMin)
	elseif floorBy == "cost" then
		floorWhy = string.format("the materials (%s) + %d%%, after the auction house's cut", ns.FormatMoney(s.cost),
			rules.costPct)
	elseif floorBy == "paid" then
		floorWhy = string.format("what you paid on average (%s) + %d%%, after the auction house's cut",
			ns.FormatMoney(paid), rules.paidPct)
	elseif floorBy == "de" then
		floorWhy = string.format("what disenchanting it is worth (about %s), after the auction house's cut",
			ns.FormatMoney(de))
	end
	usual = math.max(usual, floor)
	return { usual = usual, floor = floor, cap = math.floor(usual * rules.capPct / 100), rules = rules,
		operation = operation or ns.DEFAULT_OPERATION, group = group, otherGroup = otherGroup, otherOp = otherOp,
		cost = s.cost, paid = paid, de = de, floorBy = floorBy, floorWhy = floorWhy }
end

local function undercutText(rules)
	return (rules.undercut == 1 and "1c" or ns.FormatMoney(rules.undercut)) .. " under the cheapest"
end

-- The plan for an item, given its search result (nil before one; see
-- Auction.lua): its PriceBasics with price, why (a line saying how the price
-- was picked) and hold (true when it's better not to post now). Nil without
-- history.
function ns.PlanPrice(id, now, rules, operation)
	local plan = ns.PriceBasics(id, rules, operation)
	if not plan then return nil end
	local r = plan.rules
	if not now then
		plan.price, plan.why = plan.usual, "The usual price: scan for the cheapest listing now"
	elseif not now.cheapest then
		if r.none == "cap" then
			plan.price, plan.why = plan.cap, "None listed: the cap"
		else
			plan.price, plan.why = plan.usual, "None listed: the usual price"
		end
	elseif now.mine then
		plan.price, plan.why = now.cheapest, "The cheapest is yours: the same price"
	elseif now.cheapest - r.undercut < plan.floor then
		if r.under == "floor" then
			plan.price, plan.why = plan.floor, "The cheapest is under your floor: the floor"
		else
			plan.price, plan.hold = plan.usual, true
			plan.why = "The cheapest is under your floor: hold, or post at the usual price"
		end
	elseif now.cheapest - r.undercut > plan.cap then
		plan.price = plan.cap
		plan.why = string.format("The cheapest is far above usual: %d%% of the usual price", r.capPct)
	else
		plan.price, plan.why = now.cheapest - r.undercut, undercutText(r)
	end
	return plan
end

-- A line naming the operation that priced plan, and one warning that
-- another of the item's groups has a different one, for tooltips; nil for
-- Default with nothing to warn about.
function ns.OperationLines(plan)
	local first, second
	if plan.group then first = string.format("Operation: %s (group %s)", plan.operation, plan.group) end
	if plan.otherGroup then
		second = string.format("%s is also in %s, which uses %s", plan.group and "It" or "This item",
			plan.otherGroup, plan.otherOp)
	end
	return first, second
end

-- How many of an item to post, by its operation's rules: what you have, less
-- keep, and with postCap, no more than it less what you have up. Returns
-- { post, limited (true when a rule cut it), why (a short line, nil when no
-- rule cut it) }, or nil when postCap needs your auctions and they haven't
-- been read yet (not when keep leaves none anyway).
function ns.PlanQuantity(have, rules, up)
	local post, parts = math.max(0, have - rules.keep), {}
	if rules.keep > 0 then parts[#parts + 1] = "keeping " .. ns.FormatCount(rules.keep) end
	if rules.postCap > 0 and post > 0 then
		if not up then return nil end
		post = math.min(post, math.max(0, rules.postCap - up))
		parts[#parts + 1] = string.format("%s of at most %s up", ns.FormatCount(up), ns.FormatCount(rules.postCap))
	end
	local limited = post < have
	return { post = post, limited = limited,
		why = limited and string.format("Post %s of %s: %s", ns.FormatCount(post), ns.FormatCount(have),
			table.concat(parts, ", ")) or nil }
end

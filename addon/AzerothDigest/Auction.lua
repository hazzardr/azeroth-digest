-- The auction house, for the post planner (Planner.lua): whether it's open,
-- an item's cheapest listing right now, and how many of it you have up.
-- Forever's client has the modern auction house (C_AuctionHouse and its
-- AuctionHouseFrame), and every call to it is in this file.
--
-- Searches go one at a time, when the auction house's throttle allows.
-- Searching needs no click; posting, buying and cancelling will (a hardware
-- event each), so those will be buttons the player presses.

local _, ns = ...

local Auction = {}
ns.Auction = Auction

-- Seconds a search waits for its results before giving up on them.
local TIMEOUT = 5

local open = false
local opened, closed = {}, {}
local queue = {}  -- searches waiting: { id, done = { fn, ... } }
local current     -- the search sent, until its results arrive
local owned       -- item ID -> how many of yours are up, once read since the auction house opened
local ownedWanted = false -- a read of your auctions waits for the throttle
local ownedChanged = {}

function Auction.IsOpen() return open end

-- fn() each time the auction house opens, or closes.
function Auction.WhenOpened(fn) opened[#opened + 1] = fn end
function Auction.WhenClosed(fn) closed[#closed + 1] = fn end

-- What a search found, for Planner.lua:
--   cheapest   the cheapest buyout's unit price in copper; nil when none is listed
--   mine       the cheapest is yours
--   quantity   units listed in all
local function found()
	return { quantity = 0 }
end

local function consider(r, unit, quantity, yours)
	r.quantity = r.quantity + (quantity or 0)
	if not unit then return end -- bid only
	if not r.cheapest or unit < r.cheapest then
		r.cheapest, r.mine = unit, yours or false
	elseif unit == r.cheapest and yours then
		r.mine = true
	end
end

local function commodityResults(id)
	local r = found()
	for i = 1, C_AuctionHouse.GetNumCommoditySearchResults(id) or 0 do
		local info = C_AuctionHouse.GetCommoditySearchResultInfo(id, i)
		if info then consider(r, info.unitPrice, info.quantity, info.containsOwnerItem) end
	end
	return r
end

local function itemResults(key)
	local r = found()
	for i = 1, C_AuctionHouse.GetNumItemSearchResults(key) or 0 do
		local info = C_AuctionHouse.GetItemSearchResultInfo(key, i)
		if info then
			local quantity = math.max(info.quantity or 1, 1)
			local unit = info.buyoutAmount and math.floor(info.buyoutAmount / quantity)
			consider(r, unit, info.quantity, info.containsOwnerItem)
		end
	end
	return r
end

local sendNext

-- The current search is over: its callbacks get result (nil when it timed
-- out), and the next one goes.
local function finish(result)
	local job = current
	current = nil
	for _, fn in ipairs(job.done) do fn(result) end
	sendNext()
end

local function sorts()
	local order = Enum and Enum.AuctionHouseSortOrder
	return { { sortOrder = order and order.Price or 0, reverseSort = false } }
end

local function ready()
	return not C_AuctionHouse.IsThrottledMessageSystemReady or C_AuctionHouse.IsThrottledMessageSystemReady()
end

-- Your auctions: asked for when nothing else (Daylight UI, the game's own
-- Auctions tab) has asked a moment after the auction house opens or one of
-- yours is posted or cancelled; read from OWNED_AUCTIONS_UPDATED, whoever asked.
local function sendOwned()
	if not ownedWanted or not open or not C_AuctionHouse.QueryOwnedAuctions then return false end
	if not ready() then return true end -- AUCTION_HOUSE_THROTTLED_SYSTEM_READY sends it
	ownedWanted = false
	C_AuctionHouse.QueryOwnedAuctions({})
	return true
end

local function wantOwned()
	ownedWanted = true
	C_Timer.After(0.5, function()
		if ownedWanted and not current then sendOwned() end
	end)
end

-- quiet: read for whoever asked (Auction.Owned), telling no one, as they may be in the middle of using it
local function readOwned(quiet)
	ownedWanted = false
	owned = {}
	local active = Enum and Enum.AuctionStatus and Enum.AuctionStatus.Active or 0
	for i = 1, C_AuctionHouse.GetNumOwnedAuctions and C_AuctionHouse.GetNumOwnedAuctions() or 0 do
		local a = C_AuctionHouse.GetOwnedAuctionInfo(i)
		local id = a and a.itemKey and a.itemKey.itemID
		-- sold ones wait for their money: not up any more
		if id and (a.status or active) == active then owned[id] = (owned[id] or 0) + math.max(a.quantity or 1, 1) end
	end
	if not quiet then
		for _, fn in ipairs(ownedChanged) do fn() end
	end
end

-- How many of an item you have up, or nil before your auctions are read
-- (each time the auction house opens). One someone else asked for whose
-- event hasn't reached us yet is read now: Daylight UI's Sell tab can ask
-- on the same event.
function Auction.Owned(id)
	if not owned and open and (C_AuctionHouse.GetNumOwnedAuctions and C_AuctionHouse.GetNumOwnedAuctions() or 0) > 0 then
		readOwned(true)
	end
	return owned and (owned[id] or 0) or nil
end

-- fn() each time your auctions are read.
function Auction.WhenOwnedChanged(fn) ownedChanged[#ownedChanged + 1] = fn end

function sendNext()
	if current or not open then return end
	if ownedWanted and sendOwned() then return end
	if #queue == 0 then return end
	if not ready() then
		return -- AUCTION_HOUSE_THROTTLED_SYSTEM_READY sends it
	end
	local job = table.remove(queue, 1)
	current = job
	-- yours apart from others', to know when the cheapest is yours
	C_AuctionHouse.SendSearchQuery(C_AuctionHouse.MakeItemKey(job.id), sorts(), true)
	C_Timer.After(TIMEOUT, function()
		if current == job then finish(nil) end
	end)
end

-- Asks for an item's cheapest listing; done(result) when it's known (see
-- found), or done(nil) if the auction house didn't answer. Nothing happens
-- while the auction house is closed.
function Auction.Search(id, done)
	if not open then return false end
	if current and current.id == id then
		table.insert(current.done, done)
		return true
	end
	for _, job in ipairs(queue) do
		if job.id == id then
			table.insert(job.done, done)
			return true
		end
	end
	queue[#queue + 1] = { id = id, done = { done } }
	sendNext()
	return true
end

-- Searches waiting or sent.
function Auction.Pending()
	return #queue + (current and 1 or 0)
end

-- Drops the searches that haven't gone yet.
function Auction.CancelSearches()
	queue = {}
end

local events = CreateFrame("Frame", nil, UIParent)
for _, e in ipairs({ "AUCTION_HOUSE_SHOW", "AUCTION_HOUSE_CLOSED", "COMMODITY_SEARCH_RESULTS_UPDATED",
	"ITEM_SEARCH_RESULTS_UPDATED", "AUCTION_HOUSE_THROTTLED_SYSTEM_READY", "OWNED_AUCTIONS_UPDATED",
	"AUCTION_HOUSE_AUCTION_CREATED", "AUCTION_CANCELED" }) do
	events:RegisterEvent(e)
end
events:SetScript("OnEvent", function(_, event, arg)
	if event == "AUCTION_HOUSE_SHOW" then
		open, owned = true, nil
		wantOwned()
		for _, fn in ipairs(opened) do fn() end
	elseif event == "AUCTION_HOUSE_CLOSED" then
		open, queue, current, owned, ownedWanted = false, {}, nil, nil, false
		for _, fn in ipairs(closed) do fn() end
	elseif event == "COMMODITY_SEARCH_RESULTS_UPDATED" then
		if current and arg == current.id then finish(commodityResults(arg)) end
	elseif event == "ITEM_SEARCH_RESULTS_UPDATED" then
		if current and type(arg) == "table" and arg.itemID == current.id then finish(itemResults(arg)) end
	elseif event == "AUCTION_HOUSE_THROTTLED_SYSTEM_READY" then
		sendNext()
	elseif event == "OWNED_AUCTIONS_UPDATED" then
		readOwned()
	elseif event == "AUCTION_HOUSE_AUCTION_CREATED" or event == "AUCTION_CANCELED" then
		if open then wantOwned() end
	end
end)

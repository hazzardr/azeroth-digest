-- The ledger: what you posted, cancelled, bought, sold and had expire at the
-- auction house, and at what price, whichever addon posted it (the game's
-- window, Daylight UI's, another). The Ledger tab shows it (LedgerTab.lua).
--
--   AzerothDigestDB.ledger.entries = { entry, ... }, oldest first:
--     { t = Unix time, kind = "posted" | "cancelled" | "bought" | "sold" | "expired",
--       item = item ID (nil when only the name is known), name = item name,
--       count = units, unit = copper each, total = copper in all,
--       cut = the auction house's cut (sold), char = "Name-Realm" }
--
-- Posts and cancels are seen as they're asked for (post-hooks on the game's
-- C_AuctionHouse calls, which change nothing about them) and kept when the
-- auction house says they went through. Sales, purchases and expiries are
-- read from the auction house's mail when the mailbox opens: each mail once,
-- however often it's seen, until it's taken.

local _, ns = ...

local MAX = 5000          -- entries kept; the oldest go first
local PENDING_FOR = 30    -- seconds a post or cancel waits for the auction house's word
local MAIL_DAYS = 30      -- days the auction house's mail lasts
local MAIL_BUCKET = 3600  -- a mail's sent time, to the hour, to know it again

local listeners = {}
-- fn() after an entry is added.
function ns.WhenLedgerChanged(fn) listeners[#listeners + 1] = fn end

local function ledger()
	AzerothDigestDB.ledger = AzerothDigestDB.ledger or {}
	local l = AzerothDigestDB.ledger
	l.entries = l.entries or {}
	l.mail = l.mail or {} -- mail already in the ledger: key -> when it was sent
	return l
end

local function character()
	local name = UnitName and UnitName("player") or "?"
	local realm = GetRealmName and GetRealmName() or ""
	return realm ~= "" and (name .. "-" .. realm) or name
end

-- Adds an entry: e's fields as above, stamped with now and the character.
function ns.AddLedgerEntry(e)
	local entries = ledger().entries
	e.t = e.t or time()
	e.char = e.char or character()
	if e.item and not e.name then e.name = ns.ItemName(e.item) end
	if e.unit and e.count and not e.total then e.total = e.unit * e.count end
	if e.total and e.count and e.count > 0 and not e.unit then e.unit = math.floor(e.total / e.count) end
	entries[#entries + 1] = e
	while #entries > MAX do table.remove(entries, 1) end
	for _, fn in ipairs(listeners) do fn(e) end
	return e
end

function ns.LedgerEntries() return ledger().entries end

-- What you paid for each unit of an item on average, over the last PAID_DAYS,
-- from your purchases (every character's), and how many you bought; nil
-- without any. Worked out for every item at once, again after a new entry
-- or an hour.
local PAID_DAYS = 30
local paid, paidAt
listeners[#listeners + 1] = function() paid = nil end
function ns.AveragePaid(id)
	local now = time()
	if not paid or now - paidAt > 3600 then
		paid, paidAt = {}, now
		local since = now - PAID_DAYS * 86400
		for _, e in ipairs(ledger().entries) do
			if e.kind == "bought" and e.item and e.t and e.t >= since and e.total and (e.count or 0) > 0 then
				local p = paid[e.item] or { total = 0, count = 0 }
				p.total, p.count = p.total + e.total, p.count + e.count
				paid[e.item] = p
			end
		end
	end
	local p = paid[id]
	if not p then return nil end
	return p.total / p.count, p.count
end

-- Posts and cancels ---------------------------------------------------------------------

local posts = {}   -- asked for, oldest first: { at, item, count, unit }
local cancels = {} -- auctionID -> { at, item, count, unit }

local function fresh(p) return GetTime() - p.at <= PENDING_FOR end

local function itemOf(location)
	if location and C_Item.GetItemID then return C_Item.GetItemID(location) end
	return nil
end

local function postAsked(location, count, unit)
	local item = itemOf(location)
	if not item or not count or not unit then return end
	posts[#posts + 1] = { at = GetTime(), item = item, count = count, unit = unit }
end

-- The oldest post still waiting, which the auction house's word is about.
local function nextPost()
	while posts[1] and not fresh(posts[1]) do table.remove(posts, 1) end
	return table.remove(posts, 1)
end

-- Whether an owned auction's buyout is for each unit: a commodity's is.
local function eachUnit(itemKey)
	local info = itemKey and C_AuctionHouse.GetItemKeyInfo and C_AuctionHouse.GetItemKeyInfo(itemKey)
	return info and info.isCommodity
end

local function cancelAsked(auctionID)
	for i = 1, C_AuctionHouse.GetNumOwnedAuctions and C_AuctionHouse.GetNumOwnedAuctions() or 0 do
		local a = C_AuctionHouse.GetOwnedAuctionInfo(i)
		if a and a.auctionID == auctionID then
			local count = math.max(a.quantity or 1, 1)
			local buyout = a.buyoutAmount or a.bidAmount
			local unit = buyout and (eachUnit(a.itemKey) and buyout or math.floor(buyout / count))
			cancels[auctionID] = { at = GetTime(), item = a.itemKey and a.itemKey.itemID, count = count, unit = unit }
			return
		end
	end
end

if hooksecurefunc and C_AuctionHouse then
	if C_AuctionHouse.PostCommodity then
		hooksecurefunc(C_AuctionHouse, "PostCommodity", function(location, _, count, unit)
			postAsked(location, count, unit)
		end)
	end
	if C_AuctionHouse.PostItem then
		hooksecurefunc(C_AuctionHouse, "PostItem", function(location, _, count, bid, buyout)
			count = count or 1
			local total = buyout or bid
			postAsked(location, count, total and math.floor(total / math.max(count, 1)))
		end)
	end
	if C_AuctionHouse.CancelAuction then
		hooksecurefunc(C_AuctionHouse, "CancelAuction", cancelAsked)
	end
end

-- Mail -----------------------------------------------------------------------------------

-- A pattern matching the game's mail subject format ("Auction expired: %s"),
-- capturing the item's name.
local function subjectPattern(format)
	if type(format) ~= "string" then return nil end
	local escaped = format:gsub("[%%%^%$%(%)%.%[%]%*%+%-%?]", "%%%0")
	return "^" .. escaped:gsub("%%%%s", "(.+)") .. "$"
end

-- An item's ID from its name: the latest posted entry with it, or the game's
-- item cache.
local function idOfName(name)
	local entries = ledger().entries
	for i = #entries, 1, -1 do
		if entries[i].name == name and entries[i].item then return entries[i].item end
	end
	if C_Item.GetItemInfoInstant then
		local id = C_Item.GetItemInfoInstant(name)
		if type(id) == "number" then return id end
	end
	return nil
end

-- What's attached to mail i: the first item's ID and name, and the units of it.
local function attached(i)
	local id, name, count = nil, nil, 0
	for j = 1, ATTACHMENTS_MAX_RECEIVE or 16 do
		local n, itemID, _, c = GetInboxItem(i, j)
		if n then
			id, name, count = id or itemID, name or n, count + (c or 1)
		end
	end
	return id, name, count
end

-- Reads the inbox: each auction house mail not in the ledger yet goes in.
function ns.ReadAuctionMail()
	local l = ledger()
	local now = time()
	local expired = subjectPattern(AUCTION_EXPIRED_MAIL_SUBJECT)
	for i = 1, GetInboxNumItems() or 0 do
		local _, _, sender, subject, money, _, daysLeft = GetInboxHeaderInfo(i)
		local kind, e
		local invoice, itemName, buyer, bid, _, _, cut, _, _, _, count = GetInboxInvoiceInfo(i)
		if invoice == "seller" and itemName and bid then
			kind = "sold"
			e = { name = itemName, item = idOfName(itemName), count = count or 1, total = bid, cut = cut, buyer = buyer }
		elseif invoice == "buyer" and itemName and bid then
			kind = "bought"
			local id, _, units = attached(i)
			e = { name = itemName, item = id or idOfName(itemName), count = count or (units > 0 and units) or 1, total = bid }
		elseif expired and type(subject) == "string" and subject:match(expired) then
			kind = "expired"
			local id, name, units = attached(i)
			e = { name = name or subject:match(expired), item = id, count = units > 0 and units or nil }
			if e.item and not e.name then e.name = ns.ItemName(e.item) end
		end
		if kind then
			-- The same mail is seen at each look until it's taken: it's known by what it says and when it
			-- was sent, to the hour (the hour before or after too, should its time straddle one).
			local sent = now - (MAIL_DAYS - (daysLeft or MAIL_DAYS)) * 86400
			local bucket = math.floor(sent / MAIL_BUCKET + 0.5)
			local what = table.concat({ kind, tostring(e.name), tostring(e.count), tostring(e.total), tostring(sender),
				tostring(money) }, "|")
			local seen = false
			for d = -1, 1 do
				if l.mail[what .. "|" .. (bucket + d)] then seen = true end
			end
			if not seen then
				l.mail[what .. "|" .. bucket] = sent
				e.kind, e.t = kind, math.floor(sent)
				ns.AddLedgerEntry(e)
			end
		end
	end
	-- mail long gone needn't be remembered
	for key, sent in pairs(l.mail) do
		if now - sent > (MAIL_DAYS + 1) * 86400 then l.mail[key] = nil end
	end
end

-- Events ---------------------------------------------------------------------------------

local events = CreateFrame("Frame", nil, UIParent)
for _, e in ipairs({ "AUCTION_HOUSE_AUCTION_CREATED", "AUCTION_HOUSE_SHOW_ERROR", "AUCTION_CANCELED",
	"MAIL_INBOX_UPDATE" }) do
	events:RegisterEvent(e)
end
events:SetScript("OnEvent", function(_, event, arg)
	if event == "AUCTION_HOUSE_AUCTION_CREATED" then
		local p = nextPost()
		if p then ns.AddLedgerEntry({ kind = "posted", item = p.item, count = p.count, unit = p.unit }) end
	elseif event == "AUCTION_HOUSE_SHOW_ERROR" then
		nextPost() -- the post the error was about didn't go up
	elseif event == "AUCTION_CANCELED" then
		local c = cancels[arg]
		cancels[arg] = nil
		if c and fresh(c) then ns.AddLedgerEntry({ kind = "cancelled", item = c.item, count = c.count, unit = c.unit }) end
	elseif event == "MAIL_INBOX_UPDATE" then
		ns.ReadAuctionMail()
	end
end)

-- /azdg ledger: what's kept, to check it survives a relog (it's saved when you log out or /reload).
ns.commands.ledger = {
	help = "ledger - how many auction house entries the ledger keeps, and the newest",
	fn = function()
		local entries = ledger().entries
		if #entries == 0 then return ns.Print("the ledger is empty: post, sell or buy at the auction house") end
		local last = entries[#entries]
		ns.Print(string.format("%d entries, the newest %s ago: %s %s x%s", #entries, ns.FormatAge(time() - last.t),
			last.kind, tostring(last.name), tostring(last.count or "?")))
	end,
}

-- A line chart over the 30 days of daily prices, with one more point at the
-- end for the last 24 hours (the tooltip's "day"), so the gap between it and
-- the 30-day median line is the 30-day trend. ns.CreateChart(parent) makes
-- one; position its .frame and give it a spec with :Draw.
--
--   spec.from       Unix time the first day starts (ns.DailyFrom())
--   spec.values     value by slot: 0-29 the days, 30 the last 24 hours; gaps are nil
--   spec.baseline   { value =, label = }: a level line, the 30-day median
--   spec.format     fn(value) -> text, for the axis and the tooltip
--   spec.floor      the lowest the axis may go (0 for prices)
--   spec.detail     fn(slot) -> a grey tooltip line, or nil
--   spec.empty      what to say when there are no values

local _, ns = ...

local DAY = 24 * 3600
local DAYS = 30
local NOW = DAYS -- the last 24 hours' slot

local LEFT, BOTTOM, TOP, RIGHT = 100, 18, 10, 16

-- The chart's colors, read at each draw (Daylight UI's look can change): the
-- prices in the accent, the level lines in the label color, the last 24
-- hours' dot in the value color.
local function colors()
	return ns.UI.Accent({ 0.4, 0.73, 1 }), ns.UI.Color("label", { 0.75, 0.75, 0.75 }), ns.UI.Color("value")
end

-- "Nov 3" for a slot's day; "Last 24 hours" for the last one.
function ns.SlotLabel(from, slot)
	if slot == NOW then return "Last 24 hours" end
	local t = from + slot * DAY
	return date("!%b ", t) .. tonumber(date("!%d", t))
end

local Chart = {}
Chart.__index = Chart

-- Pools: the chart's lines, textures and labels, reused on each draw.
local function take(pool, make)
	pool.used = pool.used + 1
	local obj = pool[pool.used]
	if not obj then
		obj = make()
		pool[pool.used] = obj
	end
	obj:Show()
	return obj
end

local function release(pool)
	for i = 1, #pool do pool[i]:Hide() end
	pool.used = 0
end

function Chart:Line(x1, y1, x2, y2, color, alpha, thickness)
	local line = take(self.lines, function() return self.plot:CreateLine(nil, "ARTWORK") end)
	line:SetColorTexture(color[1], color[2], color[3], alpha or 1)
	line:SetThickness(thickness or 1)
	line:SetStartPoint("BOTTOMLEFT", self.plot, x1, y1)
	line:SetEndPoint("BOTTOMLEFT", self.plot, x2, y2)
	return line
end

function Chart:Dot(x, y, size, color)
	local dot = take(self.dots, function() return self.plot:CreateTexture(nil, "OVERLAY") end)
	dot:SetColorTexture(color[1], color[2], color[3], 1)
	dot:SetSize(size, size)
	dot:ClearAllPoints()
	dot:SetPoint("CENTER", self.plot, "BOTTOMLEFT", x, y)
	return dot
end

function Chart:Label(text, point, x, y)
	local fs = take(self.labels, function() return ns.UI.Text(self.frame, "tiny", "off") end)
	fs:SetText(text)
	fs:ClearAllPoints()
	fs:SetPoint(point, self.plot, "BOTTOMLEFT", x, y)
	return fs
end

-- The value range the axis shows: the values and the level line, with room
-- above and below.
local function range(spec)
	local lo, hi
	local function see(v)
		if v == nil then return end
		lo, hi = math.min(lo or v, v), math.max(hi or v, v)
	end
	for slot = 0, NOW do see(spec.values[slot]) end
	if spec.baseline then see(spec.baseline.value) end
	local pad = (hi - lo) * 0.1
	if pad == 0 then pad = math.max(math.abs(hi) * 0.05, 0.01) end
	lo, hi = lo - pad, hi + pad
	if spec.floor then lo = math.max(lo, spec.floor) end
	return lo, hi
end

function Chart:Draw(spec)
	self.spec = spec
	release(self.lines)
	release(self.dots)
	release(self.labels)
	for _, hit in ipairs(self.hits) do hit:Hide() end
	self.marker:Hide()
	local any = false
	for slot = 0, NOW do any = any or spec.values[slot] ~= nil end
	self.empty:SetText(any and "" or (spec.empty or ""))
	local w, h = self.plot:GetWidth(), self.plot:GetHeight()
	if not any or w <= 0 or h <= 0 then return end -- OnSizeChanged draws it once it has a size

	local LINE, LEVEL, NOW_DOT = colors()
	local lo, hi = range(spec)
	local function x(slot) return slot / NOW * w end
	local function y(v) return (v - lo) / (hi - lo) * h end

	-- the axis: a faint line and a label at the bottom, middle and top
	for k = 0, 2 do
		local v = lo + (hi - lo) * k / 2
		self:Line(0, y(v), w, y(v), LEVEL, 0.12)
		self:Label(spec.format(v), "RIGHT", -6, y(v))
	end
	-- dates under it: the first one starts at the left edge, the last ends at the right
	local anchors = { [0] = "TOPLEFT", [10] = "TOP", [20] = "TOP", [NOW] = "TOPRIGHT" }
	for _, slot in ipairs({ 0, 10, 20, NOW }) do
		self:Label(ns.SlotLabel(spec.from, slot), anchors[slot], x(slot) + (slot == NOW and 8 or 0), -4)
	end

	-- the level line, labeled at its right end
	if spec.baseline then
		local by = y(spec.baseline.value)
		self:Line(0, by, w, by, LEVEL, 0.7)
		self:Label(spec.baseline.label, "BOTTOMRIGHT", w, by + 2)
	end

	-- the days, joined where there's no gap; the last 24 hours joined fainter
	for slot = 0, DAYS - 2 do
		local a, b = spec.values[slot], spec.values[slot + 1]
		if a and b then self:Line(x(slot), y(a), x(slot + 1), y(b), LINE, 1, 2) end
	end
	local last, now = spec.values[DAYS - 1], spec.values[NOW]
	if last and now then self:Line(x(DAYS - 1), y(last), x(NOW), y(now), LINE, 0.45, 2) end
	for slot = 0, NOW do
		local v = spec.values[slot]
		if v then
			if slot == NOW then self:Dot(x(slot), y(v), 7, NOW_DOT) else self:Dot(x(slot), y(v), 4, LINE) end
		end
	end

	-- a strip for each slot that shows its value on hover
	local strip = w / NOW
	for slot = 0, NOW do
		local hit = self.hits[slot + 1]
		if not hit then
			hit = CreateFrame("Button", nil, self.plot)
			hit:SetScript("OnEnter", function(b) self:Hover(b.slot, b) end)
			hit:SetScript("OnLeave", function()
				self.marker:Hide()
				GameTooltip:Hide()
			end)
			self.hits[slot + 1] = hit
		end
		hit.slot = slot
		hit:ClearAllPoints()
		hit:SetPoint("BOTTOMLEFT", self.plot, "BOTTOMLEFT", math.max(x(slot) - strip / 2, 0), 0)
		hit:SetSize(strip, h)
		hit:Show()
	end
end

function Chart:Hover(slot, owner)
	local spec = self.spec
	local w = self.plot:GetWidth()
	self.marker:ClearAllPoints()
	self.marker:SetPoint("TOP", self.plot, "TOPLEFT", slot / NOW * w, 0)
	self.marker:SetPoint("BOTTOM", self.plot, "BOTTOMLEFT", slot / NOW * w, 0)
	self.marker:Show()
	GameTooltip:SetOwner(owner, "ANCHOR_RIGHT")
	GameTooltip:AddLine(ns.SlotLabel(spec.from, slot), 1, 1, 1)
	local v = spec.values[slot]
	GameTooltip:AddLine(v ~= nil and spec.format(v) or "no price that day", 1, 1, 1)
	local detail = spec.detail and spec.detail(slot)
	if detail then GameTooltip:AddLine(detail, 0.6, 0.6, 0.6) end
	GameTooltip:Show()
end

function ns.CreateChart(parent)
	local f = CreateFrame("Frame", nil, parent)
	local c = setmetatable({ frame = f, hits = {},
		lines = { used = 0 }, dots = { used = 0 }, labels = { used = 0 } }, Chart)
	local bg = f:CreateTexture(nil, "BACKGROUND")
	bg:SetAllPoints()
	bg:SetColorTexture(0, 0, 0, 0.25)
	c.plot = CreateFrame("Frame", nil, f)
	c.plot:SetPoint("TOPLEFT", f, "TOPLEFT", LEFT, -TOP)
	c.plot:SetPoint("BOTTOMRIGHT", f, "BOTTOMRIGHT", -RIGHT, BOTTOM)
	c.marker = c.plot:CreateTexture(nil, "OVERLAY")
	c.marker:SetColorTexture(1, 1, 1, 0.3)
	c.marker:SetWidth(1)
	c.marker:Hide()
	c.empty = ns.UI.Text(f, "body", "off")
	c.empty:SetPoint("CENTER")
	c.plot:SetScript("OnSizeChanged", function() if c.spec then c:Draw(c.spec) end end)
	return c
end

-- The Azeroth Digest window, /azdg: a tab for each part of the addon (the
-- Groups tab is GroupsTab.lua). It's built the first time it opens, so a
-- session that never opens it costs nothing. With Daylight UI it wears
-- Daylight UI's window shell, with the tabs along the title (UI.lua); without
-- it, the game's, with the tabs along the bottom.

local _, ns = ...
local AD = ns.AD

local WIDTH, HEIGHT = 940, 580 -- GroupsTab.lua's columns fit this width

-- Tabs in order: { title, build = fn(panel), show = fn(panel), panel }.
-- build runs once, the first time the tab is picked; show each time it is.
local tabs = {}
local frame

local function sound(name)
	if SOUNDKIT and SOUNDKIT[name] then PlaySound(SOUNDKIT[name]) end
end

function ns.AddTab(title, spec)
	tabs[#tabs + 1] = { title = title, build = spec.build, show = spec.show }
end

-- The market and the data's age, or why there's no data, along the bottom.
local function updateStatus()
	local problem = ns.DataProblem()
	if problem then
		frame.Status:SetText(problem)
	else
		frame.Status:SetText(string.format("%s auction house, data %s old",
			AD.MarketName(), ns.FormatAge(AD.DataAge())))
	end
end

local function selectTab(index)
	frame.selected = index
	if frame.tabButtons then
		for i, b in ipairs(frame.tabButtons) do b:SetSelected(i == index) end
	else
		PanelTemplates_SetTab(frame, index)
	end
	for i, tab in ipairs(tabs) do
		if i == index then
			if not tab.panel then
				tab.panel = CreateFrame("Frame", nil, frame)
				tab.panel:SetPoint("TOPLEFT", frame.Inset, "TOPLEFT", 4, -4)
				tab.panel:SetPoint("BOTTOMRIGHT", frame.Inset, "BOTTOMRIGHT", -4, 4)
				tab.build(tab.panel)
			end
			tab.panel:Show()
			if tab.show then tab.show(tab.panel) end
		elseif tab.panel then
			tab.panel:Hide()
		end
	end
	if AzerothDigestDB then AzerothDigestDB.tab = tabs[index].title end
	updateStatus()
end

-- The game's window, its tabs along the bottom.
local function gameShell()
	frame = CreateFrame("Frame", "AzerothDigestFrame", UIParent, "ButtonFrameTemplate")
	ButtonFrameTemplate_HidePortrait(frame)
	frame:SetSize(WIDTH, HEIGHT)
	frame:SetTitle("Azeroth Digest")
	frame.Status = ns.UI.Text(frame, "tiny", "off")
	frame.Status:SetPoint("BOTTOMLEFT", frame, "BOTTOMLEFT", 14, 8)

	for i, tab in ipairs(tabs) do
		local button = CreateFrame("Button", nil, frame, "PanelTabButtonTemplate") -- adds itself to frame.Tabs
		button:SetID(i)
		button:SetText(tab.title)
		if i == 1 then button:SetPoint("TOPLEFT", frame, "BOTTOMLEFT", 12, 2) end
		button:SetScript("OnClick", function(self)
			sound("IG_CHARACTER_INFO_TAB")
			selectTab(self:GetID())
		end)
	end
	PanelTemplates_SetNumTabs(frame, #tabs) -- anchors the rest after the first
end

-- Daylight UI's window shell, as its character window: the title on the left,
-- the tabs' words along the right of the title row (the open one in the accent,
-- underlined), a faint rule under them.
local function daylightShell()
	local UI = ns.UI
	frame = CreateFrame("Frame", "AzerothDigestFrame", UIParent)
	frame:SetSize(WIDTH, HEIGHT)
	UI.Skin(frame, { window = true })
	local title = UI.Text(frame, "title", "title")
	title:SetPoint("TOPLEFT", frame, "TOPLEFT", 16, -14)
	title:SetText("Azeroth Digest")
	local close = UI.Close(frame, function() frame:Hide() end)
	close:SetPoint("TOPRIGHT", frame, "TOPRIGHT", -10, -10)

	frame.tabButtons = {}
	local right = close
	for i = #tabs, 1, -1 do
		local b = UI.Tab(frame, tabs[i].title, 84, function() selectTab(i) end)
		b:SetPoint("RIGHT", right, "LEFT", i == #tabs and -12 or 0, 0)
		frame.tabButtons[i], right = b, b
	end
	local rule = UI.Rule(frame, 0.25)
	rule:SetPoint("TOPLEFT", frame, "TOPLEFT", 12, -42)
	rule:SetPoint("TOPRIGHT", frame, "TOPRIGHT", -12, -42)

	frame.Inset = CreateFrame("Frame", nil, frame)
	frame.Inset:SetPoint("TOPLEFT", frame, "TOPLEFT", 12, -50)
	frame.Inset:SetPoint("BOTTOMRIGHT", frame, "BOTTOMRIGHT", -12, 26)
	frame.Status = UI.Text(frame, "tiny", "off")
	frame.Status:SetPoint("BOTTOMLEFT", frame, "BOTTOMLEFT", 16, 10)
end

local function build()
	if ns.UI.daylight then daylightShell() else gameShell() end
	frame:SetPoint("CENTER")
	frame:SetToplevel(true)
	frame:SetClampedToScreen(true)
	frame:SetMovable(true)
	frame:EnableMouse(true)
	frame:RegisterForDrag("LeftButton")
	frame:SetScript("OnDragStart", frame.StartMoving)
	frame:SetScript("OnDragStop", frame.StopMovingOrSizing)
	-- Escape closes it, like the game's own windows.
	table.insert(UISpecialFrames, "AzerothDigestFrame")

	frame:SetScript("OnShow", function()
		sound("IG_CHARACTER_INFO_OPEN")
		selectTab(frame.selected or 1)
	end)
	frame:SetScript("OnHide", function() sound("IG_CHARACTER_INFO_CLOSE") end)

	-- The tab the window was left on last time.
	local wanted = AzerothDigestDB and AzerothDigestDB.tab
	for i, tab in ipairs(tabs) do
		if tab.title == wanted then frame.selected = i end
	end
	frame:Hide()
end

-- Opens the window (on the tab called title, if given) or closes it.
function ns.ToggleWindow(title)
	if not frame then build() end
	if title then
		for i, tab in ipairs(tabs) do
			if tab.title:lower() == title:lower() then frame.selected = i end
		end
	end
	if frame:IsShown() and not title then
		frame:Hide()
	elseif frame:IsShown() then
		selectTab(frame.selected)
	else
		frame:Show()
	end
end

-- The open tab's show runs again when the data or the market changes, or the
-- player changes Daylight UI's look (colors drawn from it).
local function redraw()
	if frame and frame:IsShown() then selectTab(frame.selected or 1) end
end
ns.WhenData(redraw)
ns.UI.WhenRestyled(redraw)

ns.commands.window = {
	help = "window [tab] - open or close the window (just /azdg does too)",
	fn = function(rest) ns.ToggleWindow(rest ~= "" and rest or nil) end,
}

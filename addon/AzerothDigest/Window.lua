-- The Azeroth Digest window, /azdg: a tab for each part of the addon (the
-- Groups tab is GroupsTab.lua). It's built the first time it opens, so a
-- session that never opens it costs nothing.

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
	PanelTemplates_SetTab(frame, index)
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

local function build()
	frame = CreateFrame("Frame", "AzerothDigestFrame", UIParent, "ButtonFrameTemplate")
	ButtonFrameTemplate_HidePortrait(frame)
	frame:SetSize(WIDTH, HEIGHT)
	frame:SetPoint("CENTER")
	frame:SetTitle("Azeroth Digest")
	frame:SetToplevel(true)
	frame:SetClampedToScreen(true)
	frame:SetMovable(true)
	frame:EnableMouse(true)
	frame:RegisterForDrag("LeftButton")
	frame:SetScript("OnDragStart", frame.StartMoving)
	frame:SetScript("OnDragStop", frame.StopMovingOrSizing)
	-- Escape closes it, like the game's own windows.
	table.insert(UISpecialFrames, "AzerothDigestFrame")

	frame.Status = frame:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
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

-- The open tab's show runs again when the data or the market changes.
ns.WhenData(function()
	if frame and frame:IsShown() then selectTab(frame.selected or 1) end
end)

ns.commands.window = {
	help = "window [tab] - open or close the window (just /azdg does too)",
	fn = function(rest) ns.ToggleWindow(rest ~= "" and rest or nil) end,
}

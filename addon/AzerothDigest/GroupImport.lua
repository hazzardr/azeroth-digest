-- The Groups tab's paste box. Import takes a pasted list of items (item IDs,
-- TSM's "i:2589" list, item links, Wowhead links: ns.ParseItemList) into a
-- new or existing group. Export shows a group as TSM's list, selected to copy.
-- /azdg group import|export opens it too.

local _, ns = ...
local UI = ns.UI

local WIDTH, HEIGHT = 480, 400

local box   -- the frame, once built
local mode  -- "import" or "export"
local ids, skipped = {}, 0
local ready = false -- there's something Import can do

local function update()
	if mode ~= "import" then return end
	local text
	text, ready = ns.ImportPreview(box.Name:GetText() or "", ids, skipped)
	box.Preview:SetText(text)
	box.Import:SetEnabled(ready)
end

local function pasted(text)
	if mode ~= "import" then return end
	ids, skipped = ns.ParseItemList(text)
	update()
end

local function import()
	if not ready then return end
	local saved, n = ns.ImportGroup(box.Name:GetText() or "", ids)
	if not saved then return ns.Print(n) end
	ns.Print(string.format("imported %d new item%s into %s (%d in it)", n, n == 1 and "" or "s", saved,
		ns.GroupSize(saved)))
	box:Hide()
	if ns.SelectGroup then ns.SelectGroup(saved) end
end

local function build()
	local daylight = UI.daylight
	box = CreateFrame("Frame", "AzerothDigestGroupText", UIParent,
		not daylight and "BasicFrameTemplateWithInset" or nil)
	box:SetSize(WIDTH, HEIGHT)
	box:SetPoint("CENTER")
	box:SetFrameStrata("DIALOG")
	box:SetToplevel(true)
	box:SetClampedToScreen(true)
	box:EnableMouse(true)
	box:SetMovable(true)
	box:RegisterForDrag("LeftButton")
	box:SetScript("OnDragStart", box.StartMoving)
	box:SetScript("OnDragStop", box.StopMovingOrSizing)
	table.insert(UISpecialFrames, "AzerothDigestGroupText")

	local top
	if daylight then
		UI.Skin(box, { window = true })
		box.Title = UI.Text(box, "head", "title")
		box.Title:SetPoint("TOPLEFT", box, "TOPLEFT", 16, -14)
		UI.Close(box, function() box:Hide() end):SetPoint("TOPRIGHT", box, "TOPRIGHT", -10, -10)
		top = -46
	else
		box.Title = UI.Text(box, "body", "label")
		box.Title:SetPoint("TOP", box, "TOP", 0, -6)
		top = -34
	end

	box.Hint = UI.Text(box, "small", "off")
	box.Hint:SetPoint("TOPLEFT", box, "TOPLEFT", 16, top)
	box.Hint:SetPoint("TOPRIGHT", box, "TOPRIGHT", -16, top)
	box.Hint:SetJustifyH("LEFT")

	box.Area = UI.TextArea(box, WIDTH - 32, pasted)
	box.Area:SetPoint("TOPLEFT", box, "TOPLEFT", 16, top - 34)
	box.Area:SetPoint("BOTTOMRIGHT", box, "BOTTOMRIGHT", -16, 118)

	box.NameLabel = UI.Text(box, "body", "label")
	box.NameLabel:SetPoint("BOTTOMLEFT", box, "BOTTOMLEFT", 16, 90)
	box.NameLabel:SetText("Into group")
	box.Name = UI.Input(box, 220, "A new or existing group", update)
	box.Name:SetPoint("LEFT", box.NameLabel, "RIGHT", 10, 0)
	box.Name:HookScript("OnEnterPressed", import)

	box.Preview = UI.Text(box, "body", "value")
	box.Preview:SetPoint("TOPLEFT", box, "BOTTOMLEFT", 16, 78)
	box.Preview:SetPoint("TOPRIGHT", box, "BOTTOMRIGHT", -16, 78)
	box.Preview:SetJustifyH("LEFT")

	box.Close = UI.Button(box, CLOSE or "Close", 80, function() box:Hide() end)
	box.Close:SetPoint("BOTTOMRIGHT", box, "BOTTOMRIGHT", -16, 12)
	box.Import = UI.Button(box, "Import", 90, import)
	box.Import:SetPoint("RIGHT", box.Close, "LEFT", -6, 0)
	box:Hide()
end

-- Opens the box to import (into the group called name, if given) or to
-- export the group called name.
function ns.ShowGroupText(how, name)
	if not box then build() end
	mode = how
	local edit = box.Area.Edit
	local importing = how == "import"
	box.NameLabel:SetShown(importing)
	box.Name:SetShown(importing)
	box.Import:SetShown(importing)
	if importing then
		box.Title:SetText("Import items")
		box.Hint:SetText("Paste item IDs, TSM's list (i:2589,i:2592), item links or Wowhead item links, "
			.. "separated by commas, spaces or lines.")
		box.Name:SetText(name or "")
		ids, skipped = {}, 0
		edit:SetText("")
		box:Show()
		update()
		edit:SetFocus()
	else
		local text, saved = ns.ExportGroup(name)
		if not text then return ns.Print(saved) end
		box.Title:SetText("Export " .. saved)
		box.Hint:SetText("Press Ctrl+C to copy. TSM's import reads this list, and so does Import here.")
		box.Preview:SetText(string.format("%d item%s", ns.GroupSize(saved), ns.GroupSize(saved) == 1 and "" or "s"))
		edit:SetText(text)
		box:Show()
		edit:SetFocus()
		edit:HighlightText()
	end
end

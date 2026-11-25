-- The window's Groups tab: your groups on the left, the chosen one's items on
-- the right with their history. Drag an item from your bags onto the items,
-- or onto a group in the list, to add it; right-click an item to take it out.

local _, ns = ...
local AD = ns.AD

local ROW = ns.ROW
local LIST_WIDTH = 190

local panel           -- the tab's frame, once built
local selected        -- the chosen group's saved name, or nil
local groupBox, items, empty, dropZone, renameButton, deleteButton, exportButton, opDropdown

local function settings()
	AzerothDigestDB.groupsTab = AzerothDigestDB.groupsTab or {}
	return AzerothDigestDB.groupsTab
end

local function refreshItems()
	items:SetItems(selected and AD.GroupItems(selected) or {})
	if not selected then
		empty:SetText(#AD.GroupNames() == 0
			and "No groups yet. Make one with New, then drag items from your bags onto it, or Import a list."
			or "Pick a group on the left.")
	elseif #items:Shown() == 0 then
		empty:SetText("Nothing in " .. selected .. " yet. Drag items from your bags here.")
	else
		empty:SetText("")
	end
end

-- Groups -----------------------------------------------------------------------------

local function initGroupRow(row, name)
	if not row.Name then
		ns.UI.RowHighlight(row)
		row.Selected = ns.UI.Selected(row, { 0.25, 0.5, 1, 0.25 })
		row.Name = ns.UI.Text(row, "body", "value")
		row.Name:SetPoint("LEFT", 6, 0)
		row.Name:SetPoint("RIGHT", -34, 0)
		row.Name:SetJustifyH("LEFT")
		row.Name:SetWordWrap(false)
		row.Count = ns.UI.Text(row, "small", "off")
		row.Count:SetPoint("RIGHT", -6, 0)
		row:SetScript("OnClick", function(self)
			if GetCursorInfo() == "item" then return ns.DropOnGroup(self.name) end
			ns.SelectGroup(self.name)
		end)
		row:SetScript("OnReceiveDrag", function(self) ns.DropOnGroup(self.name) end)
	end
	row.name = name
	row.Name:SetText(name)
	row.Count:SetText(ns.GroupSize(name))
	row.Selected:SetShown(name == selected)
end

local function refreshGroups()
	local names = AD.GroupNames()
	if selected and not ns.FindGroup(selected) then selected = nil end
	if not selected and names[1] then selected = names[1] end
	settings().group = selected
	groupBox:SetDataProvider(CreateDataProvider(names), ScrollBoxConstants.RetainScrollPosition)
	renameButton:SetEnabled(selected ~= nil)
	deleteButton:SetEnabled(selected ~= nil)
	exportButton:SetEnabled(selected ~= nil)
	opDropdown:Refresh()
	opDropdown.frame:SetEnabled(selected ~= nil)
end

local function refresh()
	if not panel or not panel:IsVisible() then return end
	refreshGroups()
	refreshItems()
end

function ns.SelectGroup(name)
	selected = ns.FindGroup(name)
	refresh()
end

-- Adds the item on the cursor to a group, when there is one.
function ns.DropOnGroup(name)
	local kind, id = GetCursorInfo()
	if kind ~= "item" or not id or not name then return end
	ClearCursor()
	local n, saved = ns.ChangeGroupItems(name, { id }, false)
	if not n then return ns.Print(saved) end
	if n == 0 then ns.Print((ns.ItemName(id) or "That item") .. " is already in " .. saved) end
end

-- Makes the starter group picked from the menu under owner, or adds its
-- items to your group of that name.
function ns.ShowStarterMenu(owner)
	local choices = ns.StarterChoices()
	if #choices == 0 then
		return ns.Print("no starter groups in the data yet: sync it again (azeroth-digest addon sync)")
	end
	local items, byKey = {}, {}
	for i, g in ipairs(choices) do
		items[i] = { key = g.name, label = string.format("%s (%d)", g.name, #g.items) }
		byKey[g.name] = g
	end
	ns.UI.PopupMenu(owner, items, function(key)
		local g = byKey[key]
		local saved, n = ns.ImportGroup(g.name, g.items)
		if not saved then return ns.Print(n) end
		ns.Print(string.format("added %d item%s to %s (%d in it)", n, n == 1 and "" or "s", saved, ns.GroupSize(saved)))
		ns.SelectGroup(saved)
	end, 220)
end

-- Dialogs ----------------------------------------------------------------------------

-- Keeps a dialog open (returning true) when the name doesn't work, saying why.
local function named(fn)
	return function(dialog)
		local ok, why = fn(dialog:GetEditBox():GetText(), dialog.data)
		if not ok then
			ns.Print(why)
			return true
		end
		ns.SelectGroup(ok)
	end
end

local function nameDialog(text, fn)
	local accept = named(fn)
	return {
		text = text,
		button1 = ACCEPT or "Accept",
		button2 = CANCEL or "Cancel",
		hasEditBox = 1,
		maxLetters = 40,
		OnAccept = accept,
		EditBoxOnEnterPressed = function(editBox)
			local dialog = editBox:GetParent()
			if not accept(dialog) then dialog:Hide() end
		end,
		EditBoxOnEscapePressed = function(editBox) editBox:GetParent():Hide() end,
		OnShow = function(dialog, data)
			dialog:GetEditBox():SetText(data or "")
			dialog:GetEditBox():HighlightText()
			dialog:GetEditBox():SetFocus()
		end,
		timeout = 0,
		whileDead = 1,
		hideOnEscape = 1,
	}
end

local function dialogs()
	StaticPopupDialogs.AZDG_NEW_GROUP = nameDialog("Name the new group:", function(name) return ns.NewGroup(name) end)
	StaticPopupDialogs.AZDG_RENAME_GROUP = nameDialog("Rename %s to:", function(name, old)
		return ns.RenameGroup(old, name)
	end)
	StaticPopupDialogs.AZDG_DELETE_GROUP = {
		text = "Delete the group %s? Its items stay in your bags.",
		button1 = DELETE or "Delete",
		button2 = CANCEL or "Cancel",
		OnAccept = function(_, data) ns.DeleteGroup(data) end,
		timeout = 0,
		whileDead = 1,
		hideOnEscape = 1,
		showAlert = 1,
	}
end

-- Building -------------------------------------------------------------------------

local button = ns.UI.Button

local function build(p)
	panel = p
	dialogs()

	-- The group list, with two rows of buttons under it.
	local newButton = button(p, "New", 58, function() StaticPopup_Show("AZDG_NEW_GROUP") end)
	newButton:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 26)
	renameButton = button(p, "Rename", 64, function()
		if selected then StaticPopup_Show("AZDG_RENAME_GROUP", selected, nil, selected) end
	end)
	renameButton:SetPoint("LEFT", newButton, "RIGHT", 2, 0)
	deleteButton = button(p, "Delete", 60, function()
		if selected then StaticPopup_Show("AZDG_DELETE_GROUP", selected, nil, selected) end
	end)
	deleteButton:SetPoint("LEFT", renameButton, "RIGHT", 2, 0)
	local importButton = button(p, "Import", 60, function() ns.ShowGroupText("import") end)
	importButton:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 2)
	exportButton = button(p, "Export", 60, function()
		if selected then ns.ShowGroupText("export", selected) end
	end)
	exportButton:SetPoint("LEFT", importButton, "RIGHT", 2, 0)
	local starterButton
	starterButton = button(p, "Starter", 62, function() ns.ShowStarterMenu(starterButton) end)
	starterButton:SetPoint("LEFT", exportButton, "RIGHT", 2, 0)
	-- The chosen group's operation (Operations.lua), above the buttons.
	local opLabel = ns.UI.Text(p, "small", "label")
	opLabel:SetText("Operation")
	opLabel:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 4, 58)
	opDropdown = ns.UI.Dropdown(p, LIST_WIDTH - 70, {
		items = function()
			local out = {}
			for i, name in ipairs(ns.OperationNames()) do out[i] = { key = name, label = name } end
			return out
		end,
		current = function() return selected and ns.GroupOperation(selected) or ns.DEFAULT_OPERATION end,
		pick = function(key)
			if not selected then return end
			local ok, why = ns.SetGroupOperation(selected, key)
			if not ok then ns.Print(why) end
		end,
	})
	opDropdown.frame:SetPoint("BOTTOMRIGHT", p, "BOTTOMLEFT", LIST_WIDTH, 52)
	groupBox = ns.ScrollList(p, initGroupRow)
	groupBox:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -2)
	groupBox:SetPoint("BOTTOMRIGHT", p, "BOTTOMLEFT", LIST_WIDTH, 84)

	-- The chosen group's items.
	items = ns.CreateItemTable(p, {
		settings = "groupsTab", sort = "name",
		hint = "Right-click to take it out of the group",
		onClick = function(id, mouse)
			if mouse == "RightButton" then ns.ChangeGroupItems(selected, { id }, true) end
		end,
		onDrop = function() ns.DropOnGroup(selected) end,
	})
	items.frame:SetPoint("TOPLEFT", p, "TOPLEFT", LIST_WIDTH + 24, -2)
	items.frame:SetPoint("BOTTOMRIGHT", p, "BOTTOMRIGHT", 0, 2)
	local itemBox = items.box

	empty = ns.UI.Text(p, "body", "off")
	empty:SetPoint("TOPLEFT", itemBox, "TOPLEFT", 20, -40)
	empty:SetPoint("TOPRIGHT", itemBox, "TOPRIGHT", -20, -40)

	-- While an item is on the cursor, the items side takes it for the chosen
	-- group wherever it's dropped, rows or empty space alike.
	dropZone = CreateFrame("Button", nil, p)
	dropZone:SetAllPoints(itemBox)
	dropZone:SetFrameLevel(itemBox:GetFrameLevel() + 20)
	local glow = dropZone:CreateTexture(nil, "BACKGROUND")
	glow:SetAllPoints()
	ns.UI.Wash(glow, 0.12, { 0.25, 0.5, 1, 0.12 })
	dropZone.Text = ns.UI.Text(dropZone, "head", "label")
	dropZone.Text:SetPoint("CENTER")
	dropZone:SetScript("OnReceiveDrag", function() ns.DropOnGroup(selected) end)
	dropZone:SetScript("OnClick", function() ns.DropOnGroup(selected) end)
	dropZone:Hide()

	p:RegisterEvent("CURSOR_CHANGED")
	p:SetScript("OnEvent", function()
		local holding = GetCursorInfo() == "item" and selected ~= nil
		if holding then dropZone.Text:SetText("Drop to add to " .. selected) end
		dropZone:SetShown(holding)
	end)
	p:SetScript("OnHide", function() dropZone:Hide() end)

	selected = ns.FindGroup(settings().group)
end

ns.AddTab("Groups", { build = build, show = refresh })

-- Changes from /azdg group or a drop show right away.
ns.WhenGroupsChanged(function(what, name, old)
	if what == "rename" and selected == old then selected = name end
	refresh()
end)
ns.WhenOperationsChanged(function() refresh() end)


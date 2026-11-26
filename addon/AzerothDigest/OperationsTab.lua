-- The window's Operations tab: your operations (Operations.lua) on the left,
-- the chosen one's rules on the right to change, which groups use it, and a
-- few of their items priced by it. A group picks its operation on the Groups
-- tab.

local _, ns = ...
local AD = ns.AD
local UI = ns.UI

local LIST_WIDTH = 190
local LABEL_WIDTH = 170
local CONTROL_WIDTH = 140
local COLUMN_GAP = 20
local FIRST_COLUMN = 8 -- the rules in the left column (the floor's); the rest on the right
local LINE = 30
local SAMPLES = 6

local panel
local selected -- the chosen operation's saved name
local opBox, title, usedBy, problem, samples, renameButton, deleteButton
local controls = {} -- field key -> { field, box or dropdown }
local filling = false -- the boxes are being filled in, not typed in
local typing = false  -- a rule typed in is being saved: the boxes stay as typed

local function settings()
	AzerothDigestDB.operationsTab = AzerothDigestDB.operationsTab or {}
	return AzerothDigestDB.operationsTab
end

-- A few items the chosen operation prices, with their usual price, floor
-- and cap by its rules, from the groups using it (for Default, the groups
-- without an operation).
local function sampleText()
	local rules, name = ns.OperationRules(selected)
	local groups = ns.GroupsUsing(name)
	local lines, seen = {}, {}
	for _, group in ipairs(groups) do
		for _, id in ipairs(AD.GroupItems(group)) do
			if #lines >= SAMPLES then break end
			-- not one another of its groups' operation prices
			local b = not seen[id] and select(2, ns.OperationFor(id)) == name and ns.PriceBasics(id, rules, name)
			seen[id] = true
			if b then
				lines[#lines + 1] = string.format("%s: usual %s, floor %s, cap %s%s%s%s", ns.ItemName(id) or ("item " .. id),
					ns.FormatMoney(b.usual), ns.FormatMoney(b.floor), ns.FormatMoney(b.cap),
					b.cost and (", materials " .. ns.FormatMoney(b.cost)) or "",
					b.paid and (", you paid " .. ns.FormatMoney(b.paid)) or "",
					b.de and (", disenchant ~" .. ns.FormatMoney(b.de)) or "")
			end
		end
	end
	if #lines == 0 then
		return #groups == 0 and "No group uses it yet: pick it for a group on the Groups tab."
			or "None of its groups' items have history yet."
	end
	return "Priced by it:\n" .. table.concat(lines, "\n")
end

-- The right side again: the rules (unless one is being typed), who uses it,
-- the samples.
local function refreshDetail(keepBoxes)
	local rules, name = ns.OperationRules(selected)
	title:SetText(name)
	local groups = ns.GroupsUsing(name)
	if name == ns.DEFAULT_OPERATION then
		usedBy:SetText("For groups without an operation of their own"
			.. (#groups > 0 and (": " .. table.concat(groups, ", ")) or ""))
	else
		usedBy:SetText(#groups > 0 and ("Used by " .. table.concat(groups, ", ")) or "Used by no group yet")
	end
	if not keepBoxes then
		filling = true
		for key, c in pairs(controls) do
			if c.field.kind == "choice" then
				c.dropdown:Refresh()
			else
				local v = rules[key]
				c.box:SetText(c.field.kind == "money" and ns.PlainMoney(v) or tostring(v))
			end
		end
		filling = false
		problem:SetText("")
	end
	samples:SetText(sampleText())
end

local function initOpRow(row, name)
	if not row.Name then
		UI.RowHighlight(row)
		row.Selected = UI.Selected(row, { 0.25, 0.5, 1, 0.25 })
		row.Name = UI.Text(row, "body", "value")
		row.Name:SetPoint("LEFT", 6, 0)
		row.Name:SetPoint("RIGHT", -34, 0)
		row.Name:SetJustifyH("LEFT")
		row.Name:SetWordWrap(false)
		row.Count = UI.Text(row, "small", "off")
		row.Count:SetPoint("RIGHT", -6, 0)
		row:SetScript("OnClick", function(self) ns.SelectOperation(self.name) end)
	end
	row.name = name
	row.Name:SetText(name)
	row.Count:SetText(#ns.GroupsUsing(name))
	row.Selected:SetShown(name == selected)
end

local function refresh(keepBoxes)
	if not panel or not panel:IsVisible() then return end
	selected = ns.FindOperation(selected) or ns.DEFAULT_OPERATION
	settings().operation = selected
	opBox:SetDataProvider(CreateDataProvider(ns.OperationNames()), ScrollBoxConstants.RetainScrollPosition)
	local isDefault = selected == ns.DEFAULT_OPERATION
	renameButton:SetEnabled(not isDefault)
	deleteButton:SetEnabled(not isDefault)
	refreshDetail(keepBoxes)
end

function ns.SelectOperation(name)
	selected = ns.FindOperation(name) or ns.DEFAULT_OPERATION
	refresh()
end

-- A rule typed in: saved when it's a good value, else why not under the form.
local function typed(field, text)
	if filling then return end
	local value
	if field.kind == "money" then
		value = ns.ParseMoney(text)
	else
		value = tonumber((text or ""):match("^%s*(%d+)%s*%%?%s*$") or "")
	end
	if not value then
		problem:SetText(field.kind == "money" and (field.label .. ": type money like 1g 20s 5c")
			or (field.label .. ": type a whole number"))
		return
	end
	-- the same value (a box filled in, as the game may say a beat later): nothing to save
	if ns.OperationRules(selected)[field.key] == value then
		problem:SetText("")
		return
	end
	typing = true
	local ok, why = ns.SetOperationField(selected, field.key, value)
	typing = false
	problem:SetText(ok and "" or (why:gsub("^%l", string.upper) .. "."))
end

-- Dialogs ------------------------------------------------------------------------------

local function nameDialog(text, fn)
	local function accept(dialog)
		local ok, why = fn(dialog:GetEditBox():GetText(), dialog.data)
		if not ok then
			ns.Print(why)
			return true
		end
		ns.SelectOperation(ok)
	end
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
			dialog:GetEditBox():SetText(data and data.text or "")
			dialog:GetEditBox():HighlightText()
			dialog:GetEditBox():SetFocus()
		end,
		timeout = 0,
		whileDead = 1,
		hideOnEscape = 1,
	}
end

local function dialogs()
	StaticPopupDialogs.AZDG_NEW_OPERATION = nameDialog("Name the new operation (it starts with %s's rules):",
		function(name, data) return ns.NewOperation(name, data and data.from) end)
	StaticPopupDialogs.AZDG_RENAME_OPERATION = nameDialog("Rename %s to:", function(name, data)
		return ns.RenameOperation(data.from, name)
	end)
	StaticPopupDialogs.AZDG_DELETE_OPERATION = {
		text = "Delete the operation %s? Its groups go back to Default.",
		button1 = DELETE or "Delete",
		button2 = CANCEL or "Cancel",
		OnAccept = function(_, data) ns.DeleteOperation(data) end,
		timeout = 0,
		whileDead = 1,
		hideOnEscape = 1,
		showAlert = 1,
	}
end

-- Building -----------------------------------------------------------------------------

local function build(p)
	panel = p
	dialogs()

	local newButton = UI.Button(p, "New", 92, function()
		StaticPopup_Show("AZDG_NEW_OPERATION", selected, nil, { from = selected })
	end)
	newButton:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 26)
	renameButton = UI.Button(p, "Rename", 92, function()
		StaticPopup_Show("AZDG_RENAME_OPERATION", selected, nil, { from = selected, text = selected })
	end)
	renameButton:SetPoint("LEFT", newButton, "RIGHT", 2, 0)
	deleteButton = UI.Button(p, "Delete", 92, function()
		StaticPopup_Show("AZDG_DELETE_OPERATION", selected, nil, selected)
	end)
	deleteButton:SetPoint("BOTTOMLEFT", p, "BOTTOMLEFT", 2, 2)
	opBox = ns.ScrollList(p, initOpRow)
	opBox:SetPoint("TOPLEFT", p, "TOPLEFT", 2, -2)
	opBox:SetPoint("BOTTOMRIGHT", p, "BOTTOMLEFT", LIST_WIDTH, 54)

	local left = LIST_WIDTH + 30
	title = UI.Text(p, "head", "title")
	title:SetPoint("TOPLEFT", p, "TOPLEFT", left, -4)
	usedBy = UI.Text(p, "small", "off")
	usedBy:SetPoint("TOPLEFT", title, "BOTTOMLEFT", 0, -6)
	usedBy:SetPoint("RIGHT", p, "RIGHT", -10, 0)
	usedBy:SetJustifyH("LEFT")

	local top, bottom = -56, -56
	for i, field in ipairs(ns.OPERATION_FIELDS) do
		local column = i <= FIRST_COLUMN and 0 or 1
		local x = left + column * (LABEL_WIDTH + CONTROL_WIDTH + COLUMN_GAP)
		local y = top - ((column == 0 and i or i - FIRST_COLUMN) - 1) * LINE
		bottom = math.min(bottom, y - LINE)
		local label = UI.Text(p, "body", "label")
		label:SetPoint("TOPLEFT", p, "TOPLEFT", x, y - 4)
		label:SetWidth(LABEL_WIDTH - 8)
		label:SetJustifyH("LEFT")
		label:SetText(field.label)
		local c = { field = field }
		if field.kind == "choice" then
			local items = {}
			for i, choice in ipairs(field.choices) do items[i] = { key = choice.key, label = choice.label } end
			c.dropdown = UI.Dropdown(p, CONTROL_WIDTH, {
				items = function() return items end,
				current = function() return ns.OperationRules(selected)[field.key] end,
				pick = function(key)
					local ok, why = ns.SetOperationField(selected, field.key, key)
					if not ok then ns.Print(why) end
				end,
			})
			c.dropdown.frame:SetPoint("TOPLEFT", p, "TOPLEFT", x + LABEL_WIDTH, y)
		else
			c.box = UI.Input(p, CONTROL_WIDTH, field.kind == "money" and "1g 20s 5c" or "",
				function(text) typed(field, text) end)
			c.box:SetPoint("TOPLEFT", p, "TOPLEFT", x + LABEL_WIDTH, y)
		end
		controls[field.key] = c
	end
	local y = bottom

	problem = UI.Text(p, "small", "warn")
	problem:SetPoint("TOPLEFT", p, "TOPLEFT", left, y - 4)
	problem:SetPoint("RIGHT", p, "RIGHT", -10, 0)
	problem:SetJustifyH("LEFT")
	local note = UI.Text(p, "small", "off")
	note:SetPoint("TOPLEFT", problem, "BOTTOMLEFT", 0, -6)
	note:SetPoint("RIGHT", p, "RIGHT", -10, 0)
	note:SetJustifyH("LEFT")
	note:SetText("An item in several groups uses the first of them, by name, that has an operation other than"
		.. " Default. Daylight UI's Sell tab keeps its own undercut.")
	samples = UI.Text(p, "small", "value")
	samples:SetPoint("TOPLEFT", note, "BOTTOMLEFT", 0, -14)
	samples:SetPoint("RIGHT", p, "RIGHT", -10, 0)
	samples:SetJustifyH("LEFT")
	samples:SetJustifyV("TOP")

	selected = ns.FindOperation(settings().operation)
	-- a purchase moves what you paid (Ledger.lua loads after this file)
	ns.WhenLedgerChanged(function() refresh(true) end)
end

ns.AddTab("Operations", { build = build, show = function() refresh() end })

-- A change typed here leaves the boxes as they are; any other fills them in.
ns.WhenOperationsChanged(function(what, name, old)
	if what == "rename" and selected == old then selected = name end
	refresh(what == "edit" and typing)
end)
ns.WhenGroupsChanged(function() refresh(true) end)

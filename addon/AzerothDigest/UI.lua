-- The window's look: Daylight UI's when it's installed (its window shell,
-- fonts, colors and buttons, through DaylightUI.API; API.md's "Look like
-- Daylight UI"), else the game's own. The window and its tabs ask here for
-- "body text", "a button" or "the accent", never a template or a color of
-- their own, so one build makes either look.
--
-- Daylight UI's look follows the player's choices: when they change the
-- font, accent or window opacity (its StyleChanged event), what was made here
-- is repainted, and UI.WhenRestyled's listeners redraw the rest.

local _, ns = ...

local UI = {}
ns.UI = UI

local API = DaylightUI and DaylightUI.API
-- 1.1 has every call used here; checked one by one too, so a Daylight UI
-- without them (or a stand-in) leaves the game's look.
if not API or API.major ~= 1 or (API.minor or 0) < 1 then API = nil end
for _, call in ipairs({ "Skin", "Text", "Button", "Close", "Menu", "Colors", "Accent", "On" }) do
	if API and type(API[call]) ~= "function" then API = nil end
end

-- True when the window wears Daylight UI's look.
UI.daylight = API ~= nil

-- What was made here, for repainting: { fs, size, role }, { tex, alpha },
-- { frame, opts }; and the listeners.
local texts, washes, skins, restyled = {}, {}, {}, {}

-- Text roles: Daylight UI's text colors (API.Colors), and the game font of
-- the same use for each size without it. "accent" is the accent color.
local ROLES = { title = "TITLE", value = "VALUE", text = "TEXT", label = "LABEL", off = "OFF",
	good = "GOOD", warn = "WARN", bad = "BAD" }
local PLAIN_FONT = { label = "GameFontNormal", title = "GameFontNormal", accent = "GameFontNormal",
	off = "GameFontDisable" }
local PLAIN_SIZE = { tiny = "Small", small = "Small", body = "", head = "Large", title = "Huge" }
-- The game look's colors, where the code colors text itself.
local PLAIN_COLOR = { title = { 1, 0.82, 0 }, value = { 1, 1, 1 }, text = { 1, 1, 1 }, label = { 1, 0.82, 0 },
	off = { 0.6, 0.6, 0.6 }, good = { 0.3, 0.9, 0.3 }, warn = { 1, 0.6, 0.2 }, bad = { 0.95, 0.35, 0.3 },
	accent = { 1, 0.82, 0 } }

-- The accent, { r, g, b }: Daylight UI's, or plain (a blue) without it.
function UI.Accent(plain)
	if API then return { API.Accent() } end
	return plain or { 0.25, 0.5, 1 }
end

-- A role's color, { r, g, b }: Daylight UI's, or plain (the game look's own
-- for that role if not given).
function UI.Color(role, plain)
	if API then
		if role == "accent" then return UI.Accent() end
		local c = API.Colors()[ROLES[role]]
		if c then return c end
	end
	return plain or PLAIN_COLOR[role]
end

-- A heading's words: in capitals in Daylight UI's look, as its own headings
-- are.
function UI.Caps(text)
	if API and text then return text:upper() end
	return text
end

local function paintText(t)
	if t.role then
		local c = UI.Color(t.role)
		t.fs:SetTextColor(c[1], c[2], c[3])
	end
end

-- A font string in size ("tiny", "small", "body", "head", "title") and role
-- (a key of ROLES; nil when the code colors it).
function UI.Text(parent, size, role)
	if not API then
		local fs = parent:CreateFontString(nil, "OVERLAY")
		fs:SetFontObject(_G[(PLAIN_FONT[role] or "GameFontHighlight") .. PLAIN_SIZE[size]] or GameFontHighlight)
		return fs
	end
	local t = { fs = API.Text(parent, size), size = size, role = role }
	texts[#texts + 1] = t
	paintText(t)
	return t.fs
end

-- A button of width, its click calling onClick(button, mouse).
function UI.Button(parent, text, width, onClick)
	local b
	if API then
		b = API.Button(parent, text, 22)
		-- added to Daylight UI's own click (its sound), not in place of it
		b:HookScript("OnClick", onClick)
	else
		b = CreateFrame("Button", nil, parent, "UIPanelButtonTemplate")
		b:SetText(text)
		b:SetScript("OnClick", onClick)
	end
	b:SetSize(width, 22)
	return b
end

-- A sortable column's header: small label-colored text, value-colored under
-- the mouse.
function UI.HeaderButton(parent, text)
	local h = CreateFrame("Button", nil, parent)
	if API then
		local fs = UI.Text(h, "tiny", "label") -- the game look's size: the columns fit it
		h:SetFontString(fs)
		h:SetScript("OnEnter", function()
			local c = UI.Color("value")
			fs:SetTextColor(c[1], c[2], c[3])
		end)
		h:SetScript("OnLeave", function()
			local c = UI.Color("label")
			fs:SetTextColor(c[1], c[2], c[3])
		end)
	else
		h:SetNormalFontObject(GameFontNormalSmall)
		h:SetHighlightFontObject(GameFontHighlightSmall)
	end
	h:SetText(text)
	return h
end

-- Colors a texture as a wash of the accent at alpha, or plain ({ r, g, b, a })
-- without Daylight UI.
function UI.Wash(tex, alpha, plain)
	if not API then
		plain = plain or { 0.25, 0.5, 1, alpha }
		tex:SetColorTexture(plain[1], plain[2], plain[3], plain[4])
		return tex
	end
	local w = { tex = tex, alpha = alpha }
	washes[#washes + 1] = w
	local c = UI.Accent()
	tex:SetColorTexture(c[1], c[2], c[3], alpha)
	return tex
end

-- A list row's selection, to show with :SetShown: an accent wash, with an
-- accent bar down its left edge in Daylight UI's look (its picked rows), or
-- plain ({ r, g, b, a }) without it.
function UI.Selected(row, plain)
	local tex = row:CreateTexture(nil, "BACKGROUND")
	tex:SetAllPoints()
	UI.Wash(tex, 0.18, plain)
	if not API then return tex end
	local bar = row:CreateTexture(nil, "ARTWORK")
	bar:SetPoint("TOPLEFT")
	bar:SetPoint("BOTTOMLEFT")
	bar:SetWidth(2)
	UI.Wash(bar, 1)
	-- the bar shows and hides with the wash
	local setShown = tex.SetShown
	tex.SetShown = function(self, on)
		setShown(self, on)
		bar:SetShown(on)
	end
	return tex
end

-- A thin line under a heading or across the window, in the accent at alpha;
-- invisible without Daylight UI.
function UI.Rule(parent, alpha)
	local tex = parent:CreateTexture(nil, "ARTWORK")
	tex:SetHeight(1)
	UI.Wash(tex, alpha or 0.5, { 0, 0, 0, 0 })
	return tex
end

-- A tab along the window's title, Daylight UI's look only: its words, in the
-- accent and underlined while it's the open one (b:SetSelected).
function UI.Tab(parent, text, width, onClick)
	local b = CreateFrame("Button", nil, parent)
	b:SetSize(width, 24)
	local fs = UI.Text(b, "body", "text")
	b:SetFontString(fs)
	fs:ClearAllPoints()
	fs:SetPoint("CENTER")
	b:SetText(text)
	b.Text = fs
	b.Underline = UI.Rule(b, 1)
	b.Underline:SetHeight(2)
	b.Underline:SetPoint("BOTTOMLEFT", b, "BOTTOMLEFT", 8, 0)
	b.Underline:SetPoint("BOTTOMRIGHT", b, "BOTTOMRIGHT", -8, 0)
	local selected = false
	local function paint(hover)
		local c = UI.Color(selected and "accent" or hover and "value" or "text")
		fs:SetTextColor(c[1], c[2], c[3])
		b.Underline:SetShown(selected)
	end
	b.SetSelected = function(_, on)
		selected = on
		paint(false)
	end
	b:SetScript("OnEnter", function() paint(true) end)
	b:SetScript("OnLeave", function() paint(false) end)
	b:SetScript("OnClick", function()
		if SOUNDKIT and SOUNDKIT.IG_CHARACTER_INFO_TAB then PlaySound(SOUNDKIT.IG_CHARACTER_INFO_TAB) end
		onClick()
	end)
	paint(false)
	return b
end

-- A list row's highlight under the mouse.
function UI.RowHighlight(row)
	if API then
		local tex = row:CreateTexture(nil, "HIGHLIGHT")
		tex:SetAllPoints()
		UI.Wash(tex, 0.12)
	else
		row:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight", "ADD")
	end
end

-- A search box of width, hint greyed in it while it's empty, onChange(text)
-- on each change.
function UI.Search(parent, width, hint, onChange)
	local box
	if API and API.Input then
		box = API.Input(parent, { search = true, hint = hint, onChange = onChange })
	else
		box = CreateFrame("EditBox", nil, parent, "SearchBoxTemplate")
		box:SetAutoFocus(false)
		if box.Instructions then box.Instructions:SetText(hint) end
		-- after the template's own (its clear button and hint)
		box:HookScript("OnTextChanged", function(self) onChange(self:GetText() or "") end)
	end
	box:SetSize(width, 22)
	return box
end

-- A one-line text box of width, hint greyed in it while it's empty (Daylight
-- UI's only), onChange(text) on each change.
function UI.Input(parent, width, hint, onChange)
	local box
	if API and API.Input then
		box = API.Input(parent, { hint = hint, onChange = onChange })
	else
		box = CreateFrame("EditBox", nil, parent, "InputBoxTemplate")
		box:SetAutoFocus(false)
		box:HookScript("OnTextChanged", function(self) onChange(self:GetText() or "") end)
	end
	box:SetSize(width, 22)
	return box
end

-- A box of many lines to paste into or copy from, on a dark wash, scrolling
-- when they don't fit: holder.Edit is its edit box, onChange(text) on each
-- change. Position the holder and give it width; the lines wrap at width.
function UI.TextArea(parent, width, onChange)
	local holder = CreateFrame("Frame", nil, parent)
	holder:SetWidth(width)
	local bg = holder:CreateTexture(nil, "BACKGROUND")
	bg:SetAllPoints()
	bg:SetColorTexture(0, 0, 0, 0.35)
	local scroll = CreateFrame("ScrollFrame", nil, holder, "UIPanelScrollFrameTemplate")
	scroll:SetPoint("TOPLEFT", holder, "TOPLEFT", 6, -6)
	scroll:SetPoint("BOTTOMRIGHT", holder, "BOTTOMRIGHT", -26, 6)
	local edit = CreateFrame("EditBox", nil, scroll)
	edit:SetMultiLine(true)
	edit:SetAutoFocus(false)
	edit:SetWidth(width - 32)
	edit:SetFontObject(ChatFontNormal)
	if API then
		-- Daylight UI's body font
		local path, height, flags = API.Text(holder, "body"):GetFont()
		if path then edit:SetFont(path, height, flags or "") end
	end
	scroll:SetScrollChild(edit)
	edit:SetScript("OnEscapePressed", function(self) self:ClearFocus() end)
	edit:SetScript("OnTextChanged", function(self) onChange(self:GetText() or "") end)
	-- keeps the cursor in view as lines are typed or pasted
	if ScrollingEdit_OnCursorChanged and ScrollingEdit_OnUpdate then
		edit:SetScript("OnCursorChanged", ScrollingEdit_OnCursorChanged)
		edit:SetScript("OnUpdate", function(self, elapsed) ScrollingEdit_OnUpdate(self, elapsed, scroll) end)
	end
	-- a click anywhere in the box types in it
	holder:EnableMouse(true)
	holder:SetScript("OnMouseDown", function() edit:SetFocus() end)
	holder.Edit = edit
	return holder
end

-- A dropdown: spec.items() the { key, label } choices in order, spec.current()
-- the chosen key, spec.pick(key) on a choice. :Refresh() shows a change made
-- elsewhere.
function UI.Dropdown(parent, width, spec)
	local d = {}
	if API then
		local b, label
		b = UI.Button(parent, "", width, function()
			local keys, values = {}, {}
			for i, item in ipairs(spec.items()) do
				keys[i], values[item.key] = item.key, item.label
			end
			API.Menu(b, keys, values, spec.current(), function(key)
				spec.pick(key)
				d:Refresh()
			end, width)
		end)
		-- In game, SetText on Daylight UI's button after it's made doesn't show, so the choice is a label of
		-- ours on it, with a down arrow.
		label = UI.Text(b, "body", "value")
		label:SetPoint("LEFT", b, "LEFT", 10, 0)
		label:SetPoint("RIGHT", b, "RIGHT", -24, 0)
		label:SetJustifyH("LEFT")
		label:SetWordWrap(false)
		local arrow = b:CreateTexture(nil, "OVERLAY")
		arrow:SetAtlas("auctionhouse-ui-sortarrow", true)
		arrow:SetPoint("RIGHT", b, "RIGHT", -10, 0)
		d.frame, d.label = b, label
		function d.Refresh()
			for _, item in ipairs(spec.items()) do
				if item.key == spec.current() then label:SetText(item.label) end
			end
		end
	else
		local dd = CreateFrame("DropdownButton", nil, parent, "WowStyle1DropdownTemplate")
		dd:SetWidth(width)
		dd:SetupMenu(function(_, root)
			for _, item in ipairs(spec.items()) do
				root:CreateRadio(item.label, function() return spec.current() == item.key end,
					function() spec.pick(item.key) end)
			end
		end)
		d.frame = dd
		function d.Refresh() dd:GenerateMenu() end
	end
	d:Refresh()
	return d
end

-- A menu of choices under owner: items the { key, label } in order,
-- onPick(key) on a choice. Daylight UI's menu, or the game's.
function UI.PopupMenu(owner, items, onPick, width)
	if API then
		local keys, values = {}, {}
		for i, item in ipairs(items) do
			keys[i], values[item.key] = item.key, item.label
		end
		return API.Menu(owner, keys, values, nil, onPick, width)
	end
	MenuUtil.CreateContextMenu(owner, function(_, root)
		for _, item in ipairs(items) do
			root:CreateButton(item.label, function() onPick(item.key) end)
		end
	end)
end

-- Daylight UI's window shell on frame (opts as API.Skin's); nothing without it.
function UI.Skin(frame, opts)
	if not API then return end
	skins[#skins + 1] = { frame = frame, opts = opts }
	API.Skin(frame, opts)
end

-- Daylight UI's close X on parent, or nil without it.
function UI.Close(parent, onClick)
	if API then return API.Close(parent, onClick) end
end

-- fn() runs after a repaint, for what's drawn from the look's colors (the
-- chart, colored cells).
function UI.WhenRestyled(fn) restyled[#restyled + 1] = fn end

if API then
	local probes
	API.On("StyleChanged", function()
		-- Text in the player's new font: a fresh API.Text of each size has it.
		probes = probes or CreateFrame("Frame")
		probes:Hide()
		local fresh = {}
		for _, t in ipairs(texts) do
			local p = fresh[t.size] or API.Text(probes, t.size)
			fresh[t.size] = p
			local path, height, flags = p:GetFont()
			if path then t.fs:SetFont(path, height, flags or "") end
			t.fs:SetShadowOffset(p:GetShadowOffset())
			t.fs:SetShadowColor(p:GetShadowColor())
			paintText(t)
		end
		local c = UI.Accent()
		for _, w in ipairs(washes) do w.tex:SetColorTexture(c[1], c[2], c[3], w.alpha) end
		for _, s in ipairs(skins) do API.Skin(s.frame, s.opts) end
		for _, fn in ipairs(restyled) do fn() end
	end, "AzerothDigest")
end

# The addon and its data folder, copied into the game. Run from addon/.
ADDONS := AzerothDigest AzerothDigest_Data

.PHONY: dev test

## dev: replace the addon in $$WOW_ADDONS_F (your WoW: Forever Interface/AddOns folder) with a fresh copy.
## The data folder's Data.lua is the sync's: it's only copied (as the empty placeholder) when there's none.
dev:
	@if [ -z "$$WOW_ADDONS_F" ]; then echo "WOW_ADDONS_F is not set (point it at your WoW: Forever Interface/AddOns folder)"; exit 1; fi
	@if [ ! -d "$$WOW_ADDONS_F" ]; then echo "WOW_ADDONS_F is not a directory: $$WOW_ADDONS_F"; exit 1; fi
	@rm -rf "$$WOW_ADDONS_F/AzerothDigest"
	@cp -R AzerothDigest "$$WOW_ADDONS_F/AzerothDigest"
	@mkdir -p "$$WOW_ADDONS_F/AzerothDigest_Data"
	@cp AzerothDigest_Data/AzerothDigest_Data.toc "$$WOW_ADDONS_F/AzerothDigest_Data/"
	@if [ ! -f "$$WOW_ADDONS_F/AzerothDigest_Data/Data.lua" ]; then cp AzerothDigest_Data/Data.lua "$$WOW_ADDONS_F/AzerothDigest_Data/"; fi
	@find "$$WOW_ADDONS_F/AzerothDigest" "$$WOW_ADDONS_F/AzerothDigest_Data" -name .DS_Store -delete
	@echo "Copied $(ADDONS) to $$WOW_ADDONS_F - /reload in game to pick up changes"

## test: syntax-check every file and run the offline tests (needs lua and luac).
test:
	@luac -p AzerothDigest/*.lua AzerothDigest_Data/*.lua tests/*.lua
	@lua tests/test_addon.lua

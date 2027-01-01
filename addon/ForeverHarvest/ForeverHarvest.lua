-- Records what vendors sell and what profession trainers teach, whenever their
-- window opens, and adds up what the character loots. /harvest counts them. The
-- game saves ForeverHarvestDB on /reload or logout: see addon/README.md for
-- where, and internal/harvest for what reads it.

local version, number = GetBuildInfo()
local build = version .. "." .. number

-- One of the saved lists: "vendors", "trainers" or "loot".
local function saved(name)
	ForeverHarvestDB = ForeverHarvestDB or {}
	ForeverHarvestDB[name] = ForeverHarvestDB[name] or {}
	return ForeverHarvestDB[name]
end

-- The number of the vendor or trainer whose window is open.
local function npcID()
	-- "Creature-0-<server>-<instance>-<zone>-<npc>-<spawn>"
	local kind, _, _, _, _, id = strsplit("-", UnitGUID("npc") or "")
	if kind == "Creature" then
		return tonumber(id)
	end
end

-- Keeps the newest rows for this vendor or trainer.
local function save(list, rows)
	local id = npcID()
	if not id then
		return
	end
	saved(list)[id] = {
		name = UnitName("npc"),
		map = C_Map.GetBestMapForUnit("player"),
		zone = GetRealZoneText(),
		build = build,
		side = UnitFactionGroup("player"),
		-- 4 is neutral, 8 exalted: vendors charge less from 5 up.
		reaction = UnitReaction("npc", "player"),
		rows = rows,
	}
end

local function vendor()
	local rows = {}
	for i = 1, GetMerchantNumItems() do
		local id, info = GetMerchantItemID(i), C_MerchantFrame.GetItemInfo(i)
		if id and info then
			rows[#rows + 1] = {
				id = id,
				price = info.price,
				count = info.stackCount,
				stock = info.numAvailable, -- -1 when it never runs out
				extra = info.hasExtendedCost or nil, -- costs more than money
			}
		end
	end
	save("vendors", rows)
end

local function trainer()
	if not IsTradeskillTrainer() then
		return
	end
	local rows = {}
	for i = 1, GetNumTrainerServices() do
		local name, kind, _, level = GetTrainerServiceInfo(i)
		if name and kind ~= "header" then
			local skill, rank = GetTrainerServiceSkillReq(i)
			local tip = C_TooltipInfo.GetTrainerService(i)
			rows[#rows + 1] = {
				name = name,
				spell = tip and tip.id,
				skill = skill,
				rank = rank,
				cost = (GetTrainerServiceCost(i)),
				level = level,
			}
		end
	end
	save("trainers", rows)
end

-- A trainer lists only what its filters allow, so turn them all on. Each change
-- sends TRAINER_UPDATE, which records the longer list.
local function showAll()
	if not IsTradeskillTrainer() then
		return
	end
	for _, filter in ipairs({ "available", "unavailable", "used" }) do
		SetTrainerServiceTypeFilter(filter, true)
	end
	trainer()
end

-- Loot: corpses, skinning, nodes, chests, containers, disenchanting and fishing,
-- added up.

-- The spells that loot a corpse a second way, or an item that isn't a container,
-- so it counts as another source. Each has the kind of thing it loots.
local gather = {}
for kind, spells in pairs({
	Creature = {
		8613, 8617, 8618, 10768, -- Skinning
		2575, 2576, 3564, 10248, -- Mining
		2366, 2368, 3570, 11993, -- Herbalism
		921, -- Pick Pocket
	},
	Item = { 13262 }, -- Disenchant
}) do
	for _, spell in ipairs(spells) do
		gather[spell] = kind
	end
end

local cast, castAt -- the last of those spells to finish, and when
local looting -- LOOT_READY can come twice for one window
local counted = {} -- what was counted since login: a corpse can be opened again

local function spellDone(unit, _, spell)
	-- In some fights the game hides the spell.
	if unit == "player" and not issecretvalue(spell) and gather[spell] then
		cast, castAt = spell, GetTime()
	end
end

-- Names where loot came from the way EG Link does, such as "npc:3099|spell:8613".
local function sourceKey(guid)
	if IsFishingLoot() then
		return "fishing:" .. (C_Map.GetBestMapForUnit("player") or 0)
	end
	local kind, _, _, _, _, id = strsplit("-", guid)
	local spell = cast and gather[cast] == kind and GetTime() - castAt < 2 and "|spell:" .. cast or ""
	if kind == "Item" then
		-- A container, or with the spell an item being disenchanted. The item is
		-- still in the bags while its loot is open.
		local item = C_Item.GetItemIDByGUID(guid)
		return item and "item:" .. item .. spell
	end
	local key = kind == "Creature" and "npc:" .. id .. spell or kind == "GameObject" and "object:" .. id
	-- In a group the character sees only its share of a corpse or chest.
	return key and IsInGroup() and key .. "|group" or key
end

-- The item in a loot slot. Not a quest item, which only drops on its quest.
local function slotItem(slot)
	local link = GetLootSlotLink(slot)
	local quest = select(7, GetLootSlotInfo(slot))
	return link and not quest and tonumber(link:match("item:(%d+)"))
end

-- What the loot window holds, for each thing it came from: one window can hold
-- several corpses.
local function window()
	local found = {}
	for slot = 1, GetNumLootItems() do
		local kind = GetLootSlotType(slot)
		local sources = { GetLootSourceInfo(slot) } -- pairs: where from, how many
		for i = 1, #sources, 2 do
			local guid, n = sources[i], sources[i + 1]
			-- In dungeons the game hides both.
			if not issecretvalue(guid) and not issecretvalue(n) then
				local got = found[guid] or { coins = 0, items = {} }
				found[guid] = got
				local item = kind == Enum.LootSlotType.Item and slotItem(slot)
				if kind == Enum.LootSlotType.Money then
					got.coins = got.coins + n
				elseif item then
					got.items[item] = (got.items[item] or 0) + n
				end
			end
		end
	end
	return found
end

-- A corpse's name, from the tooltip the game would show for it.
local function corpseName(guid)
	local tip = C_TooltipInfo.GetHyperlink("unit:" .. guid)
	return tip and tip.lines[1] and tip.lines[1].leftText
end

-- Where the character stands, as "map:x:y" with x and y in hundredths of the
-- map, or nil where the game gives no position, such as in a dungeon.
local function spot()
	local map = C_Map.GetBestMapForUnit("player")
	local position = map and C_Map.GetPlayerMapPosition(map, "player")
	if position then
		local x, y = position:GetXY()
		return ("%d:%d:%d"):format(map, math.floor(x * 100), math.floor(y * 100))
	end
end

local function count(key, guid, got)
	local sources = saved("loot")
	local source = sources[key] or { opened = 0, coins = 0, items = {} }
	sources[key] = source
	source.opened = source.opened + 1
	source.coins = source.coins + got.coins
	for item, n in pairs(got.items) do
		local had = source.items[item] or { seen = 0, units = 0 }
		source.items[item] = had
		had.seen, had.units = had.seen + 1, had.units + n
	end
	source.name = key:find("^npc:") and corpseName(guid) or source.name
	-- Looting happens next to the corpse or node. A container opens anywhere.
	local here = not key:find("^item:") and spot()
	if here then
		source.spots = source.spots or {}
		source.spots[here] = (source.spots[here] or 0) + 1
	end
	source.map, source.zone, source.build = C_Map.GetBestMapForUnit("player"), GetRealZoneText(), build
end

local function loot()
	if looting then
		return
	end
	looting = true
	for guid, got in pairs(window()) do
		local key = sourceKey(guid)
		-- Every catch counts: we don't know that each has its own bobber.
		if key and (IsFishingLoot() or not counted[key .. guid]) then
			counted[key .. guid] = true
			count(key, guid, got)
		end
	end
end

local on = {
	MERCHANT_SHOW = vendor,
	MERCHANT_UPDATE = vendor, -- prices can arrive after the window opens
	TRAINER_SHOW = showAll,
	TRAINER_UPDATE = trainer,
	UNIT_SPELLCAST_SUCCEEDED = spellDone,
	LOOT_READY = loot,
	LOOT_CLOSED = function()
		-- The spell was for this window only, not for a clam opened right after.
		looting, cast = false, nil
	end,
}

local frame = CreateFrame("Frame")
for event in pairs(on) do
	frame:RegisterEvent(event)
end
frame:SetScript("OnEvent", function(_, event, ...)
	on[event](...)
end)

-- /harvest says how much is recorded, to check that it works.
local function size(list)
	local n = 0
	for _ in pairs(list) do
		n = n + 1
	end
	return n
end

SLASH_FOREVERHARVEST1 = "/harvest"
SlashCmdList.FOREVERHARVEST = function()
	print(
		("Forever Harvest: %d vendors, %d trainers, %d kinds of loot"):format(
			size(saved("vendors")),
			size(saved("trainers")),
			size(saved("loot"))
		)
	)
end

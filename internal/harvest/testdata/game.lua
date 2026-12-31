-- A stand-in for the game, for harvest_test.go: only what the addon calls.
-- The test sets `at` to the vendor or trainer whose window is open.

local npcs = {
	sumi = {
		guid = "Creature-0-4444-1-55-3356-00001A2B3C",
		name = "Sumi",
		items = {
			{ id = 2880, price = 100, stackCount = 1, numAvailable = -1, hasExtendedCost = false },
			{ id = 3857, price = 500, stackCount = 1, numAvailable = -1, hasExtendedCost = false },
			{ id = 5956, price = 18, stackCount = 1, numAvailable = 2, hasExtendedCost = true },
			{ price = 1 }, -- not loaded yet: no item number
		},
	},
	saru = {
		guid = "Creature-0-4444-1-55-3355-00001A2B3D",
		name = "Saru Steelfury",
		trade = true,
		services = {
			{ "Blacksmithing", "header" },
			{ "Rough Sharpening Stone", "used", nil, 0, spell = 2660, skill = "Blacksmithing", rank = 1, cost = 10 },
			{ "Coarse Sharpening Stone", "available", nil, 0, spell = 2665, skill = "Blacksmithing", rank = 65, cost = 100 },
			{ "Golden Scale Coif", "unavailable", nil, 0, spell = 3503, skill = "Blacksmithing", rank = 190, cost = 5000 },
		},
	},
	-- A class trainer, which the addon leaves out.
	sian = { guid = "Creature-0-4444-1-55-3344-00001A2B3E", name = "Sian'tsu", services = { { "Frost Shock", "available" } } },
	-- A summoned pet is not a vendor we can number.
	pet = { guid = "Pet-0-4444-1-55-416-0100000000", name = "Imp", items = {} },
}

local script
local filters = {} -- the trainer window starts with none on
printed = {}

function fire(event, ...) script(nil, event, ...) end

function CreateFrame()
	return {
		RegisterEvent = function() end,
		SetScript = function(_, _, f) script = f end,
	}
end

function print(text) printed[#printed + 1] = text end
SlashCmdList = {}

function strsplit(sep, text)
	local parts = {}
	for part in (text .. sep):gmatch("(.-)%" .. sep) do
		parts[#parts + 1] = part
	end
	return unpack(parts)
end

function GetBuildInfo() return "1.60.1", "71619", "Dec 22 2026", 16001 end
function UnitGUID() return npcs[at].guid end
function UnitName() return npcs[at].name end
function UnitReaction() return 5 end
function UnitFactionGroup() return "Horde", "Horde" end
function GetRealZoneText() return "Orgrimmar" end
-- `position` is where the character stands on the map, or nil in a dungeon.
position = { 0.4231, 0.3178 }
C_Map = {
	GetBestMapForUnit = function() return 1454 end,
	GetPlayerMapPosition = function()
		return position and { GetXY = function() return position[1], position[2] end }
	end,
}

function GetMerchantNumItems() return #npcs[at].items end
function GetMerchantItemID(i) return npcs[at].items[i].id end
C_MerchantFrame = { GetItemInfo = function(i) return npcs[at].items[i] end }

function IsTradeskillTrainer() return npcs[at].trade end

-- Like the game, list only the rows whose filter is on. Headers always show.
local function listed()
	local rows = {}
	for _, row in ipairs(npcs[at].services) do
		if row[2] == "header" or filters[row[2]] then
			rows[#rows + 1] = row
		end
	end
	return rows
end

function SetTrainerServiceTypeFilter(filter, on)
	filters[filter] = on
	fire("TRAINER_UPDATE")
end
function GetNumTrainerServices() return #listed() end
function GetTrainerServiceInfo(i) return unpack(listed()[i], 1, 4) end
function GetTrainerServiceSkillReq(i) return listed()[i].skill, listed()[i].rank, true end
function GetTrainerServiceCost(i) return listed()[i].cost, true end
C_TooltipInfo = { GetTrainerService = function(i) return { type = 1, id = listed()[i].spell } end }

-- Loot. The test sets `now`, `fishing` and `group`, and calls loot() with what
-- the window holds.

SECRET = {} -- stands for a value the game hides
now, fishing, group = 100, false, false
local slots = {}
local names = { ["Creature-0-4444-1-55-3099-000001"] = "Dire Mottled Boar" }
local itemIDs = { ["Item-4444-0-4000000012345678"] = 5523, ["Item-4444-0-4000000012345679"] = 2140, ["Item-4444-0-4000000012345680"] = 5523, ["Item-4444-0-4000000012345681"] = 5523 }

-- A slot with an item, then pairs of where it came from and how many.
function item(id, ...)
	return { kind = 1, link = "|cffffffff|Hitem:" .. id .. "::::::::20:::::|h[Something]|h|r", sources = { ... } }
end
function questItem(id, ...)
	local slot = item(id, ...)
	slot.quest = true
	return slot
end
function coins(...) return { kind = 2, sources = { ... } } end

-- Opens a loot window the way the game does, with LOOT_READY twice.
function loot(...)
	slots = { ... }
	fire("LOOT_READY", true)
	fire("LOOT_READY", true)
	fire("LOOT_CLOSED")
end

Enum = { LootSlotType = { None = 0, Item = 1, Money = 2, Currency = 3 } }
function issecretvalue(value) return value == SECRET end
function GetTime() return now end
function IsFishingLoot() return fishing end
function IsInGroup() return group end
function GetNumLootItems() return #slots end
function GetLootSlotType(slot) return slots[slot].kind end
function GetLootSlotLink(slot) return slots[slot].link end
function GetLootSlotInfo(slot) return 134400, "Something", 1, nil, 1, false, slots[slot].quest end
function GetLootSourceInfo(slot) return unpack(slots[slot].sources) end
C_Item = { GetItemIDByGUID = function(guid) return itemIDs[guid] end }
C_TooltipInfo.GetHyperlink = function(link)
	local name = names[link:match("^unit:(.+)")]
	return name and { lines = { { leftText = name } } }
end

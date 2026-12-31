-- Records what vendors sell and what profession trainers teach, whenever their
-- window opens. /harvest counts them. The game saves ForeverHarvestDB on /reload
-- or logout: see addon/README.md for where, and internal/harvest for what reads it.

local version, number = GetBuildInfo()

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
	ForeverHarvestDB = ForeverHarvestDB or {}
	ForeverHarvestDB[list] = ForeverHarvestDB[list] or {}
	ForeverHarvestDB[list][id] = {
		name = UnitName("npc"),
		map = C_Map.GetBestMapForUnit("player"),
		zone = GetRealZoneText(),
		build = version .. "." .. number,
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

local on = {
	MERCHANT_SHOW = vendor,
	MERCHANT_UPDATE = vendor, -- prices can arrive after the window opens
	TRAINER_SHOW = showAll,
	TRAINER_UPDATE = trainer,
}

local frame = CreateFrame("Frame")
for event in pairs(on) do
	frame:RegisterEvent(event)
end
frame:SetScript("OnEvent", function(_, event)
	on[event]()
end)

-- /harvest says how much is recorded, to check that it works.
local function count(list)
	local n = 0
	for _ in pairs(list or {}) do
		n = n + 1
	end
	return n
end

SLASH_FOREVERHARVEST1 = "/harvest"
SlashCmdList.FOREVERHARVEST = function()
	local db = ForeverHarvestDB or {}
	print(("Forever Harvest: %d vendors, %d trainers"):format(count(db.vendors), count(db.trainers)))
end

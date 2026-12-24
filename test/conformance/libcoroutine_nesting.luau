-- coroutines may start each other, up to a depth of around 200
local function resume(n: number): number
	if n == 0 then return 0 end
	local _, v = coroutine.resume(coroutine.create(resume), n - 1)
	return v + 1
end

local function wrap(n: number): number
	if n == 0 then return 0 end
	return coroutine.wrap(wrap)(n - 1) + 1
end

print(resume(180), wrap(180))

local calls = require "./dir4/calls"

-- a function yields the coroutine that calls it, not the one that made it
local function yielder(n) return coroutine.yield(n) end
local c = coroutine.wrap(function()
	for i = 1, 3 do
		print("resumed with", yielder(i), calls.yield(-i))
	end
	return "finished"
end)
print(c())
for i = 1, 6 do
	print(c(i))
end

local current
local thread = coroutine.create(function()
	local function get() return coroutine.running() end
	current = get()
end)
coroutine.resume(thread)
print(current == thread)

-- require works in a coroutine, and is relative to the file that calls it
print(calls.require().value)
print(coroutine.wrap(calls.require)().value)
print(calls.call(function() return require("./dir4/value").value end))
print(coroutine.wrap(function() return require("./dir4/value").value end)())

-- many calls deep
local function depth(n)
	if n == 0 then return 0 end
	return 1 + depth(n - 1)
end
print(depth(19000), coroutine.wrap(depth)(19000))

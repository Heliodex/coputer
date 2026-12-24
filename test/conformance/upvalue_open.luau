-- closing a loop's variables leaves the outer ones open
local x = 0
local function add() x += 1 end

for i = 1, 3 do
	local y = i
	local function next()
		y += 1
		return y
	end
	print(next(), next())
	add()
end

x += 10
add()
print(x)

-- open upvalues follow the registers when the stack is expanded
local many = {}
for i = 1, 300 do
	many[i] = i
end

local function get() return x end
print(#{ table.unpack(many) })
x = 7
print(get())
add()
print(x)

local function varargs(...)
	local a, b = 1, 2
	local function geta() return a end
	local function setb(v) b = v end
	local packed = { ... }
	a = 5
	setb(6)
	print(geta(), b, #packed)
end
varargs(table.unpack(many))

-- a coroutine keeps its arguments while its creator reuses the registers
local c = coroutine.wrap(function(...)
	coroutine.yield()
	print(...)
end)
c(1, 2, 3)
print("a", "b", "c", "d")
c()

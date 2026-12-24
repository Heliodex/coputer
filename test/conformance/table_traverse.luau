-- existing fields may be cleared or assigned during a traversal
local function hash() return { a = 1, b = 2, c = 3, d = 4 } end

local function array()
	local t = {}
	for i = 1, 20 do
		t[i] = i
	end
	return t
end

for _, make in { hash, array } do
	local n = 0
	local t = make()
	for k in pairs(t) do
		t[k] = nil
		n += 1
	end
	print(n, next(t), #t)

	n = 0
	t = make()
	for k in t do
		t[k] = nil
		n += 1
	end
	print(n, next(t), #t)

	local sum = 0
	t = make()
	for k, v in t do
		t[k] = v + 1
	end
	for _, v in t do
		sum += v
	end
	print(sum)
end

-- clearing an element does not lose those after it
local t = { 1, 2, 3, 4 }
t[2] = nil
print(#t, t[1], t[2], t[3], t[4])
t[2] = 5
print(#t, t[1], t[2], t[3], t[4])
t[4] = nil
print(#t)

local first = { 1, 2, 3 }
first[1] = nil
print(#first)

-- assigning nil past the end does not lengthen the table
local short = { 1 }
short[2] = nil
print(#short)

local empty = {}
empty[1] = nil
print(#empty)

print(#{ 1, nil }, #{ 1, nil, 3 }, #{ nil, nil, 3 }, #{ nil })

local long = { 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, nil, 17, 18 }
print(#long, long[15], long[16], long[17], long[18])

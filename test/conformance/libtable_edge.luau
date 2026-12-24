local function show(t) print(#t, t[1], t[2], t[3], t[4], t[5]) end

-- moving within a table, in both directions
show(table.move({ 1, 2, 3 }, 1, 3, 2))
show(table.move({ 1, 2, 3 }, 1, 3, 3))
show(table.move({ 1, 2, 3 }, 2, 3, 1))
show(table.move({ 1, 2, 3 }, 3, 1, 2))
show(table.move({ 1, 2, 3 }, 1, 3, 1.9, nil))
show(table.move({ 1, 2, 3 }, 1, 3, 2, { 5 }))

-- inserting and removing
for _, pos in { 1, 2, 3, 4, 1.9 } do
	local t = { 1, 2, 3 }
	table.insert(t, pos, 0)
	show(t)
end

local n = { 1, 2, 3 }
table.insert(n, nil)
show(n)
table.insert(n, 1, nil)
print(n[1], n[2], n[4])

for _, pos in { 1, 2, 3, 1.9, 0, 4, -1, 1e300, 0 / 0 } do
	local t = { 1, 2, 3 }
	print(table.remove(t, pos))
	show(t)
end

print(table.remove {})
print(table.remove(table.freeze {}))
print(table.remove({ [0] = 5 }))
print(table.remove({ 1, 2 }, nil))

-- unpacking outside of the table
print(table.unpack({ 1, 2, 3 }, 0))
print(table.unpack({ 1, 2, 3 }, -1, 2))
print(table.unpack({ 1, 2, 3 }, -2, -1))
print(table.unpack({ 1, 2, 3 }, nil, 2))
print(table.unpack({ 1, 2, 3 }, 1, nil))
print(table.unpack({ 1, 2, 3 }, 1, 1e300))

-- finding stops at the first nil
print(table.find({ 1, nil, 3 }, 3))
print(table.find({ 1, 2, 3 }, 2, nil))
print(table.find({ [5] = 1 }, 1, 5))
print(table.find({ 0 / 0 }, 0 / 0))

print(table.concat({ "a", "b" }, nil))
print(table.concat({ "a", "b" }, ",", 1.5, nil))
print(table.concat({ "a", "b" }, ",", 1, 2 ^ 31))

local p = table.pack(1, nil, 3, nil)
print(#p, p.n, p[3])

-- anything but false and nil means that the first value is less
local s = { 3, 1, 2 }
table.sort(s, function(a, b) return if a < b then 1 else nil end)
show(s)
table.sort(s, nil)
show(s)

local nils = { 3, nil, 1 }
table.sort(nils, function(a, b) return (a or 9) < (b or 9) end)
show(nils)

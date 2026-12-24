-- shift amounts that do not fit in an integer
for _, n in { 32, -32, 2 ^ 31, -2 ^ 31, 2 ^ 32 + 1, 1e300, -1e300, math.huge, 0 / 0 } do
	print(bit32.lshift(5, n), bit32.rshift(5, n), bit32.arshift(2 ^ 31, n))
	print(bit32.lrotate(5, n), bit32.rrotate(5, n))
end

for _, n in { -1.5, 1.5, 2 ^ 32 + 5, -2 ^ 40 - 1, 2 ^ 63, 1e300, math.huge, 0 / 0 } do
	print(bit32.band(n), bit32.bnot(n))
end

-- only one value is returned
print(bit32.extract(42, 1, 3))
print(bit32.extract(42, 1, nil))
print(bit32.replace(42, 1, 3))
print(string.char(bit32.extract(0x4142, 8, 8), bit32.extract(0x4142, 0, 8)))

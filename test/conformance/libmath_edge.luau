for _, n in { 0, -0, 0.5, -0.5, 1, 3.7, -3.7, 1 / 0, -1 / 0, 0 / 0 } do
	print(math.modf(n))
	print(math.round(n), math.sign(n))
end

for _, n in { 1, 33, -67, 174, 0.1, 1e300, 1e308 } do
	print(math.deg(n), math.rad(n))
end

for _, e in { 1.9, -1074, 2000, 2 ^ 31, 2 ^ 40, 1e300, -1e300, 0 / 0 } do
	print(math.ldexp(1, e))
end

-- powers of the base are exact
for i = 0, 22 do
	print(math.log(10 ^ i, 10), math.log(2 ^ i, 2))
end
print(math.log(2 ^ -1074, 2), math.log(2 ^ 1023, 2), math.log(0, 10), math.log(1 / 0, 2))
print(math.log(8, nil) == math.log(8))

print(math.noise(0.5, nil, 0.5))
print(math.noise(1e300, 0.5), math.noise(-1e10, 0.5), math.noise(2 ^ 31 + 0.5, 1, 1))

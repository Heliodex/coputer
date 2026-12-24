local iter, t = ipairs { [0] = "zero", [-3] = "minus three", "one", "two", nil, "four" }

for _, i in { -1, -4, -2, 0, 0.5, 1, 2, 3, 5, 1e300, 0 / 0 } do
	print(i, iter(t, i))
end

print((pairs {}) == (pairs {}), (ipairs {}) == (ipairs {}))
print(type(5i))

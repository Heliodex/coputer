local nan = vector.create(0 / 0, 2, 3)
local v = vector.create(3, 1, 2)

-- the first value is kept unless another one compares as greater or less
print(vector.max(nan, v), vector.max(v, nan))
print(vector.min(nan, v), vector.min(v, nan))

print(vector.create(1, 2))
print(vector.angle(vector.create(1, 0, 0), vector.create(0, 1, 0), nil))
print(vector.angle(vector.create(0.1, 0.2, 0.3), vector.create(0.4, 0.5, 0.6)))
print(vector.angle(vector.zero, -vector.one))
print(vector.clamp(vector.create(5, 0 / 0, -5), -vector.one, vector.one))

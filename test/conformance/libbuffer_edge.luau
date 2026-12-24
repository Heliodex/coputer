local b = buffer.create(8)

-- values are written modulo their size
for _, v in { 300, -1, 40000, 2 ^ 31, 2 ^ 40 + 5, -5.5, 1e300, 0 / 0 } do
	buffer.writei8(b, 0, v)
	print(buffer.readi8(b, 0), buffer.readu8(b, 0))
	buffer.writeu16(b, 0, v)
	print(buffer.readi16(b, 0), buffer.readu16(b, 0))
	buffer.writei32(b, 0, v)
	print(buffer.readi32(b, 0), buffer.readu32(b, 0))
end

-- writebits leaves the surrounding bits alone
buffer.fill(b, 0, 0)
buffer.writebits(b, 3, 4, -1)
print(buffer.readu32(b, 0))
buffer.writebits(b, 4, 2, 0)
print(buffer.readu32(b, 0))
buffer.writebits(b, 31, 32, 0xffffffff)
print(buffer.readbits(b, 30, 32), buffer.readbits(b, 64, 0))

-- counts default to the rest of the buffer
buffer.fill(b, 5, 65)
print(buffer.readstring(b, 5, 3))

local c = buffer.fromstring "abcdef"
buffer.copy(c, 1, c, 0, 4)
print(buffer.tostring(c))
buffer.copy(c, 0, buffer.fromstring "xyz", 1)
print(buffer.tostring(c))
buffer.copy(c, 0, c, 5, nil)
print(buffer.tostring(c))

-- reads return one value and writes return none
print(buffer.readstring(c, 0, 2))
print(buffer.readstring(c, 6, 0))
print(buffer.writeu8(c, 0, 1))
print(buffer.writestring(c, 0, "ab"))
print(buffer.fill(c, 0, 1))
print(buffer.readbits(c, 0, 8))

local s = "aé世\u{1F600}b"

for i = 1, #s + 1 do
	print(i, utf8.offset(s, 0, i))
end
for n = -6, 7 do
	print(n, utf8.offset(s, n))
end
print(utf8.offset("", 1), utf8.offset("", 0), utf8.offset("", -1), utf8.offset("", 2))
print(utf8.offset("abc", 1, 4), utf8.offset("abc", -1, 1), utf8.offset("abc", 1, nil), utf8.offset("abc", 1.9))

-- the length, or the position of the first invalid byte
for _, v in { "", s, "\255", "a\255b", "\xEF\xBF\xBD", "\xED\xA0\x80", "\xF4\x90\x80\x80", "\xC0\x80", "é\128" } do
	print(utf8.len(v))
end
print(utf8.len("abc", 4), utf8.len("abc", 3, 1), utf8.len("abc", 1, 0), utf8.len("abc", nil, nil))
print(utf8.len("é", 2))
print(utf8.len("aéa", 2, 2))

print(utf8.codepoint("\u{FFFD}", 1, 1))
print(utf8.codepoint(s, 1, -1))
print(utf8.codepoint("abc", nil, 2))
print(utf8.codepoint("abc", 3, 1))
for p, c in utf8.codes "\u{FFFD}a" do
	print(p, c)
end

local next = utf8.codes "abc"
print(next("abc", -5))
print(next("abc", 1.5))
print(next("abc", 10))

-- surrogates can be encoded
print(string.byte(utf8.char(0xD800, 0xDFFF, 0xE000), 1, -1))
print(utf8.char(0x7F, 0x80, 0x7FF, 0x800, 0xFFFF, 0x10000, 0x10FFFF))

-- strings are bytes, not UTF-8
print(string.upper "àbc", string.lower "ÀBC")
print(string.byte(string.upper "\255a\225", 1, -1))
print(#string.split("a\255é", ""), #string.split("", ""), #string.split("", ","))
print(string.byte(string.split("aé", "")[2]))

-- newlines are kept as they are
print(#tostring "\n", #`{"\n"}`, #string.format("%*", "\n"))
print(#string.gsub("a\nb", "(\n)", "%1"), #string.gsub("a\nb", "a", { a = "\n" }))

-- optional arguments may be nil, and plain may be anything
print(string.byte("abc", nil, 2))
print(string.byte("abc", 2, nil))
print(string.sub("hello", 2, nil))
print(string.find("a.c", ".", nil, true))
print(string.find("abc", "b", 1, nil))
print(string.match("abc", "b", nil))
print(string.gsub("hello", "l", "L", nil))
print(#string.split("a,b", nil))

-- positions out of range
for _, n in { -1e300, -2 ^ 31, 2 ^ 31, 1e300, 0 / 0 } do
	print(string.sub("hello", n), string.sub("hello", 1, n), string.find("abc", "b", n))
	print(string.byte("abc", n))
	print(#string.rep("", n))
end

-- every capture is given to the replacement function
print(string.gsub("hello", "(l)(l)", function(a, b, c) return `{a}{b}{c}` end))
print(string.gsub("hello", "()l", function(a) return tostring(a) end))
print(string.gsub("hello", "()l", { [3] = "yes" }))
print(string.gsub("hello", "(h)(e)", { h = "yes", he = "no" }))
print(string.gsub("hello", "(l)", "<%1%0%%>"))
print(string.gsub("hello", "l", { l = false }))

-- the brackets and caret around a set are not in it
for _, set in { "[a]", "[^a]", "[^^]", "[-a]", "[a-]", "[%a]", "[^%a]", "[[]", "[]]", "[^]]", "[%]]", "[a-c]", "[%a-z]" } do
	for _, s in { "[", "]", "^", "-", "a", "b", "_", "" } do
		print(set, s, string.find(s, set))
	end
end

-- a position capture never matches a back reference
print(string.find("aa", "()%1"))
print(string.find("aa", "()a%1"))
print(string.find("abab", "(ab)%1"))
print(string.find("ab", "(ab)%1"))

-- the most nesting allowed
local a = string.rep("a", 1000)
print(string.find(a, string.rep("a?", 199)))
print(string.find(a, string.rep("a*", 199)))
print(string.find(a, string.rep("[a]?", 199)))
print(string.find(a, string.rep("a", 500)))

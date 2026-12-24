-- positions and frontiers are relative to the whole string, wherever the search starts
print(string.find("hello", "()l()", 4))
print(string.match("hello", "()", -2))
print(string.find("hello world", "%f[%w]%w+", 3))
print(string.find("hello", "^l()", 3))
print(string.match("hello", "()$", 6))
print(string.find("a.b.c", ".", 3, true))

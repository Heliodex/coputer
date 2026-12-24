local main = coroutine.running()
local a
a = coroutine.create(function()
	print(coroutine.status(main), coroutine.status(a))
	print(coroutine.resume(main))
	print(coroutine.resume(a))

	local b = coroutine.create(function()
		print(coroutine.status(main), coroutine.status(a))
		print(coroutine.resume(a))
		coroutine.yield()
		print "never"
	end)

	print(coroutine.status(b))
	print(coroutine.resume(b))
	print(coroutine.status(a), coroutine.status(b))
	print(coroutine.close(b))
	print(coroutine.status(b))
	print(coroutine.close(b))
	print(coroutine.resume(b))
end)
print(coroutine.resume(a))

coroutine.wrap(function() print(coroutine.status(main)) end)()
print(coroutine.status(main))

-- closing before starting, and while a library function is waiting
local c = coroutine.create(function() print "never" end)
print(coroutine.close(c), coroutine.status(c))
print(coroutine.resume(c))

local d = coroutine.create(coroutine.yield)
print(coroutine.resume(d, 1, 2))
print(coroutine.close(d), coroutine.status(d))

local n = 0
for _ = 1, 1000 do
	local e = coroutine.create(function()
		coroutine.yield()
		n += 1
	end)
	coroutine.resume(e)
	coroutine.close(e)
end
print(n)

-- functions which are run by coroutines of other files
return {
	call = function(f, ...) return f(...) end,
	yield = function(...) return coroutine.yield(...) end,
	require = function() return require "./value" end,
}

-- Only requires first once it has finished, so this is not a cycle
return {
	getFirst = function()
		return require("./first")
	end,
}

local numbers = { 0, 1, -1, 255, 1.5, -2.5, 0.1, 123456789, 99999.5, 1e15, 1e21, 1e300, 5e-324, 1e-5, 2 ^ 63, 2 ^ 64, 1 / 0, -1 / 0 }

for _, flags in { "", "-", "+", " ", "#", "0", "+0", "-#", "#0" } do
	for _, size in { "", "12", ".0", ".3", "12.3" } do
		for conversion in string.gmatch("diuoxXeEfgGc", ".") do
			local form = `%{flags}{size}{conversion}`

			for _, n in numbers do
				print(form, string.format(form, n) .. "|")
			end
		end
	end
end

for _, form in { "%s", "%5s", "%-5s", "%05s", "%.2s", "%.s", "%5.2s", "%-5.1s" } do
	for _, s in { "", "abc", "abcdefg", "é", "a\0b", string.rep("a", 120) } do
		print(form, string.format(form, s) .. "|")
	end
end

-- each item takes its own argument
print(string.format("%q %q %s", "a\r\n", "b", "c"))

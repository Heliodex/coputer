local strings = {
	"", " ", "10", "  10  ", "\n10\t", "1 2", "1e5", "1e", "1e400", "-1e400", "1e-400", ".5", "5.", ".", "1..2", "1,2", "1_000",
	"-", "+", "+10", "-10", "--10", "+-1", "- 1", "-0", "1f", "10a",
	"0x", "0x10", "0X10", "-0x10", "+0x10", "0x1p4", "0x1P2", "0x1p", "0x1.8", "0x1.8p1", "0x.8", "0x.", "0x1_0", "0xg", "0x+1",
	"0xffffffffffffffff", "0xfffffffffffffffff", "ff", "FF", "0xff", "0Xff", "-ff", "+ff", "-0xff",
	"ffffffffffffffff", "fffffffffffffffff", "-ffffffffffffffff", "99999999999999999999999", "0b11", "zz", "ı", "ſ", "1é",
	"inf", "INF", "-inf", "+Infinity", "infi", "nan", "NaN",
}

for _, s in strings do
	print(s, tonumber(s), tonumber(s, nil), tonumber(s, 10))
	print(s, tonumber(s, 2), tonumber(s, 8), tonumber(s, 16), tonumber(s, 36))
end

print(tonumber(5), tonumber(5, 10), tonumber(nil), tonumber(true), tonumber {})

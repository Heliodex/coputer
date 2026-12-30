package std

import "testing"

func BenchmarkBitmask(b *testing.B) {
	for b.Loop() {
		for n := 1; n <= 32; n++ {
			bitmask(n)
		}
	}
}

func BenchmarkBshift(b *testing.B) {
	const r uint32 = uint32(0)

	for b.Loop() {
		b_shift(r, -5)
		b_shift(r, -50)
		b_shift(r, 5)
		b_shift(r, 50)
	}
}

func TestBit32Errors(t *testing.T) {
	testErrors(t, []errorCase{
		{Libbit32, "extract", nums(42, -1), "invalid argument #2 to 'extract' (field cannot be negative)"},
		{
			Libbit32,
			"extract",
			nums(42, 1e10, 5),
			"invalid argument #2 to 'extract' (field cannot be negative)",
		},
		{Libbit32, "extract", nums(42, 1, 0), "invalid argument #3 to 'extract' (width must be positive)"},
		{Libbit32, "extract", nums(42, 30, 5), "trying to access non-existent bits"},
		{
			Libbit32,
			"replace",
			nums(42, 1, -1),
			"invalid argument #3 to 'replace' (field cannot be negative)",
		},
		{
			Libbit32,
			"replace",
			nums(42, 1, 1, 0),
			"invalid argument #4 to 'replace' (width must be positive)",
		},
	})
}

package keys

import (
	"strings"
	"testing"
)

func TestDecodeInvalid(t *testing.T) {
	const (
		pk = "1mdy2o0f9-s1a9rdjkt-vwut3s6fv-gd1nv0ezr-it04zc2le"
		sk = "1omi5wd5ry-acq82a36oo-d73ls1y7h8-tna64ml180-gb4cxjpgk4"
	)

	decodePK := func(key string) error {
		_, err := DecodePK(key)

		return err
	}
	decodeSK := func(key string) error {
		_, err := DecodeSK(key)

		return err
	}
	maxPK := strings.Repeat("-zzzzzzzzz", keySections)[1:]
	maxSK := strings.Repeat("-zzzzzzzzzz", keySections)[1:]

	tests := []struct {
		name, key string
		decode func(string) error
	}{
		{"empty", "", decodePK},
		{"empty secret", "", decodeSK},
		{"shorter than prefix", "co", decodePK},
		{"shorter than secret prefix", "co", decodeSK},
		{"prefix only", PubStart, decodePK},
		{"wrong prefix", SecStart + pk, decodePK},
		{"wrong secret prefix", PubStart + sk, decodeSK},
		{"separator", PubStart + strings.ReplaceAll(pk, "-", "0"), decodePK},
		{"uppercase", PubStart + strings.ToUpper(pk), decodePK},
		{"out of range", PubStart + maxPK, decodePK},
		{"secret out of range", SecStart + maxSK, decodeSK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.decode(test.key) == nil {
				t.Errorf("expected an error for %q", test.key)
			}
		})
	}
}

func TestEncodeBounds(t *testing.T) {
	for _, b := range []byte{0, 1, 0xff} {
		var (
			pk PK
			sk SK
		)

		for i := range pk {
			pk[i] = b
		}

		for i := range sk {
			sk[i] = b
		}

		if got, err := DecodePK(pk.Encode()); err != nil || got != pk {
			t.Errorf("public key of %#x bytes: got %v, %v", b, got, err)
		}

		if got, err := DecodeSK(sk.Encode()); err != nil || got != sk {
			t.Errorf("secret key of %#x bytes: got %v, %v", b, got, err)
		}
	}
}

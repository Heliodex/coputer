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
		{
			name: "empty",
			key: "",
			decode: decodePK,
		},
		{
			name: "empty secret",
			key: "",
			decode: decodeSK,
		},
		{
			name: "shorter than prefix",
			key: "co",
			decode: decodePK,
		},
		{
			name: "shorter than secret prefix",
			key: "co",
			decode: decodeSK,
		},
		{
			name: "prefix only",
			key: PubStart,
			decode: decodePK,
		},
		{
			name: "wrong prefix",
			key: SecStart + pk,
			decode: decodePK,
		},
		{
			name: "wrong secret prefix",
			key: PubStart + sk,
			decode: decodeSK,
		},
		{
			name: "separator",
			key: PubStart + strings.ReplaceAll(pk, "-", "0"),
			decode: decodePK,
		},
		{
			name: "uppercase",
			key: PubStart + strings.ToUpper(pk),
			decode: decodePK,
		},
		{
			name: "out of range",
			key: PubStart + maxPK,
			decode: decodePK,
		},
		{
			name: "secret out of range",
			key: SecStart + maxSK,
			decode: decodeSK,
		},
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

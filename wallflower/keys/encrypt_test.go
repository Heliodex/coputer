package keys

import (
	"bytes"
	"testing"

	"golang.org/x/crypto/nacl/box"
)

func testPeer(t *testing.T, sks string, alts int) ThisPeer {
	t.Helper()

	sk, err := DecodeSK(sks)

	Assert(t, err)

	kp, err := KeypairSK(sk)

	Assert(t, err)

	p := ThisPeer{
		Peer: Peer{
			Pk: kp.Pk,
			MainAddr: Address{1},
		},
		Kp: kp,
	}

	for i := range alts {
		p.AltAddrs = append(p.AltAddrs, Address{2, byte(i)})
	}

	return p
}

const skf2 = "cosec:0aqouiilz3-ynmmxunwx1-7u6e5xppqa-hmz7q8yd3f-5l92e17yos"

func TestEncrypt(t *testing.T) {
	to := testPeer(t, skf2, 0)

	for _, alts := range []int{0, 1, 255} {
		from := testPeer(t, skf1, alts)

		for _, size := range []int{0, 1, chunkSize - 1, chunkSize, chunkSize + 1, chunkSize*2 + 5} {
			msg := bytes.Repeat([]byte{42}, size)

			ct, err := from.Encrypt(msg, to.Pk)
			if err != nil {
				t.Fatal(err)
			}

			peer, got, err := Decrypt(to.Kp, ct)
			if err != nil {
				t.Fatalf("decrypt %d bytes with %d alternate addresses: %v", size, alts, err)
			}

			if !peer.Equals(from.Peer) || !bytes.Equal(got, msg) {
				t.Errorf("message of %d bytes with %d alternate addresses changed", size, alts)
			}
		}
	}

	if _, err := testPeer(t, skf1, 256).Encrypt(nil, to.Pk); err == nil {
		t.Error("expected an error for too many addresses")
	}
}

// Anyone can send us anything, so no message may cause a panic.
func TestDecryptMalformed(t *testing.T) {
	from, to := testPeer(t, skf1, 2), testPeer(t, skf2, 0)

	ct, err := from.Encrypt([]byte("hello"), to.Pk)
	if err != nil {
		t.Fatal(err)
	}

	// without any chunks, it's a valid empty message
	empty := keyEnc + 3*AddressLen + box.Overhead

	for l := range len(ct) {
		if _, _, err := Decrypt(to.Kp, ct[:l]); err == nil && l != empty {
			t.Errorf("expected an error for a message truncated to %d bytes", l)
		}
	}

	// more addresses claimed than sent
	from.AltAddrs = make([]Address, 255)

	key, err := encryptKey(from, to.Pk.box())
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := Decrypt(to.Kp, append(key, ct[keyEnc:]...)); err == nil {
		t.Error("expected an error for missing addresses")
	}
}

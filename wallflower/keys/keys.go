package keys

import (
	"bytes"
	"crypto/rand"
	"crypto/sha3"
	"errors"
	"fmt"
	"net"
	"slices"
	"time"

	"golang.org/x/crypto/nacl/box"
)

type Keypair struct {
	Pk PK
	Sk SK
}

const AddressLen = 16

type Address [AddressLen]byte

const (
	// can be whatever (probably an ipv6 lel)
	HashSigLen = 32 + box.Overhead

	// fake signatures with encryption
	// because at the moment, signing with ed25519 with key conversion from curve25519 is a pain, converting from existing curve25519 keys to ed25519 is even worse, and while using ristretto255 for everything would be nice, that would require me rolling my own everything which would actually be not nice, and also I'm pissy that I'd have to use 64-byte private keys with edwards curves
	// this would kill any competent cryptographer from a mile away lmao

	SignOverhead = box.Overhead
	chunkEnc = 1<<16 - 1
	chunkSize = chunkEnc - box.Overhead
	keySize = PKSize + 1
	keyEnc = keySize + box.AnonymousOverhead
)

// Who needs nonces anyway? Every request is idempotent becaue every computation is deterministic.
// Exactly-once delivery 4 tha win
var ZeroNonce = new([24]byte)

func (a Address) String() string {
	return net.IP(a[:]).String()
}

type (
	Peer struct {
		Pk PK
		MainAddr Address
		AltAddrs []Address
		LastSeen time.Time
	}

	ThisPeer struct {
		Peer

		Kp Keypair
	}
)

// box returns the public key at its full size, with the leading zeroes that its proof of work guarantees.
func (pk PK) box() *[32]byte {
	b := new([32]byte)

	copy(b[32-PKSize:], pk[:])

	return b
}

func (pk PK) Verify(sig []byte) (msg []byte, ok bool) {
	// decrypt with a sk everyone knows and their pk
	return box.Open(nil, sig, ZeroNonce, pk.box(), ZeroSK)
}

func (pk PK) VerifyHash(sig HashSig, b []byte) (ok bool) {
	msg, ok := pk.Verify(sig[:])
	if !ok {
		return
	}

	hash := sha3.Sum256(b)

	return bytes.Equal(msg, hash[:])
}

func (p Peer) Equals(p2 Peer) bool {
	return p.Pk == p2.Pk && p.MainAddr == p2.MainAddr && slices.Equal(p.AltAddrs, p2.AltAddrs)
}

// EncodeAddrs returns the peer's addresses joined together. The main address is always first.
func (p Peer) EncodeAddrs() []byte {
	b := make([]byte, 0, AddressLen*(1+len(p.AltAddrs)))
	b = append(b, p.MainAddr[:]...)

	for _, addr := range p.AltAddrs {
		b = append(b, addr[:]...)
	}

	return b
}

// DecodeAddrs reads addresses joined together by EncodeAddrs.
func DecodeAddrs(b []byte) (mainAddr Address, altAddrs []Address, err error) {
	if len(b) == 0 || len(b)%AddressLen != 0 {
		return Address{}, nil, fmt.Errorf("invalid addresses length %d", len(b))
	}

	altAddrs = make([]Address, 0, len(b)/AddressLen-1)

	for addr := range slices.Chunk(b[AddressLen:], AddressLen) {
		altAddrs = append(altAddrs, Address(addr))
	}

	return Address(b[:AddressLen]), altAddrs, nil
}

func (sk SK) Sign(msg []byte) (sig []byte) {
	// encrypt to a pk everyone knows with our sk
	return box.Seal(nil, msg, ZeroNonce, ZeroPK, (*[32]byte)(&sk))
}

func (sk SK) SignHash(b []byte) (sig HashSig) {
	hash := sha3.Sum256(b)

	return HashSig(sk.Sign(hash[:]))
}

func decryptKey(encryptedKey []byte, pk *[32]byte, sk [32]byte) (peerpk PK, addrcount int, ok bool) {
	// anonymously encrypted [48] with recipient pk
	dec, ok := box.OpenAnonymous(nil, encryptedKey, pk, &sk)
	if !ok {
		return
	}

	return PK(dec[:PKSize]), int(dec[PKSize]), true
}

// todo: version cyphertexts
func Decrypt(kp Keypair, emsg []byte) (from Peer, msg []byte, err error) {
	pk := kp.Pk.box()
	sk := [32]byte(kp.Sk)

	// Sender pk [29] + Address count [1]
	if len(emsg) < keyEnc+1 {
		return Peer{}, nil, fmt.Errorf("message too short (%d)", len(emsg))
	}

	encryptedKey, ct := emsg[:keyEnc], emsg[keyEnc:]
	ppk, addrCount, ok := decryptKey(encryptedKey, pk, sk)

	if !ok {
		return Peer{}, nil, errors.New("key decryption failed")
	}

	from.Pk = ppk
	peerpk := ppk.box()
	addrsSize := AddressLen * (addrCount + 1)
	addrsEnc := addrsSize + box.Overhead

	if len(ct) < addrsEnc {
		return Peer{}, nil, errors.New("message too short for its addresses")
	}

	// Addresses [16]...
	encryptedAddrs, ct := ct[:addrsEnc], ct[addrsEnc:]
	// encrypted [16] with recipient pk
	addrs, ok := box.Open(nil, encryptedAddrs, ZeroNonce, peerpk, &sk)

	if !ok {
		return Peer{}, nil, errors.New("addresses decryption failed")
	}

	if from.MainAddr, from.AltAddrs, err = DecodeAddrs(addrs); err != nil {
		return Peer{}, nil, err
	}

	// chunking time
	msg = make([]byte, 0, len(ct))

	for chunk := range slices.Chunk(ct, chunkEnc) {
		if msg, ok = box.Open(msg, chunk, ZeroNonce, peerpk, &sk); !ok {
			return Peer{}, nil, errors.New("chunk decryption failed")
		}
	}

	return
}

// We could do real anonymous messages someday but having keys for every message at the moment is valuable

// --- Sender pk [29]
// --- Address count [1]
// anonymously encrypted [48] with recipient pk [total 78]

// --- Addresses [16]...
// encrypted [16] with recipient pk

// then the chunks (split message into 60-or-so kb parts)
// --- Actual message [up to 65519 (chunkSize)]
// encrypted [16] with recipient pk [total up to 65535 (chunkEnc)]

func encryptKey(p ThisPeer, pk *[32]byte) ([]byte, error) {
	c := make([]byte, keySize)

	// Sender pk [29] + Address count [1]
	copy(c, p.Kp.Pk[:])

	c[len(c)-1] = byte(len(p.AltAddrs))

	// anonymously encrypted [48] with recipient pk
	return box.SealAnonymous(nil, c, pk, nil)
}

// chunks are chunked because not having to hold the whole thing in memory at the same time (?)
// we cold do larger chunks but messages larger than 64k will probably be rare (apart from file transfers? large responses? I'll get to tis when I do gateway implementation soon)
func (p ThisPeer) Encrypt(msg []byte, to PK) (out []byte, err error) {
	pk := to.box()
	sk := [32]byte(p.Kp.Sk)

	// Address count [1] (alternates only)
	addrCount := len(p.AltAddrs)
	if addrCount > 255 {
		return nil, errors.New("too many addresses")
	}

	addrsSize := AddressLen * (addrCount + 1)
	addrsEnc := addrsSize + box.Overhead
	chunkCount := (len(msg) + chunkSize - 1) / chunkSize
	chunksEnc := len(msg) + chunkCount*box.Overhead
	out = make([]byte, 0, keyEnc+addrsEnc+chunksEnc)

	// encryption
	enc, err := encryptKey(p, pk)
	if err != nil {
		return nil, err
	}

	out = append(out, enc...)
	// Addresses [16]... encrypted [16] with recipient pk
	out = box.Seal(out, p.EncodeAddrs(), ZeroNonce, pk, &sk)

	// chunking time
	for chunk := range slices.Chunk(msg, chunkSize) {
		out = box.Seal(out, chunk, ZeroNonce, pk, &sk) // add it to the message
	}

	return out, nil
}

type HashSig [HashSigLen]byte

func keypair(pk, sk [32]byte) (kp Keypair, err error) {
	if pk[0] != 0 || pk[1] != 0 || pk[2] != 0 {
		// not enough pow
		return Keypair{}, errors.New("private key maps to an invalid public key")
	}

	return Keypair{PK(pk[3:]), sk}, nil
}

func KeyWorker(found chan<- Keypair) {
	for {
		// 🔥🔥 HOT PATH 🔥🔥
		// ~21000 hashes/core/s on my machine, about 12 minutes (2 rap gods) to find a keypair with 1 thread
		pk, sk, err := box.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}

		kp, err := keypair(*pk, *sk)
		if err != nil {
			continue
		}

		found <- kp
	}
}

func GenerateKeys(threads int) (found chan Keypair) {
	found = make(chan Keypair)

	for range threads {
		go KeyWorker(found)
	}

	return
}

func KeypairSK(sk [32]byte) (kp Keypair, err error) {
	pk, _, err := box.GenerateKey(bytes.NewReader(sk[:]))
	if err != nil { // doesn't ever error as sk is always of sufficient size
		return
	}

	return keypair(*pk, sk)
}

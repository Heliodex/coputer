package keys

// base(d) on eknkc/basex

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	PKSize = 29
	SKSize = 32
)

type (
	PK [PKSize]byte
	SK [SKSize]byte
)

const (
	alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	base = uint(len(alphabet))
	PubStart = "copub:"
	SecStart = "cosec:" // lel
	keySections = 5
	pkSectionLength = 9
	skSectionLength = 10
)

var errInvalidKeyType = errors.New("invalid key type")

// decodeKey fills k with the key represented by the hyphen-separated sections of a string.
func decodeKey(k []byte, key string, sectionLength int) error {
	if expectedLength := keySections*(sectionLength+1) - 1; len(key) != expectedLength {
		return fmt.Errorf("invalid length: expected %d, got %d", expectedLength, len(key))
	}

	for i := range len(key) {
		if i%(sectionLength+1) == sectionLength {
			if key[i] != '-' {
				return fmt.Errorf("invalid section separator %q", key[i])
			}

			continue
		}

		digit := strings.IndexByte(alphabet, key[i])
		if digit == -1 {
			return fmt.Errorf("non-base character %q", key[i])
		}

		carry := uint(digit)

		for j := range slices.Backward(k) {
			carry += uint(k[j]) * base
			k[j] = byte(carry)
			carry >>= 8
		}

		if carry > 0 {
			return errors.New("key out of range") // the digits can represent slightly more values than the bytes
		}
	}

	return nil
}

// Takes a string representation of a public key and returns the byte representation of it
func DecodePKNoPrefix(key string) (pk PK, err error) {
	if err = decodeKey(pk[:], key, pkSectionLength); err != nil {
		return PK{}, err
	}

	return
}

func DecodePK(key string) (PK, error) {
	k, ok := strings.CutPrefix(key, PubStart)
	if !ok {
		return PK{}, errInvalidKeyType
	}

	return DecodePKNoPrefix(k)
}

// Takes a string representation of a secret key and returns the byte representation of it
func DecodeSKNoPrefix(key string) (sk SK, err error) {
	if err = decodeKey(sk[:], key, skSectionLength); err != nil {
		return SK{}, err
	}

	return
}

func DecodeSK(key string) (SK, error) {
	k, ok := strings.CutPrefix(key, SecStart)
	if !ok {
		return SK{}, errInvalidKeyType
	}

	return DecodeSKNoPrefix(k)
}

// encodeKey returns the digits of a key, in hyphen-separated sections.
func encodeKey(k []byte, sectionLength int) string {
	digits := make([]byte, keySections*sectionLength) // least significant first

	for _, b := range k {
		carry := uint(b)

		for i := range digits {
			carry += uint(digits[i]) << 8
			digits[i] = byte(carry % base)
			carry /= base
		}
	}

	for i, d := range digits {
		digits[i] = alphabet[d]
	}

	slices.Reverse(digits)

	sections := make([]string, 0, keySections)

	for section := range slices.Chunk(digits, sectionLength) {
		sections = append(sections, string(section))
	}

	return strings.Join(sections, "-")
}

func (pk PK) EncodeNoPrefix() string {
	return encodeKey(pk[:], pkSectionLength)
}

// Takes a public key and returns a string representation of it using a custom alphabet
func (pk PK) Encode() string {
	return PubStart + pk.EncodeNoPrefix()
}

// Takes a secret key and returns a string representation of it using a custom alphabet
func (sk SK) Encode() string {
	return SecStart + encodeKey(sk[:], skSectionLength)
}

package net

import (
	"errors"
	"fmt"

	. "github.com/Heliodex/coputer/litecode/types"

	"github.com/Heliodex/coputer/wallflower/keys"
)

type (
	EncryptedMsg []byte
	MessageType = byte

	AnyMsg struct {
		From *keys.Peer
		Type MessageType
		Body []byte
	}

	// sent messages
	SentMsg interface {
		Serialise() ([]byte, error)
	}

	mHi struct{}

	mRun struct {
		Type ProgramType // 1
		Pk keys.PK // 29
		Name string // 1 + length
		Input ProgramArgs
	}

	mRunResult struct {
		Type ProgramType // 1
		Pk keys.PK // 29
		Name string // 1 + length
		InputHash [32]byte
		Result *ProgramRets // nil if failed or no program result
	}

	// TODO: store this in the execution server too so we can retrieve it from there
	mStore struct {
		Name string
		Pk keys.PK
		Sig keys.HashSig
		Bundled []byte
	}

	mStoreResult struct {
		Hash [32]byte
	}
)

const (
	// A message sent on startup, without any other information
	tHi MessageType = iota
	// A program to store
	tStore
	// Program was stored successfully
	tStoreResult
	// Input to a program, indexed by name and pubkey
	tRun
	// A result of a program execution, indexed by name and pubkey
	tRunResult
)

func appendName(b []byte, name string) ([]byte, error) {
	if len(name) == 0 || len(name) > 255 {
		return nil, errors.New("invalid name length")
	}

	return append(append(b, byte(len(name))), name...), nil
}

func (mHi) Serialise() ([]byte, error) {
	return {tHi}, nil
}

func (s mStore) Serialise() ([]byte, error) {
	b, err := appendName({tStore}, s.Name)
	if err != nil {
		return nil, err
	}

	b = append(b, s.Pk[:]...)
	b = append(b, s.Sig[:]...)

	return append(b, s.Bundled...), nil
}

func (r mStoreResult) Serialise() ([]byte, error) {
	return append([]byte{tStoreResult}, r.Hash[:]...), nil
}

func readName(b []byte) (name string, rest []byte, err error) {
	if len(b) == 0 {
		return "", nil, errors.New("missing name")
	}

	l, rest := int(b[0]), b[1:]
	if l == 0 || l > len(rest) {
		return "", nil, errors.New("invalid name length")
	}

	return string(rest[:l]), rest[l:], nil
}

func readRunHeader(body []byte) (ptype ProgramType, pk keys.PK, name string, rest []byte, err error) {
	if len(body) < 1+keys.PKSize {
		return 0, {}, "", nil, errors.New("message too short")
	}

	ptype, rest = ProgramType(body[0]), body[1:]
	pk, rest = keys.PK(rest[:keys.PKSize]), rest[keys.PKSize:]
	name, rest, err = readName(rest)

	return
}

// runHeader returns the start of a message about running a program, which readRunHeader reads.
func runHeader(t MessageType, ptype ProgramType, pk keys.PK, name string) ([]byte, error) {
	return appendName(append([]byte{t, byte(ptype)}, pk[:]...), name)
}

func (r mRun) Serialise() ([]byte, error) {
	b, err := runHeader(tRun, r.Type, r.Pk, r.Name)
	if err != nil {
		return nil, err
	}

	return append(b, r.Input.Encode()...), nil
}

func (r mRunResult) Serialise() ([]byte, error) {
	b, err := runHeader(tRunResult, r.Type, r.Pk, r.Name)
	if err != nil {
		return nil, err
	}

	b = append(b, r.InputHash[:]...)

	if r.Result != nil {
		b = append(b, (*r.Result).Encode()...)
	}

	return b, nil
}

func unmarshalInput(ptype ProgramType, rest []byte) (ProgramArgs, error) {
	switch ptype {
	case WebProgramType:
		tin, err := DecodeArgs[WebArgs](rest)
		if err != nil {
			return nil, fmt.Errorf("decode web args: %w", err)
		}

		return tin, nil
	}

	return nil, errors.New("unknown program args type")
}

func unmarshalResult(ptype ProgramType, rest []byte) (ProgramRets, error) {
	switch ptype {
	case WebProgramType:
		tres, err := DecodeRets[WebRets](rest)
		if err != nil {
			return nil, fmt.Errorf("unmarshal web result: %w", err)
		}

		return tres, nil
	}

	return nil, errors.New("unknown program results type")
}

func (m AnyMsg) Deserialise() (SentMsg, error) {
	switch m.Type {
	case tHi:
		return mHi{}, nil
	case tStore:
		name, rest, err := readName(m.Body)
		if err != nil {
			return nil, err
		}

		if len(rest) < keys.PKSize+keys.HashSigLen {
			return nil, errors.New("message too short")
		}

		pk, rest := keys.PK(rest[:keys.PKSize]), rest[keys.PKSize:]
		sig, bundled := keys.HashSig(rest[:keys.HashSigLen]), rest[keys.HashSigLen:]

		return mStore{
			Name: name,
			Pk: pk,
			Sig: sig,
			Bundled: bundled,
		}, nil
	case tStoreResult:
		if len(m.Body) != 32 {
			return nil, errors.New("invalid hash length")
		}

		return mStoreResult{
			Hash: [32]byte(m.Body),
		}, nil
	case tRun:
		ptype, pk, name, rest, err := readRunHeader(m.Body)
		if err != nil {
			return nil, err
		}

		in, err := unmarshalInput(ptype, rest)
		if err != nil {
			return nil, fmt.Errorf("unmarshal program args: %w", err)
		}

		return mRun{
			Type: ptype,
			Pk: pk,
			Name: name,
			Input: in,
		}, nil
	case tRunResult:
		ptype, pk, name, rest, err := readRunHeader(m.Body)
		if err != nil {
			return nil, err
		}

		if len(rest) < 32 {
			return nil, errors.New("invalid input hash length")
		}

		inputhash, rest := [32]byte(rest[:32]), rest[32:]
		if len(rest) == 0 {
			return mRunResult{
				Type: ptype,
				Pk: pk,
				Name: name,
				InputHash: inputhash,
				Result: nil,
			}, nil
		}

		res, err := unmarshalResult(ptype, rest)
		if err != nil {
			return nil, fmt.Errorf("unmarshal program result: %w", err)
		}

		return mRunResult{
			Type: ptype,
			Pk: pk,
			Name: name,
			InputHash: inputhash,
			Result: &res,
		}, nil
	}

	return nil, errors.New("unknown message type")
}

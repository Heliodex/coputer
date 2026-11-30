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

func addType(t MessageType, m []byte) []byte {
	return append([]byte{t}, m...)
}

func (m mHi) Serialise() ([]byte, error) {
	return []byte{tHi}, nil
}

func (m mRun) Serialise() (s []byte, err error) {
	in := m.Input.Encode()
	b := make([]byte, 1, 1+keys.PKSize+1+len(m.Name)+len(in))
	b[0] = byte(m.Type)
	b = append(b, m.Pk[:]...)
	b = append(b, byte(len(m.Name)))
	b = append(b, m.Name...)
	b = append(b, in...)

	return addType(tRun, b), nil
}

func (m mRunResult) Serialise() (s []byte, err error) {
	var res []byte

	if m.Result != nil {
		res = (*m.Result).Encode()
	}

	b := make([]byte, 1, 1+keys.PKSize+1+len(m.Name)+len(res))
	b[0] = byte(m.Type)
	b = append(b, m.Pk[:]...)
	b = append(b, byte(len(m.Name)))
	b = append(b, m.Name...)
	b = append(b, m.InputHash[:]...)
	b = append(b, res...)

	return addType(tRunResult, b), nil
}

func (m mStore) Serialise() ([]byte, error) {
	nl := len(m.Name)
	if nl > 255 {
		return nil, errors.New("name too long")
	}

	b := make([]byte, 1, 1+nl+keys.PKSize+len(m.Sig)+len(m.Bundled))
	b[0] = byte(nl)
	b = append(b, m.Name...)
	b = append(b, m.Pk[:]...)
	b = append(b, m.Sig[:]...)
	b = append(b, m.Bundled...)

	return addType(tStore, b), nil
}

func (m mStoreResult) Serialise() ([]byte, error) {
	return addType(tStoreResult, m.Hash[:]), nil
}

func unmarshalRunHeader(body []byte) (ptype ProgramType, pk keys.PK, name string, rest []byte, err error) {
	const headerLength = 1 + keys.PKSize + 1

	if len(body) < headerLength {
		return 0, pk, "", nil, errors.New("invalid name length")
	}

	ptype = ProgramType(body[0])
	copy(pk[:], body[1:1+keys.PKSize])

	nameLength := int(body[1+keys.PKSize])
	rest = body[headerLength:]
	if nameLength == 0 || nameLength > len(rest) {
		return 0, pk, "", nil, errors.New("invalid name length")
	}

	name = string(rest[:nameLength])
	rest = rest[nameLength:]

	return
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
		nl, rest := m.Body[0], m.Body[1:]
		if int(nl) > len(m.Body) || nl == 0 {
			return nil, errors.New("invalid name length")
		}

		name, rest := rest[:nl], rest[nl:]
		pk, rest := keys.PK(rest[:keys.PKSize]), rest[keys.PKSize:]
		sig, rest := keys.HashSig(rest[:keys.HashSigLen]), rest[keys.HashSigLen:]
		bundled := rest

		return mStore{string(name), pk, sig, bundled}, nil
	case tStoreResult:
		var hash [32]byte

		copy(hash[:], m.Body)

		return mStoreResult{hash}, nil
	case tRun:
		ptype, pk, name, rest, err := unmarshalRunHeader(m.Body)
		if err != nil {
			return nil, err
		}

		in, err := unmarshalInput(ptype, rest)
		if err != nil {
			return nil, fmt.Errorf("unmarshal program args: %w", err)
		}

		return mRun{ptype, pk, name, in}, nil
	case tRunResult:
		ptype, pk, name, rest, err := unmarshalRunHeader(m.Body)
		if err != nil {
			return nil, err
		}

		if len(rest) < 32 {
			return nil, errors.New("invalid input hash length")
		}

		var inputhash [32]byte

		copy(inputhash[:], rest[:32])

		rest = rest[32:]

		if len(rest) == 0 {
			return mRunResult{ptype, pk, name, inputhash, nil}, nil
		}

		res, err := unmarshalResult(ptype, rest)
		if err != nil {
			return nil, fmt.Errorf("unmarshal program result: %w", err)
		}

		return mRunResult{ptype, pk, name, inputhash, &res}, nil
	}

	return nil, errors.New("unknown message type")
}

package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"slices"
	"testing"
	"testing/iotest"

	"github.com/Heliodex/coputer/wallflower/net"
)

func readAll(r io.Reader) (msgs []string, err error) {
	err = readMsgs(r, func(msg net.EncryptedMsg) bool {
		msgs = append(msgs, string(msg))

		return true
	})

	return
}

func TestReadMsgs(t *testing.T) {
	want := []string{"hello", "a", string(bytes.Repeat([]byte("long"), 100_000))}

	var stream bytes.Buffer

	for _, msg := range want {
		if err := sendMsg(&stream, []byte(msg)); err != nil {
			t.Fatal(err)
		}
	}

	b := stream.Bytes()

	for name, r := range map[string]io.Reader{
		"at once": bytes.NewReader(b),
		"byte by byte": iotest.OneByteReader(bytes.NewReader(b)),
		"end with data": iotest.DataErrReader(bytes.NewReader(b)),
	} {
		if got, err := readAll(r); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %d messages, %v", name, len(got), err)
		}
	}

	if got, err := readAll(bytes.NewReader(b[:len(b)-1])); err == nil || len(got) != len(want)-1 {
		t.Errorf("truncated: got %d messages, %v", len(got), err)
	}

	if _, err := readAll(bytes.NewReader(b[:2])); err == nil {
		t.Error("expected an error for a truncated length")
	}

	if _, err := readAll(bytes.NewReader(binary.BigEndian.AppendUint32(nil, maxMsgSize+1))); err == nil {
		t.Error("expected an error for a message that's too long")
	}
}

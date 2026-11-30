package net

import (
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/wallflower/keys"
)

func runMessageBody(pk keys.PK, name string) []byte {
	body := []byte{byte(WebProgramType)}
	body = append(body, pk[:]...)
	body = append(body, byte(len(name)))

	return append(body, name...)
}

func TestDeserialiseRunMessages(t *testing.T) {
	var pk keys.PK
	pk[0] = 42

	const name = "index"

	t.Run("run", func(t *testing.T) {
		args := WebArgs{Method: "GET"}
		body := append(runMessageBody(pk, name), args.Encode()...)

		decoded, err := (AnyMsg{Type: tRun, Body: body}).Deserialise()
		if err != nil {
			t.Fatal("deserialise run message:", err)
		}

		got, ok := decoded.(mRun)
		if !ok {
			t.Fatalf("expected mRun, got %T", decoded)
		}

		if got.Type != WebProgramType || got.Pk != pk || got.Name != name {
			t.Errorf("unexpected run header: %#v", got)
		}

		if args, ok := got.Input.(WebArgs); !ok || args.Method != "GET" {
			t.Errorf("unexpected run args: %#v", got.Input)
		}
	})

	t.Run("result", func(t *testing.T) {
		var inputHash [32]byte
		inputHash[0] = 1
		body := append(runMessageBody(pk, name), inputHash[:]...)

		decoded, err := (AnyMsg{Type: tRunResult, Body: body}).Deserialise()
		if err != nil {
			t.Fatal("deserialise run result:", err)
		}

		got, ok := decoded.(mRunResult)
		if !ok {
			t.Fatalf("expected mRunResult, got %T", decoded)
		}

		if got.Type != WebProgramType || got.Pk != pk || got.Name != name || got.InputHash != inputHash || got.Result != nil {
			t.Errorf("unexpected run result header: %#v", got)
		}
	})
}

func TestDeserialiseRunMessagesRejectsTruncatedHeaders(t *testing.T) {
	for _, messageType := range []MessageType{tRun, tRunResult} {
		if _, err := (AnyMsg{Type: messageType, Body: []byte{byte(WebProgramType)}}).Deserialise(); err == nil {
			t.Errorf("expected truncated header error for message type %d", messageType)
		}
	}

	var pk keys.PK
	body := append([]byte{byte(WebProgramType)}, pk[:]...)
	body = append(body, 1)

	if _, err := (AnyMsg{Type: tRun, Body: body}).Deserialise(); err == nil {
		t.Error("expected missing name error")
	}

	if _, err := (AnyMsg{Type: tRunResult, Body: runMessageBody(pk, "index")}).Deserialise(); err == nil {
		t.Error("expected missing input hash error")
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/wallflower/client"
)

func TestStatusCodes(t *testing.T) {
	var rets WebRets

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(rets.Encode())
	}))

	defer server.Close()

	old := client.Communication
	client.Communication.Addr = server.URL

	defer func() {
		client.Communication = old
	}()

	for code, want := range map[int]int{-1: 502, 0: 502, 200: 200, 404: 404, 99999: 502} {
		rets = WebRets{
			StatusCode: code,
		}
		w := httptest.NewRecorder()

		handleRoute(w, httptest.NewRequest("GET", "http://prog-"+egPk+".localhost/", nil))

		if w.Code != want {
			t.Errorf("program status %d: expected %d, got %d", code, want, w.Code)
		}
	}
}

func TestValidateSubdomain(t *testing.T) {
	tests := []struct {
		hostname, name string
		ok bool
	}{
		{egPk + ".localhost", "", true},
		{"prog-" + egPk + ".localhost", "prog", true},
		{"my-prog-" + egPk + ".localhost", "my-prog", true},
		{"-" + egPk + ".localhost", "", false},
		{"prog" + egPk + ".localhost", "", false},
		{egPk + "localhost", "", false},
		{egPk + ".example.com", "", false},
		{egPk[1:] + ".localhost", "", false},
		{".localhost", "", false},
		{"zzzzzzzzz-zzzzzzzzz-zzzzzzzzz-zzzzzzzzz-zzzzzzzzz.localhost", "", false},
	}

	for _, test := range tests {
		pk, name, err := validateSubdomain(test.hostname)
		if err == nil != test.ok {
			t.Errorf("%s: unexpected error: %v", test.hostname, err)
			continue
		}

		if test.ok && (name != test.name || pk.EncodeNoPrefix() != egPk) {
			t.Errorf("%s: got name %q, public key %s", test.hostname, name, pk.Encode())
		}
	}
}

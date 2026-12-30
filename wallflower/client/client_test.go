package client

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"

	"github.com/Heliodex/coputer/wallflower/keys"
)

func testClient(t *testing.T, status int, body string) Client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))

	t.Cleanup(server.Close)

	return Client{server.URL, "test"}
}

func TestGetProfile(t *testing.T) {
	tests := []struct {
		name, body string
		status int
		want []string
		ok bool
	}{
		{
			name: "programs",
			body: "web1\nmy program\n",
			status: http.StatusOK,
			want: []string{"web1", "my program"},
			ok: true,
		},
		{
			name: "no programs",
			body: "",
			status: http.StatusOK,
			want: nil,
			ok: true,
		},
		{
			name: "unknown key",
			body: "not found\n",
			status: http.StatusNotFound,
			want: nil,
			ok: true,
		},
		{
			name: "error",
			body: "oh no\n",
			status: http.StatusInternalServerError,
			want: nil,
			ok: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := testClient(t, test.status, test.body).GetProfile(keys.PK{})
			if err == nil != test.ok {
				t.Fatal("unexpected error:", err)
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("expected %q, got %q", test.want, got)
			}
		})
	}
}

func TestStatus(t *testing.T) {
	for status, ok := range map[int]bool{
		http.StatusOK: true,
		http.StatusCreated: true,
		http.StatusConflict: true,
		http.StatusBadRequest: false,
	} {
		if _, err := testClient(t, status, "").StoreProgram(keys.PK{}, "a", nil); err == nil != ok {
			t.Errorf("store with status %d: %v", status, err)
		}
	}

	if _, err := testClient(t, http.StatusNotFound, "{}").StartWebProgram(keys.PK{}, "a", WebArgs{}); err == nil {
		t.Error("expected an error running a program that wasn't found")
	}

	rets, err := testClient(t, http.StatusOK, `{"statuscode":204}`).StartWebProgram(keys.PK{}, "a", WebArgs{})
	if err != nil || rets.StatusCode != http.StatusNoContent {
		t.Errorf("unexpected response: %v, %v", rets, err)
	}
}

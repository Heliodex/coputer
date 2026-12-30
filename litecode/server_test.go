package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Heliodex/coputer/bundle"

	. "github.com/Heliodex/coputer/litecode/types"
)

const testPK = "1mdy2o0f9-s1a9rdjkt-vwut3s6fv-gd1nv0ezr-it04zc2le"

func bundleSource(t *testing.T, src string) []byte {
	t.Helper()

	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, bundle.EntrypointFilename), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	b, err := bundle.Bundle(dir)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func request(t *testing.T, method, url string, body []byte) (status int, res string) {
	t.Helper()

	req, err := http.NewRequest(method, url, strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}

	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer r.Body.Close()

	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}

	return r.StatusCode, string(b)
}

// testServer starts a server that stores its data in a temporary directory.
func testServer(t *testing.T) (url string) {
	t.Chdir(t.TempDir())

	s := httptest.NewServer(newServer().handler())

	t.Cleanup(s.Close)

	return s.URL
}

// Requests are handled at the same time, so should be run with -race.
func TestServerConcurrentRuns(t *testing.T) {
	url := testServer(t)
	progs := map[string]string{"bad": "undefined()", "ok": `return { body = buffer.fromstring("hi") }`}

	for name, src := range progs {
		if status, res := request(t, "PUT", url+"/store/"+testPK+"/"+name, bundleSource(t, src)); status != http.StatusCreated {
			t.Fatal("failed to store:", status, res)
		}
	}

	var wg sync.WaitGroup

	for i := range 40 {
		args := WebArgs{
			Method: strings.Repeat("A", i%4),
		}.Encode()

		wg.Go(func() {
			status, res := request(t, "POST", url+"/web/"+testPK+"/ok", args)
			if rets, err := DecodeRets[WebRets]([]byte(res)); err != nil || status != http.StatusOK || string(rets.Body) != "hi" {
				t.Errorf("unexpected response: %d %q", status, res)
			}
		})
		wg.Go(func() {
			if status, res := request(t, "POST", url+"/web/"+testPK+"/bad", args); status != http.StatusBadRequest || !strings.Contains(res, "attempt to call a nil value") {
				t.Errorf("unexpected response: %d %q", status, res)
			}
		})
	}

	wg.Wait()
}

func TestServerStore(t *testing.T) {
	url := testServer(t)
	b := bundleSource(t, "return 1")
	store := url + "/store/" + testPK + "/"
	steps := []struct {
		method, url string
		body []byte
		status int
		res string
	}{
		{
			method: "GET",
			url: url + "/" + testPK,
			body: nil,
			status: http.StatusNotFound,
			res: "",
		},
		{
			method: "PUT",
			url: store + "prog",
			body: b,
			status: http.StatusCreated,
			res: "",
		},
		{
			method: "PUT",
			url: store + "prog",
			body: b,
			status: http.StatusConflict,
			res: "",
		},
		{
			method: "PUT",
			url: store + "my%20other%20prog",
			body: b,
			status: http.StatusConflict,
			res: "",
		},
		{
			method: "GET",
			url: url + "/" + testPK,
			body: nil,
			status: http.StatusOK,
			res: "my other prog\nprog\n",
		},
		{
			method: "GET",
			url: url + "/" + testPK + "/prog",
			body: nil,
			status: http.StatusOK,
			res: "",
		},
		{
			method: "GET",
			url: url + "/" + testPK + "/nope",
			body: nil,
			status: http.StatusNotFound,
			res: "",
		},
		// a bad bundle must not replace a good one
		{
			method: "PUT",
			url: store + "prog",
			body: []byte("not a bundle"),
			status: http.StatusBadRequest,
			res: "",
		},
		{
			method: "GET",
			url: url + "/" + testPK + "/prog",
			body: nil,
			status: http.StatusOK,
			res: "",
		},
		// names are chosen by other peers
		{
			method: "PUT",
			url: store + "..%2F..%2Fescaped",
			body: b,
			status: http.StatusBadRequest,
			res: "",
		},
		{
			method: "PUT",
			url: store + "%2Fescaped",
			body: b,
			status: http.StatusBadRequest,
			res: "",
		},
		{
			method: "PUT",
			url: store + "a%0Ab",
			body: b,
			status: http.StatusBadRequest,
			res: "",
		},
		{
			method: "PUT",
			url: url + "/store/" + strings.Repeat("..%2F", 16) + "a/prog",
			body: b,
			status: http.StatusBadRequest,
			res: "",
		},
		{
			method: "GET",
			url: url + "/" + strings.Repeat("..%2F", 16) + "a",
			body: nil,
			status: http.StatusBadRequest,
			res: "",
		},
	}

	for _, step := range steps {
		if status, res := request(t, step.method, step.url, step.body); status != step.status || step.res != "" && res != step.res {
			t.Errorf("%s %s: expected %d %q, got %d %q", step.method, step.url, step.status, step.res, status, res)
		}
	}
}

func TestServerTimeout(t *testing.T) {
	url := testServer(t)

	if status, res := request(t, "PUT", url+"/store/"+testPK+"/loop", bundleSource(t, "while true do end")); status != http.StatusCreated {
		t.Fatal("failed to store:", status, res)
	}

	if status, res := request(t, "POST", url+"/web/"+testPK+"/loop", WebArgs{}.Encode()); status != http.StatusBadRequest || !strings.Contains(res, errTimeout.Error()) {
		t.Errorf("unexpected response: %d %q", status, res)
	}
}

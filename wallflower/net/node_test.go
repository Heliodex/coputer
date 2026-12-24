package net

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/wallflower/client"
	"github.com/Heliodex/coputer/wallflower/keys"
)

func TestDecodeEmptyMessage(t *testing.T) {
	n := NewNode(getSampleKeypair(), getSampleAddress())
	ct, err := n.Encrypt(nil, n.Pk)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := EncryptedMsg(ct).Decode(n.Kp); err == nil {
		t.Error("expected an error for an empty message")
	}
}

func TestFindString(t *testing.T) {
	n := NewNode(getSampleKeypair(), getSampleAddress(), getSampleAddress(), getSampleAddress())
	find := n.FindString()

	p, err := PeerFromFindString(find)
	if err != nil {
		t.Fatal(err)
	}

	if !p.Equals(n.Peer) {
		t.Errorf("expected %v, got %v", n.Peer, p)
	}

	for l := range len(find) {
		if _, err := PeerFromFindString(find[:l]); err == nil {
			t.Errorf("expected an error for a find string truncated to %d bytes", l)
		}
	}

	pkOnly, _, _ := strings.Cut(find, ".")

	// correctly signed, but without any addresses
	if _, err := PeerFromFindString(pkOnly + "." + base64.RawURLEncoding.EncodeToString(n.Kp.Sk.Sign(nil))); err == nil {
		t.Error("expected an error for a find string without addresses")
	}
}

func TestRunTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := NewNode(getSampleKeypair(), getSampleAddress())

		n.AddPeer(&keys.Peer{
			Pk: getSampleKeypair().Pk,
		}) // not on the network
		NewTestNet().AddNode(n)
		n.Start()

		defer n.Stop()

		if _, err := n.RunWebProgram(n.Pk, "prog", WebArgs{}, false); err == nil {
			t.Error("expected an error for a peer that doesn't answer")
		}
	})
}

func TestUnexpectedResult(t *testing.T) {
	n := NewNode(getSampleKeypair(), getSampleAddress())
	asked, other := getSampleKeypair().Pk, getSampleKeypair().Pk
	m := mRunResult{
		Pk: n.Pk,
		Name: "prog",
	}
	w := &runWait{map[keys.PK]struct{}{asked: {}}, make(chan *ProgramRets, 1)}

	n.addRunWait(InputName{m.Pk, m.Name, m.InputHash}, w)
	n.handleRunResult(&keys.Peer{
		Pk: other,
	}, m)

	if len(w.results) != 0 {
		t.Error("accepted a result from a peer that wasn't asked")
	}

	for range 2 { // must not block the second time
		n.handleRunResult(&keys.Peer{
			Pk: asked,
		}, m)
	}

	if len(w.results) != 1 {
		t.Error("expected exactly one result from the asked peer")
	}
}

// fakeExecution starts an execution server for a test. It has one program.
func fakeExecution(t *testing.T, program string) client.Client {
	t.Helper()

	mux := http.NewServeMux()

	mux.HandleFunc("POST /web/{pk}/{name}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("name") != program {
			http.Error(w, "Program not found", http.StatusNotFound)
			return
		}

		w.Write(WebRets{
			StatusCode: 200,
			Body: []byte("ran " + program),
		}.Encode())
	})

	server := httptest.NewServer(mux)

	t.Cleanup(server.Close)

	return client.Client{
		Addr: server.URL,
		Name: "fake execution",
	}
}

// startNodes starts nodes on a test network, all knowing the first one.
func startNodes(t *testing.T, execution client.Client, count int) (nodes []*Node) {
	t.Helper()

	network := NewTestNet()

	for range count {
		n := NewNode(getSampleKeypair(), getSampleAddress())
		n.execution = execution

		if len(nodes) > 0 {
			n.AddPeer(&nodes[0].Peer)
		}

		nodes = append(nodes, n)

		network.AddNode(n)
	}

	for _, n := range nodes {
		n.Start()
		t.Cleanup(n.Stop)
	}

	return
}

func TestRunMissingOnPeer(t *testing.T) {
	nodes := startNodes(t, fakeExecution(t, "prog"), 2)

	for range 3 {
		if _, err := nodes[1].RunWebProgram(nodes[0].Pk, "other", WebArgs{}, false); err == nil {
			t.Error("expected an error for a program no peer has")
		}
	}

	if _, err := nodes[1].RunWebProgram(nodes[0].Pk, "prog", WebArgs{}, false); err != nil {
		t.Error("node stopped working after a failed run:", err)
	}
}

func TestRunOnPeer(t *testing.T) {
	nodes := startNodes(t, fakeExecution(t, "prog"), 3)

	// the same program with the same input at the same time, from several nodes
	var wg sync.WaitGroup

	for range 20 {
		for _, n := range nodes[1:] {
			wg.Go(func() {
				if rets, err := n.RunWebProgram(nodes[0].Pk, "prog", WebArgs{
					Method: "GET",
				}, false); err != nil {
					t.Error(err)
				} else if string(rets.Body) != "ran prog" {
					t.Errorf("unexpected body %q", rets.Body)
				}
			})
		}
	}

	wg.Wait()

	if len(nodes[1].runWaits) != 0 {
		t.Errorf("%d waits left over", len(nodes[1].runWaits))
	}
}

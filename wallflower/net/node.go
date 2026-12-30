package net

import (
	"crypto/sha3"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/wallflower/client"
	"github.com/Heliodex/coputer/wallflower/keys"
)

type (
	// struct keys > nested maps
	InputName struct {
		Pk keys.PK
		Name string
		InputHash [32]byte
	}

	// runWait is a wait for any of the peers asked to run a program to return a result.
	runWait struct {
		asked map[keys.PK]struct{} // peers that haven't answered yet
		results chan *ProgramRets // has room for every asked peer's result, so answering never blocks
	}

	Node struct {
		keys.ThisPeer

		execution client.Client // where programs are stored and run
		sent chan AddressedMsg
		received chan EncryptedMsg
		done chan struct{} // closed when the node is stopped

		mu sync.Mutex // guards the below
		peers map[keys.PK]*keys.Peer // known peers, which are replaced rather than modified
		runWaits map[InputName][]*runWait
	}
)

const (
	FindStart = "cofind:"

	// longer than an execution server lets a program run for, plus some time to get there and back
	runTimeout = 15 * time.Second
)

var errStopped = errors.New("node stopped")

func (e EncryptedMsg) Decode(kp keys.Keypair) (am AnyMsg, err error) {
	from, body, err := keys.Decrypt(kp, e)
	if err != nil {
		return
	}

	if len(body) == 0 {
		return AnyMsg{}, errors.New("empty message")
	}

	return AnyMsg{
		From: &from,
		Type: body[0],
		Body: body[1:],
	}, nil
}

func NewNode(kp keys.Keypair, mainAddr keys.Address, altAddrs ...keys.Address) (node *Node) {
	peer := keys.Peer{
		Pk: kp.Pk,
		MainAddr: mainAddr,
		AltAddrs: altAddrs,
	}

	return &Node{
		ThisPeer: keys.ThisPeer{
			Peer: peer,
			Kp: kp,
		},
		execution: client.Execution,
		sent: make(chan AddressedMsg),
		received: make(chan EncryptedMsg),
		done: make(chan struct{}),
		peers: make(map[keys.PK]*keys.Peer),
		runWaits: make(map[InputName][]*runWait),
	}
}

func (n *Node) AddPeer(p *keys.Peer) {
	if p == nil || p.Pk == n.Pk {
		return
	}

	n.mu.Lock()

	defer n.mu.Unlock()

	if _, ok := n.peers[p.Pk]; !ok {
		n.peers[p.Pk] = p
	}
}

// A find string encodes the pk and addresses
func (n *Node) FindString() string {
	signedAddrs := n.Kp.Sk.Sign(n.EncodeAddrs()) // yes, actually works now
	encodedAddrs := base64.RawURLEncoding.EncodeToString(signedAddrs) // we might do ipv6/libp2p/port enocding or smth later

	return FindStart + n.Pk.EncodeNoPrefix() + "." + encodedAddrs
}

// Receive passes a message from a network to the node, and reports whether the node is still running.
func (n *Node) Receive(msg EncryptedMsg) bool {
	select {
	case n.received <- msg:
		return true
	case <-n.done:
		return false
	}
}

// Sent returns the messages for a network to transport, until the node is stopped.
func (n *Node) Sent() iter.Seq[AddressedMsg] {
	return func(yield func(AddressedMsg) bool) {
		for {
			select {
			case msg := <-n.sent:
				if !yield(msg) {
					return
				}
			case <-n.done:
				return
			}
		}
	}
}

func (n *Node) addRunWait(h InputName, w *runWait) {
	n.mu.Lock()

	defer n.mu.Unlock()

	n.runWaits[h] = append(n.runWaits[h], w)
}

// knownPeers returns the peers known at the moment.
func (n *Node) knownPeers() []*keys.Peer {
	n.mu.Lock()

	defer n.mu.Unlock()

	return slices.Collect(maps.Values(n.peers))
}

// unoptimised; debug
func (n *Node) log(msg ...any) {
	logId := n.Pk.EncodeNoPrefix()[:2]
	m := strings.ReplaceAll(fmt.Sprint(msg...), "\n", "\n     ")

	fmt.Printf("[%s]\n     %s\n", logId, m)
}

// Stop stops the node. It can't be started again.
func (n *Node) Stop() {
	n.log("Stopping")
	close(n.done)
}

func (n *Node) removeRunWait(h InputName, w *runWait) {
	n.mu.Lock()

	defer n.mu.Unlock()

	i := slices.Index(n.runWaits[h], w)
	n.runWaits[h] = slices.Delete(n.runWaits[h], i, i+1)

	if len(n.runWaits[h]) == 0 {
		delete(n.runWaits, h)
	}
}

// seenPeer remembers a peer that sent a message, with the addresses it has now.
func (n *Node) seenPeer(p *keys.Peer) {
	p.LastSeen = time.Now()

	n.mu.Lock()

	defer n.mu.Unlock()

	n.peers[p.Pk] = p
}

func (n *Node) send(p *keys.Peer, sm SentMsg) (err error) {
	s, err := sm.Serialise()
	if err != nil {
		return fmt.Errorf("serialise message: %w", err)
	}

	ct, err := n.Encrypt(s, p.Pk)
	if err != nil {
		return fmt.Errorf("encrypt message: %w", err)
	}

	select {
	case n.sent <- AddressedMsg{ct, p}:
		return nil
	case <-n.done:
		return errStopped
	}
}

func (n *Node) StoreProgram(pk keys.PK, name string, sig keys.HashSig, b []byte) (err error) {
	if _, err = n.execution.StoreProgram(pk, name, b); err != nil {
		return // maybe we can still continue if this happens
	}

	m := mStore{name, pk, sig, b}

	for _, peer := range n.knownPeers() {
		if err = n.send(peer, m); err != nil {
			return
		}
	}

	return
}

func (n *Node) reply(p *keys.Peer, sm SentMsg) {
	if err := n.send(p, sm); err != nil {
		n.log("Failed to reply to peer\n", p.Pk.Encode(), "\n", err)
	}
}

// handleRun runs a program for a peer.
func (n *Node) handleRun(from *keys.Peer, m mRun) {
	n.log("Running program\n", "PK: ", m.Pk.Encode(), "\n", "Name: ", m.Name)

	result := mRunResult{m.Type, m.Pk, m.Name, sha3.Sum256(m.Input.Encode()), nil}

	switch tin := m.Input.(type) {
	case WebArgs:
		ret, err := n.execution.StartWebProgram(m.Pk, m.Name, tin)
		if err != nil {
			n.log("Failed to run web program\n", err)
			break
		}

		pret := ProgramRets(ret)
		result.Result = &pret
	default:
		n.log("Unknown program type\n", m.Input.Type())
	}

	n.reply(from, result)
}

func PeerFromFindString(find string) (p *keys.Peer, err error) {
	rest, ok := strings.CutPrefix(find, FindStart)
	pks, encodedAddrs, ok2 := strings.Cut(rest, ".")

	if !ok || !ok2 {
		return nil, errors.New("not a valid find string")
	}

	pk, err := keys.DecodePKNoPrefix(pks)
	if err != nil {
		return
	}

	signedAddrs, err := base64.RawURLEncoding.DecodeString(encodedAddrs)
	if err != nil {
		return
	}

	addrs, ok := pk.Verify(signedAddrs)
	if !ok {
		return nil, errors.New("invalid addresses signature")
	}

	mainAddr, altAddrs, err := keys.DecodeAddrs(addrs)
	if err != nil {
		return
	}

	return &keys.Peer{
		Pk: pk,
		MainAddr: mainAddr,
		AltAddrs: altAddrs,
	}, nil
}

// answer passes a peer's result, or nil if it doesn't have one, to a wait that asked for it. It must be called with the node locked.
func (w *runWait) answer(from keys.PK, result *ProgramRets) (ok bool) {
	if _, ok = w.asked[from]; ok {
		delete(w.asked, from)

		w.results <- result
	}

	return
}

// askPeers sends a message to run a program to every peer waited for.
func (n *Node) askPeers(peers []*keys.Peer, m mRun, w *runWait) {
	for _, peer := range peers {
		err := n.send(peer, m)
		if err == nil {
			continue
		}

		n.log("Failed to ask peer to run program\n", peer.Pk.Encode(), "\n", err)
		n.mu.Lock()
		w.answer(peer.Pk, nil)
		n.mu.Unlock()
	}
}

// handleRunResult passes a peer's result to everything waiting for it.
func (n *Node) handleRunResult(from *keys.Peer, m mRunResult) {
	n.mu.Lock()

	defer n.mu.Unlock()

	var expected bool

	for _, w := range n.runWaits[InputName{m.Pk, m.Name, m.InputHash}] {
		expected = w.answer(from.Pk, m.Result) || expected
	}

	if !expected {
		n.log("Received result for unexpected program\n", "PK: ", m.Pk.Encode(), "\n", "Name: ", m.Name)
	}
}

func (n *Node) handleMessage(am AnyMsg) {
	dm, err := am.Deserialise()
	if err != nil {
		n.log("Failed to deserialise message\n", err)
		return
	}

	switch m := dm.(type) {
	case mHi:
		n.log("Received hi message from peer\n", am.From.Pk.Encode(), "\n", am.From.MainAddr)
	case mStore:
		if !m.Pk.VerifyHash(m.Sig, m.Bundled) {
			n.log("Invalid program signature\n", m.Pk.Encode())
			break
		}

		hash, err := n.execution.StoreProgram(m.Pk, m.Name, m.Bundled)
		if err != nil {
			n.log("Failed to store program\n", err)
			break
		}

		// show result was successful
		go n.reply(am.From, mStoreResult{hash})
	case mStoreResult:
		n.log("Program storage successful\n", "Hash: ", hex.EncodeToString(m.Hash[:]))
	case mRun:
		go n.handleRun(am.From, m) // don't make other messages wait for the program
	case mRunResult:
		n.handleRunResult(am.From, m)
	default:
		// any unknown is dropped
		n.log("Unknown message type\n", am.Type, m)
	}
}

func (n *Node) handleReceived(rec EncryptedMsg) {
	msg, err := rec.Decode(n.Kp)
	if err != nil {
		n.log("Failed to decode message\n", err)
		return
	}

	n.seenPeer(msg.From)
	n.handleMessage(msg)
}

// we don't have the program; ask peers for it
func (n *Node) peerRunName(pk keys.PK, name string, ptype ProgramType, input ProgramArgs) (ProgramRets, error) {
	peers := n.knownPeers()
	if len(peers) == 0 {
		return nil, errors.New("no peers to run program")
	}

	w := &runWait{
		asked: make(map[keys.PK]struct{}, len(peers)),
		results: make(chan *ProgramRets, len(peers)),
	}

	for _, peer := range peers {
		w.asked[peer.Pk] = struct{}{}
	}

	h := InputName{pk, name, sha3.Sum256(input.Encode())}

	n.addRunWait(h, w)

	defer n.removeRunWait(h, w)
	go n.askPeers(peers, mRun{ptype, pk, name, input}, w) // the first peer might answer before the last is reached

	timeout := time.After(runTimeout)

	for range peers {
		select {
		case res := <-w.results:
			if res != nil {
				return *res, nil
			}
		case <-timeout:
			return nil, errors.New("timed out waiting for peers to run program")
		case <-n.done:
			return nil, errStopped
		}
	}

	return nil, errors.New("no peers could run the program")
}

func (n *Node) RunWebProgram(pk keys.PK, name string, input WebArgs, useLocal bool) (res WebRets, err error) {
	if useLocal { // testing; to prevent 2 communication servers (from realising they're) using the same execution server
		res, err = n.execution.StartWebProgram(pk, name, input)
		if err == nil {
			return // we have the program!
		}

		fmt.Println("Failed to run web program locally:", err)
	}

	r, err := n.peerRunName(pk, name, WebProgramType, input)
	if err != nil {
		return
	}

	res, ok := r.(WebRets)
	if !ok {
		return WebRets{}, errors.New("invalid program type")
	}

	return res, nil
}

func (n *Node) receive() {
	for {
		select {
		case rec := <-n.received:
			n.handleReceived(rec)
		case <-n.done:
			return
		}
	}
}

func (n *Node) Start() {
	peers := n.knownPeers()

	n.log("Starting\n", "I'm ", n.Pk.Encode(), "\n", "My primary address is ", n.MainAddr, "\n", "I know ", len(peers), " peers")

	// Receiver
	go n.receive()

	for _, peer := range peers {
		n.log("Sending hi message to peer\n", peer.Pk.Encode())

		if err := n.send(peer, mHi{}); err != nil {
			n.log("Failed to send hi message to peer\n", err)
		}
	}
}

package net

import "github.com/Heliodex/coputer/wallflower/keys"

type TestNet struct {
	peers map[keys.Address]*Node // known peers
}

func NewTestNet() Net {
	return &TestNet{
		peers: make(map[keys.Address]*Node),
	}
}

func (n *TestNet) sendToReceiver(addr keys.Address, msg EncryptedMsg) {
	if node, ok := n.peers[addr]; ok {
		node.Receive(msg)
	}
}

func (n *TestNet) receiveFromSender(node *Node) {
	for msg := range node.Sent() {
		n.sendToReceiver(msg.MainAddr, msg.EncryptedMsg) // TestNet only uses main addresses
	}
}

func (n *TestNet) AddNode(node *Node) {
	n.peers[node.MainAddr] = node

	for _, addr := range node.AltAddrs {
		n.peers[addr] = node
	}

	go n.receiveFromSender(node)
}

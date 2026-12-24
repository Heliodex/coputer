package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	gnet "net"
	"os"

	"github.com/Heliodex/coputer/bundle"
	"github.com/Heliodex/coputer/wallflower/keys"
	"github.com/Heliodex/coputer/wallflower/net"
	"github.com/quic-go/quic-go"
)

// The longest message that will be sent or received, which leaves room for a bundle of the largest size that can be stored.
const maxMsgSize = 2 * bundle.MaxUnbundledSize

// NewQuicNet creates a network that communicates with peers over QUIC. The reset key must stay the same when restarting, so that peers with a connection from before the restart are told that it no longer exists.
func NewQuicNet(tlsConf *tls.Config, quicConf *quic.Config, resetKey quic.StatelessResetKey) (n net.Net, err error) {
	server, err := gnet.ListenUDP("udp6", &gnet.UDPAddr{
		Port: PortCommunication,
	})
	if err != nil {
		return nil, fmt.Errorf("start UDP server: %w", err)
	}

	// set environment variable
	if err = os.Setenv("QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING", "true"); err != nil {
		fmt.Println("Failed to set OS environment variable.")
	}

	tr := &quic.Transport{
		Conn: server,
		StatelessResetKey: &resetKey,
	}

	ln, err := tr.Listen(tlsConf, quicConf)
	if err != nil {
		return nil, fmt.Errorf("start QUIC server: %w", err)
	}

	return &QuicNet{
		tr: tr,
		tlsConf: tlsConf,
		quicConf: quicConf,
		listener: ln,
		streams: make(map[keys.Address]*quic.SendStream),
	}, nil
}

func addrToReadable(addr keys.Address) string {
	return gnet.IP(addr[:]).String()
}

type QuicNet struct {
	tr *quic.Transport
	tlsConf *tls.Config
	quicConf *quic.Config
	listener *quic.Listener
	streams map[keys.Address]*quic.SendStream
}

func addrToUdp(addr keys.Address) *gnet.UDPAddr {
	return &gnet.UDPAddr{
		IP: gnet.IP(addr[:]),
		Port: PortCommunication,
	}
}

func (n *QuicNet) dialStream(addr keys.Address) (err error) {
	fmt.Println("Dialing         ", addrToReadable(addr))

	qc, err := n.tr.DialEarly(context.TODO(), addrToUdp(addr), n.tlsConf, n.quicConf)
	if err != nil {
		return fmt.Errorf("dial QUIC connection: %w", err)
	}

	stream, err := qc.OpenUniStream()
	if err != nil {
		qc.CloseWithError(0, "")

		return fmt.Errorf("open QUIC stream: %w", err)
	}

	n.streams[addr] = stream

	return
}

// readMsgs passes the messages of a stream to receive, until the stream ends or receive returns false.
func readMsgs(stream io.Reader, receive func(net.EncryptedMsg) bool) error {
	for {
		var lb [4]byte

		if _, err := io.ReadFull(stream, lb[:]); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("read message length: %w", err)
		}

		l := binary.BigEndian.Uint32(lb[:])
		if l == 0 {
			continue
		}

		if l > maxMsgSize {
			return fmt.Errorf("message of %d bytes is too long", l)
		}

		// we are not, I repeat, NOT, preallocating the memory for the message here, in case some yobo decides to send loads of messages with huge lengths
		var msg bytes.Buffer

		if _, err := io.CopyN(&msg, stream, int64(l)); err != nil {
			return fmt.Errorf("read message: %w", err)
		}

		if !receive(msg.Bytes()) { // send it off!!!!!!!
			return nil
		}
	}
}

func serveConn(qc *quic.Conn, node *net.Node) {
	defer qc.CloseWithError(0, "")

	for {
		stream, err := qc.AcceptUniStream(context.TODO())
		if err != nil {
			fmt.Println("Connection from ", qc.RemoteAddr(), "ended:", err)
			return
		}

		go func() {
			if err := readMsgs(stream, node.Receive); err != nil {
				fmt.Println("Error reading from", qc.RemoteAddr(), ":", err)
				stream.CancelRead(0) // so that the peer finds out, and opens a new stream
			}
		}()
	}
}

func (n *QuicNet) serveToReceiver(node *net.Node) {
	for {
		qc, err := n.listener.Accept(context.TODO())
		if err != nil {
			fmt.Println("Error accepting connections:", err) // only happens once the listener is closed
			return
		}

		fmt.Println("Accepted connection from", qc.RemoteAddr())

		go serveConn(qc, node) // a peer that connects but doesn't open a stream shouldn't hold up the others
	}
}

func sendMsg(stream io.Writer, msg []byte) error {
	msgl := make([]byte, 4+len(msg))

	binary.BigEndian.PutUint32(msgl[:4], uint32(len(msg)))
	copy(msgl[4:], msg)

	_, err := stream.Write(msgl)

	return err
}

func (n *QuicNet) sendTo(addr keys.Address, msg net.EncryptedMsg) (ok bool) {
	stream, ok := n.streams[addr]
	if !ok {
		fmt.Println("No stream for   ", addrToReadable(addr))
		return false // no stream for this address
	}

	fmt.Println("Sending message ", addrToReadable(addr), "(existing)  length", len(msg))

	// send message on existing stream
	if err := sendMsg(stream, msg); err != nil {
		fmt.Println("Stream broken for", addrToReadable(addr), ":", err)
		delete(n.streams, addr) // it'll be dialled again

		return false
	}

	return true
}

func (n *QuicNet) transportFromSender(node *net.Node) {
mainloop:
	for msg := range node.Sent() {
		if len(msg.EncryptedMsg) > maxMsgSize {
			fmt.Println("Message is too long to send", len(msg.EncryptedMsg))
			continue
		}

		fmt.Println("Transporting message", len(msg.EncryptedMsg))

		addrs := append([]keys.Address{msg.MainAddr}, msg.AltAddrs...)

		for _, addr := range addrs {
			if n.sendTo(addr, msg.EncryptedMsg) {
				continue mainloop // found and sent message on existing stream
			}
		}

		for _, addr := range addrs {
			if err := n.dialStream(addr); err != nil {
				fmt.Println("Dialing failed  ", addrToReadable(addr), ":", err)
			} else if n.sendTo(addr, msg.EncryptedMsg) {
				continue mainloop // sent message on newly created stream
			}
		}

		fmt.Println("Failed to send message to any address", addrToReadable(msg.MainAddr))
	}
}

func (n *QuicNet) AddNode(node *net.Node) {
	go n.transportFromSender(node)
	go n.serveToReceiver(node)
}

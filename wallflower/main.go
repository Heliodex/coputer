package main

import (
	"crypto/sha3"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	gnet "net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Heliodex/coputer/bundle"
	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/wallflower/client"
	"github.com/Heliodex/coputer/wallflower/keys"
	"github.com/Heliodex/coputer/wallflower/net"
	"github.com/quic-go/quic-go"
)

type loadedProgram struct {
	Name string
	Bundled []byte
}

// Execution System communicates on port 2505
// Communication System communicates on port 2506 with peers
// Gateway (on this machine only) communicates on port 2507, and hosts on port 2517
// client/management applications (future) communicate on port 2508
const (
	PortExecution = iota + 2505
	PortCommunication
	PortGateway
	PortManagement
)

func gatewayServer(n *net.Node) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{pk}", func(w http.ResponseWriter, r *http.Request) {
		pks := r.PathValue("pk")
		// this is the worst proxy ever; we are just re-encoding everything like 3 times
		pk, err := keys.DecodePKNoPrefix(pks)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to decode public key: %v", err), http.StatusBadRequest)
			return
		}

		programs, err := client.Execution.GetProfile(pk)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to get programs: %v", err), http.StatusInternalServerError)
			return
		}

		fmt.Println("Serving profile for", pk.Encode())
		fmt.Println("Found", len(programs), "programs for", pk.Encode())
		w.WriteHeader(http.StatusOK)

		for _, p := range programs {
			w.Write(append([]byte(p), '\n'))
		}
	})
	mux.HandleFunc("POST /web/{pk}/{name}", func(w http.ResponseWriter, r *http.Request) {
		pks, name := r.PathValue("pk"), r.PathValue("name")

		pk, err := keys.DecodePKNoPrefix(pks)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to decode public key: %v", err), http.StatusBadRequest)
			return
		}

		bodybytes, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to read request body: %v", err), http.StatusBadRequest)
			return
		}

		args, err := DecodeArgs[WebArgs](bodybytes)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to decode request body: %v", err), http.StatusBadRequest)
			return
		}

		rets, err := n.RunWebProgram(pk, name, args, true)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to run web program: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(rets.Encode())
	})
	fmt.Println("Listening for gateway on port", PortGateway)

	if err := http.ListenAndServe(fmt.Sprintf("localhost:%d", PortGateway), mux); err != nil {
		fmt.Println("Failed to start gateway server:", err)
		os.Exit(1)
	}
}

func getKeypair() (kp keys.Keypair) {
	const cosecFile = "cosec"

	b, err := os.ReadFile(cosecFile)
	if err != nil {
		fmt.Printf("Failed to read cosec file %s: %v\n", cosecFile, err)
		fmt.Println("If you don't have a secret key, you can generate one with the `genkeys` command and place it in the cosec file.")
		os.Exit(1)
	}

	sk, err := keys.DecodeSK(strings.TrimSpace(string(b)))
	if err != nil {
		fmt.Println("Invalid secret key in cosec file:", err)
		os.Exit(1)
	}

	if kp, err = keys.KeypairSK(sk); err != nil {
		fmt.Println("Failed to create keypair from secret key:", err)
		os.Exit(1)
	}

	return
}

func dev(path string) {
	kp := getKeypair()
	n := net.NewNode(kp, keys.Address{})

	fmt.Println("Public key", kp.Pk.Encode())
	fmt.Println("Find string", n.FindString())
	fmt.Println("Communication system listening on port", PortCommunication)
	n.Start()

	go gatewayServer(n)
	go watchPath(n, path)

	select {}
}

// readConfigLines reads the non-empty lines of a config file, which doesn't have to exist. The things it lists are only used in messages.
func readConfigLines(path, things string) (lines []string) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Printf("%s file does not exist. No %s will be loaded.\n", path, things)
		return
	}

	if err != nil {
		fmt.Printf("Failed to read %s file: %v\n", path, err)
		os.Exit(1)
	}

	for line := range strings.Lines(string(b)) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}

	if len(lines) == 0 {
		fmt.Printf("%s file is empty. No %s will be loaded.\n", path, things)
	}

	return
}

func getPeers() (peers []*keys.Peer) {
	for _, line := range readConfigLines("peers", "peers") {
		peer, err := net.PeerFromFindString(line)
		if err != nil {
			fmt.Printf("Failed to parse peer from line %q: %v\n", line, err)
			continue
		}

		fmt.Println("Found peer", peer.Pk.Encode())

		peers = append(peers, peer)
	}

	return
}

// programName returns the name of the program in a directory, even if the path to it is something like "."
func programName(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	return filepath.Base(path)
}

func getPrograms() (programs []loadedProgram) {
	for _, path := range readConfigLines("programs", "programs") {
		name := programName(path)

		b, err := bundle.Bundle(path)
		if err != nil {
			fmt.Printf("Failed to bundle program %s: %v\n", name, err)
			continue
		}

		programs = append(programs, loadedProgram{name, b})
	}

	return
}

// IPv6 supremacy
func getPublicIPs() (ips []gnet.IP, err error) {
	addrs, err := gnet.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("get interface addresses: %v", err)
	}

	for _, addr := range addrs {
		ipnet, ok := addr.(*gnet.IPNet)
		if !ok {
			continue
		}

		ip := ipnet.IP
		if ip.To4() != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			continue // we only listen on IPv6, so peers couldn't reach any others
		}

		ips = append(ips, ip)
	}

	return
}

func getAddrs() (addrs []keys.Address) {
	ips, err := getPublicIPs()
	if err != nil {
		fmt.Println("Failed to get public IP addresses:", err)
		os.Exit(1)
	}

	if len(ips) == 0 {
		fmt.Println("No public IP addresses found.")
		fmt.Println("Make sure you are connected to an IPv6 network.")
		os.Exit(1)
	}

	addrs = make([]keys.Address, len(ips))

	for i, ip := range ips {
		addrs[i] = keys.Address([]byte(ip)) // that or [keys.AddressLen]byte(ip)
	}

	return
}

func start() {
	kp := getKeypair()
	addrs := getAddrs()
	peers := getPeers()
	programs := getPrograms()

	// generate local IP address
	// lip, err := gnet.ResolveIPAddr("ip6", "::1")
	// if err != nil {
	// 	fmt.Println("Failed to resolve local IP address:", err)
	// 	os.Exit(1)
	// }

	// make a self-signed TLS certificate
	tlsCert, err := kp.Sk.TLS()
	if err != nil {
		fmt.Println("Failed to create TLS certificate:", err)
		os.Exit(1)
	}

	quicConf := &quic.Config{
		Versions: []quic.Version{quic.Version2},
		Allow0RTT: true,
		KeepAlivePeriod: 15 * time.Second,
		HandshakeIdleTimeout: time.Second, // just 4 speed
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		NextProtos: []string{"quic"},
		MinVersion: tls.VersionTLS13,
		InsecureSkipVerify: true, // "tls: failed to verify certificate: x509: certificate signed by unknown authority"
		// i've been in TLS hell for long enough today
	}

	resetKey := sha3.Sum256(append([]byte("stateless reset"), kp.Sk[:]...))

	qnet, err := NewQuicNet(tlsConf, quicConf, resetKey)
	if err != nil {
		fmt.Println("Failed to create QUIC network:", err)
		os.Exit(1)
	}

	n := net.NewNode(kp, addrs[0], addrs[1:]...)

	for _, peer := range peers {
		n.AddPeer(peer)
	}

	fmt.Println("Public key", kp.Pk.Encode())
	fmt.Println(len(addrs), "public network addresses found")

	for _, addr := range addrs {
		fmt.Println("    ", gnet.IP(addr[:]).String())
	}

	fmt.Println("Find string", n.FindString())
	fmt.Println("Communication system listening on port", PortCommunication)
	qnet.AddNode(n)
	n.Start()

	go gatewayServer(n)

	for _, prog := range programs {
		fmt.Printf("Loading program %s (%d bytes)...\n", prog.Name, len(prog.Bundled))

		if err := n.StoreProgram(kp.Pk, prog.Name, kp.Sk.SignHash(prog.Bundled), prog.Bundled); err != nil {
			fmt.Printf("Failed to store program %s: %v\n", prog.Name, err)
			continue
		}

		fmt.Printf("Stored program %s (%d bytes)\n", prog.Name, len(prog.Bundled))
	}

	select {}
}

func main() {
	if len(os.Args) <= 1 {
		fmt.Println("Usage: <command>")
		fmt.Println("Available commands: genkeys, start, dev")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "genkeys":
		fmultiple := flag.Bool("m", false, "Generate multiple keypairs")
		fthreads := flag.Int("t", runtime.NumCPU(), "Number of threads to use for key generation")

		flag.CommandLine.Parse(os.Args[2:])

		multiple, threads := *fmultiple, *fthreads

		if threads < 1 {
			fmt.Println("At least 1 thread is needed to generate keys.")
			os.Exit(1)
		}

		fmt.Printf("Using %d-threaded key generation.\n", threads)

		if multiple {
			fmt.Println("Generating keypairs...")

			start := time.Now()
			found := keys.GenerateKeys(threads)

			for k := range found {
				fmt.Println("Keypair generated in", time.Since(start))

				start = time.Now()

				fmt.Println("Public key:", k.Pk.Encode())
				fmt.Println("Secret key:", k.Sk.Encode())
			}

			return
		}

		fmt.Println("Generating keypair...")

		start := time.Now()
		found := keys.GenerateKeys(threads)
		kp := <-found

		fmt.Println("Keypair generated in", time.Since(start))
		fmt.Println("Public key:", kp.Pk.Encode())
		fmt.Println("Secret key:", kp.Sk.Encode())
		fmt.Println("Share your public key or find string with others to connect to your node.")
		fmt.Println("DO NOT SHARE YOUR SECRET KEY WITH ANYONE!")
	case "start":
		fmt.Println("Starting Wallflower...")
		start()
	case "dev":
		if len(os.Args) < 3 {
			fmt.Println("Usage: dev <filepath>")
			os.Exit(1)
		}

		path := os.Args[2]

		fmt.Println("Starting Wallflower in development mode...")
		dev(path)
	default:
		fmt.Printf("Unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}
}

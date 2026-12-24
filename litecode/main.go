package main

import (
	"fmt"
	"net/http"
	"os"
)

// Only for the communication server on this machine. Anyone who can reach this can store programs with any public key, as it's the communication server that checks signatures.
const addr = "localhost:2505"

func main() {
	fmt.Println("Listening on", addr)

	if err := http.ListenAndServe(addr, newServer().handler()); err != nil {
		fmt.Println("Failed to start server:", err)
		os.Exit(1)
	}
}

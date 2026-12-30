// Package client communicates with the servers that hold and run programs: the execution server, or the communication server, which has the same API and asks peers when it doesn't have a program.
package client

import (
	"bytes"
	"crypto/sha3"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	. "github.com/Heliodex/coputer/litecode/types"

	"github.com/Heliodex/coputer/wallflower/keys"
)

// Client is a client for a server, with a name to use in errors.
type Client struct {
	Addr, Name string
}

var (
	// Execution is the execution server on this machine.
	Execution = Client{
		Addr: "http://localhost:2505",
		Name: "execution",
	}
	// Communication is the communication server on this machine.
	Communication = Client{
		Addr: "http://localhost:2507",
		Name: "communication",
	}
)

func (c Client) badStatus(status int, body []byte) error {
	return fmt.Errorf("bad status from %s server: %d %s, %s", c.Name, status, http.StatusText(status), bytes.TrimSpace(body))
}

// do sends a request, and returns the response's status and body.
func (c Client) do(method, path string, body []byte) (status int, b []byte, err error) {
	req, err := http.NewRequest(method, c.Addr+path, bytes.NewReader(body))
	if err != nil {
		return
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}

	defer res.Body.Close()

	if b, err = io.ReadAll(res.Body); err != nil {
		return 0, nil, fmt.Errorf("read response body: %w", err)
	}

	return res.StatusCode, b, nil
}

// GetProfile returns the names of the programs stored for a public key.
func (c Client) GetProfile(pk keys.PK) (programs []string, err error) {
	status, b, err := c.do(http.MethodGet, "/"+pk.EncodeNoPrefix(), nil)
	if err != nil {
		return nil, fmt.Errorf("get programs: %w", err)
	}

	if status == http.StatusNotFound {
		return nil, nil // nothing stored for them yet
	}

	if status != http.StatusOK {
		return nil, fmt.Errorf("get programs: %w", c.badStatus(status, b))
	}

	return strings.FieldsFunc(string(b), func(r rune) bool {
		return r == '\n'
	}), nil
}

func programPath(pk keys.PK, name string) string {
	return "/" + pk.EncodeNoPrefix() + "/" + url.PathEscape(name)
}

// StartWebProgram runs a web program and returns its response.
func (c Client) StartWebProgram(pk keys.PK, name string, args WebArgs) (rets WebRets, err error) {
	status, b, err := c.do(http.MethodPost, "/web"+programPath(pk, name), args.Encode())
	if err != nil {
		return {}, fmt.Errorf("start web program: %w", err)
	}

	if status != http.StatusOK {
		return {}, fmt.Errorf("start web program: %w", c.badStatus(status, b))
	}

	if rets, err = DecodeRets[WebRets](b); err != nil {
		return {}, fmt.Errorf("start web program: decode response body: %w", err)
	}

	return
}

// StoreProgram stores a bundled program and returns its hash. Storing a program that is already stored is not an error.
func (c Client) StoreProgram(pk keys.PK, name string, b []byte) (hash [32]byte, err error) {
	status, body, err := c.do(http.MethodPut, "/store"+programPath(pk, name), b)
	if err != nil {
		return {}, fmt.Errorf("store program: %w", err)
	}

	switch status {
	case http.StatusOK, http.StatusCreated, http.StatusConflict:
		return sha3.Sum256(b), nil
	}

	return {}, fmt.Errorf("store program: %w", c.badStatus(status, body))
}

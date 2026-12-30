package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

type (
	// WebArgsUrl represents a parsed URL and its properties.
	WebArgsUrl struct {
		Rawpath string `json:"rawpath"`
		Path string `json:"path"`
		Rawquery string `json:"rawquery"`
		Query map[string][]string `json:"query"`
	}

	// WebArgs stores the arguments passed to a web program.
	WebArgs struct {
		Url WebArgsUrl `json:"url"`
		Method string `json:"method"`
		Headers map[string]string `json:"headers"`
		Body []byte `json:"body"`
	}

	// WebRets stores the response returned from a web program.
	WebRets struct {
		StatusCode int `json:"statuscode"`
		// StatusMessage string            `json:"statusmessage"` // removed 3 now
		Headers map[string]string `json:"headers"`
		Body []byte `json:"body"`
	}
)

func (a WebArgs) Encode() []byte {
	b, _ := json.Marshal(a)

	return b
}

// Type returns WebProgramType.
func (WebArgs) Type() ProgramType {
	return WebProgramType
}

func (r WebRets) Encode() []byte {
	b, _ := json.Marshal(r)

	return b
}

func (r WebRets) Equal(r2 WebRets) (err error) {
	if r.StatusCode != r2.StatusCode {
		err = fmt.Errorf("Expected StatusCode %d, got %d", r.StatusCode, r2.StatusCode)
	}

	if !maps.Equal(r.Headers, r2.Headers) {
		err = errors.Join(err, fmt.Errorf("Expected Headers %v, got %v", r.Headers, r2.Headers))
	}

	if !slices.Equal(r.Body, r2.Body) {
		err = errors.Join(err, fmt.Errorf("Expected Body %q, got %q", string(r.Body), string(r2.Body)))
	}

	return
}

// Type returns WebProgramType.
func (WebRets) Type() ProgramType {
	return WebProgramType
}

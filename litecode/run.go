package main

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/Heliodex/coputer/bundle"
	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/litecode/vm"
	"github.com/Heliodex/coputer/litecode/vm/compile"
)

// Programs are cancelled if they run for longer than this. Wallflower waits for a little longer than it for other peers to run programs.
const runTimeout = 5 * time.Second

var errTimeout = errors.New("program took too long to run")

func startWeb(v Val) (rets WebRets, err error) {
	t, ok := AsTable(v)
	if !ok {
		return WebRets{}, errors.New("web program did not return a table")
	}

	// ahh, error checking beauty
	var tstatuscode float64

	if statuscode := t.GetHash(Str("statuscode")); IsNil(statuscode) {
		tstatuscode = 200
	} else if tstatuscode, ok = AsNum(statuscode); !ok {
		return WebRets{}, errors.New("return statuscode, if provided, must be a number")
	}

	rets.StatusCode = int(tstatuscode)

	if rets.StatusCode < 100 || rets.StatusCode > 599 {
		return WebRets{}, errors.New("return statuscode, if provided, must be between 100 and 599")
	}

	if headers := t.GetHash(Str("headers")); !IsNil(headers) {
		theaders, ok := AsTable(headers)
		if !ok {
			return WebRets{}, errors.New("return headers, if provided, must be a table")
		}

		rets.Headers = make(map[string]string, len(theaders.Hash))

		// we don't have to care about the list content, but we will here
		for k, v := range theaders.Iter() {
			if tk, ok := AsString(k); !ok {
				return WebRets{}, errors.New("header keys must be strings")
			} else if tv, ok := AsString(v); !ok {
				return WebRets{}, errors.New("header values must be strings")
			} else {
				rets.Headers[tk] = tv
			}
		}
	}

	if body := t.GetHash(Str("body")); !IsNil(body) {
		tbody, ok := AsBuffer(body)
		if !ok {
			return WebRets{}, errors.New("return body, if provided, must be a buffer")
		}

		rets.Body = *tbody
	} else { // default to status message if no body
		if rets.Headers == nil {
			rets.Headers = make(map[string]string, 1)
		}

		rets.Headers["content-type"] = "text/plain; charset=utf-8"
		sm := http.StatusText(rets.StatusCode)

		if sm == "" {
			sm = fmt.Sprintf("Error %d", rets.StatusCode)
		}

		rets.Body = []byte(sm)
	}

	return
}

func Start(c Compiler, hash string, args ProgramArgs) (output ProgramRets, err error) {
	p, err := compile.Compile(c, filepath.Join(bundle.ProgramsDir, hash, bundle.Entrypoint))
	if err != nil {
		return
	}

	co, cancel := vm.Load(p, nil, args)
	timer := time.AfterFunc(runTimeout, cancel)
	r, err := co.Resume()

	if !timer.Stop() {
		return nil, errTimeout
	}

	if err != nil {
		return
	}

	if len(r) != 1 {
		return nil, errors.New("program did not return a single value")
	}

	switch ret := r[0]; args.Type() {
	case TestProgramType:
		return nil, errors.New("test program type not supported in this context")
	case WebProgramType:
		return startWeb(ret)
	}

	return nil, errors.New("unknown program type")
}

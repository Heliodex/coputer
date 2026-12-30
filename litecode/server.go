package main

import (
	"crypto/sha3"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/Heliodex/coputer/bundle"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/litecode/vm/compile"
)

type (
	// run identifies a program run by the hashes of the program and its input. Everything's deterministic, so the same run always has the same result.
	run struct {
		program, input [32]byte
	}

	runResult struct {
		rets []byte
		err error
	}

	server struct {
		compiler Compiler
		namesMu sync.RWMutex // guards the files in NamesDir
		resultsMu sync.Mutex // guards the below
		results map[run]runResult
	}
)

const NamesDir = bundle.DataDir + "/names"

// 9-9-9-9-9, public key doesn't really need to be decoded so
var pkPattern = regexp.MustCompile("^[0-9a-z]{9}(-[0-9a-z]{9}){4}$")

func checkPK(w http.ResponseWriter, pk string) bool {
	if !pkPattern.MatchString(pk) {
		http.Error(w, "Invalid public key", http.StatusBadRequest)
		return false
	}

	return true
}

// checkName checks a public key and program name, which come from other peers and will be used as a file path. It returns the path.
func checkName(w http.ResponseWriter, r *http.Request) (path string, ok bool) {
	pk, name := r.PathValue("pk"), r.PathValue("name")
	if !checkPK(w, pk) {
		return
	}

	if name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) || strings.ContainsFunc(name, unicode.IsControl) {
		http.Error(w, "Invalid program name", http.StatusBadRequest)
		return
	}

	return filepath.Join(NamesDir, pk, name), true
}

func newServer() *server {
	return {
		compiler: compile.MakeCompiler(1),
		results: make(map[run]runResult),
	}
}

func (s *server) cachedResult(k run) (res runResult, ok bool) {
	s.resultsMu.Lock()

	defer s.resultsMu.Unlock()

	res, ok = s.results[k]

	return
}

// findProgram finds the hash of the stored program that a request is for.
func (s *server) findProgram(w http.ResponseWriter, r *http.Request) (hash [32]byte, ok bool) {
	path, ok := checkName(w, r)
	if !ok {
		return
	}

	s.namesMu.RLock()

	b, err := os.ReadFile(path)

	s.namesMu.RUnlock()

	if errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "Program not found", http.StatusNotFound)
		return hash, false
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return hash, false
	}

	if len(b) != len(hash) {
		http.Error(w, "Invalid stored hash", http.StatusInternalServerError)
		return hash, false
	}

	if !bundle.BundleStored(hex.EncodeToString(b)) {
		http.Error(w, "Program not found", http.StatusNotFound)
		return hash, false
	}

	return [32]byte(b), true
}

func (*server) profile(w http.ResponseWriter, r *http.Request) {
	pk := r.PathValue("pk")
	if !checkPK(w, pk) {
		return
	}

	names, err := os.ReadDir(filepath.Join(NamesDir, pk))
	if errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "No programs found", http.StatusNotFound)
		return
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	for _, f := range names {
		io.WriteString(w, f.Name()+"\n")
	}
}

// result returns the result of a run, only running the program if it hasn't been already.
func (s *server) result(k run, args ProgramArgs) (res runResult) {
	res, ok := s.cachedResult(k)
	if ok {
		return
	}

	output, err := Start(s.compiler, hex.EncodeToString(k.program[:]), args)
	if errors.Is(err, errTimeout) {
		return {
			err: err,
		} // depends on how busy this machine is, so it might work next time
	}

	if err != nil {
		res.err = err
	} else {
		res.rets = output.Encode()
	}

	s.resultsMu.Lock()

	defer s.resultsMu.Unlock()

	s.results[k] = res

	return
}

func (s *server) runWeb(w http.ResponseWriter, r *http.Request) {
	hash, ok := s.findProgram(w, r)
	if !ok {
		return
	}

	input, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// decode input as json
	args, err := DecodeArgs[WebArgs](input)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	res := s.result({
		program: hash,
		input: sha3.Sum256(input),
	}, args) // let's hope it's canonical
	if res.err != nil {
		http.Error(w, res.err.Error(), http.StatusBadRequest)
		return
	}

	w.Write(res.rets)
}

func (s *server) setName(path string, hash [32]byte) error {
	s.namesMu.Lock()

	defer s.namesMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, hash[:], 0o644)
}

// store program (bundled version)
func (s *server) store(w http.ResponseWriter, r *http.Request) {
	path, ok := checkName(w, r)
	if !ok {
		return
	}

	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	hash := sha3.Sum256(data)
	stored := bundle.BundleStored(hex.EncodeToString(hash[:]))

	if _, err = bundle.UnbundleToDir(data); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// only name the program once it's known to be valid, so the name never stops working
	if err = s.setName(path, hash); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if stored {
		http.Error(w, "Program already exists", http.StatusConflict)
		return
	}

	w.WriteHeader(http.StatusCreated)
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("PUT /store/{pk}/{name}", s.store)
	mux.HandleFunc("GET /{pk}", s.profile)
	mux.HandleFunc("GET /{pk}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.findProgram(w, r)
	})
	mux.HandleFunc("POST /web/{pk}/{name}", s.runWeb)

	return mux
}

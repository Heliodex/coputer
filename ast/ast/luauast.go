package ast

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
)

func transformAst(in []byte) []byte {
	return bytes.ReplaceAll(in, []byte(`"value":Infinity`), []byte(`"value":"Infinity"`))
}

func LuauAst(path string) (out []byte, err error) {
	cmd := exec.Command("luau-ast", path)

	out, err = cmd.Output()
	if err != nil {
		return
	}

	return transformAst(out), nil
}

func LuauAstInput(source []byte) (out []byte, err error) {
	tempfile, err := os.CreateTemp("", "luau-ast-*.luau")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}

	defer os.Remove(tempfile.Name())

	if _, err = tempfile.Write(source); err != nil {
		return nil, fmt.Errorf("write to temp file: %w", err)
	}

	if err = tempfile.Close(); err != nil {
		return nil, fmt.Errorf("close temp file: %w", err)
	}

	return LuauAst(tempfile.Name())
}

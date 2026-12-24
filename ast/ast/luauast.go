package ast

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func transformAst(in []byte) []byte {
	return bytes.ReplaceAll(in, []byte(`"value":Infinity`), []byte(`"value":"Infinity"`))
}

func LuauAst(path string) (out []byte, err error) {
	cmd := exec.Command("luau-ast", path)

	if out, err = cmd.Output(); err != nil {
		// luau-ast explains what went wrong on stderr
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) > 0 {
			return nil, fmt.Errorf("luau-ast: %w: %s", err, bytes.TrimSpace(exitErr.Stderr))
		}

		return nil, fmt.Errorf("luau-ast: %w", err)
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

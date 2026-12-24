package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Heliodex/coputer/ast/ast"
)

const LuauExt = ".luau"

// format converts Luau source to its AST and back.
func format(content []byte) (string, error) {
	out, err := ast.LuauAstInput(content)
	if err != nil {
		return "", fmt.Errorf("convert to Luau AST: %w", err)
	}

	tree, err := ast.DecodeAST(out)
	if err != nil {
		return "", fmt.Errorf("decode AST: %w", err)
	}

	source, err := tree.Source(string(content))
	if err != nil {
		return "", fmt.Errorf("encode AST: %w", err)
	}

	return source, nil
}

func formatFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}

	return format(content)
}

// cmdDir formats each .luau file directly inside a directory in place, carrying on past files that fail.
func cmdDir(path string) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("read directory: %w", err)
	}

	var errs []error

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != LuauExt {
			continue
		}

		file := filepath.Join(path, entry.Name())

		fmt.Println("Processing file", file)

		source, err := formatFile(file)
		if err == nil {
			err = os.WriteFile(file, []byte(source), 0o644)
		}

		if err != nil {
			errs = append(errs, fmt.Errorf("process %s: %w", file, err))
		}
	}

	return errors.Join(errs...)
}

func printSource(source string) error {
	if _, err := fmt.Print(source); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}

func cmdFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("get file stat: %w", err)
	}

	if info.IsDir() {
		return errors.New("provided path is a directory, use 'dir' command instead")
	}

	if filepath.Ext(path) != LuauExt {
		return errors.New("file is not a .luau file")
	}

	source, err := formatFile(path)
	if err != nil {
		return fmt.Errorf("process file: %w", err)
	}

	return printSource(source)
}

func cmdInput() error {
	content, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}

	source, err := format(content)
	if err != nil {
		return err
	}

	return printSource(source)
}

func run(args []string) error {
	const commands = "available commands: file <path>, dir <path>, input"

	switch {
	case len(args) == 0:
		return errors.New("no command given, " + commands)
	case args[0] == "input":
		return cmdInput()
	case args[0] != "file" && args[0] != "dir":
		return fmt.Errorf("unknown command %s, %s", args[0], commands)
	case len(args) < 2:
		return fmt.Errorf("%s needs a path", args[0])
	case args[0] == "file":
		return cmdFile(args[1])
	}

	return cmdDir(args[1])
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

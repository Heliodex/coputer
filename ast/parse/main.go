package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// LuauExt is the extension of the Luau source files the formatter handles.
const LuauExt = ".luau"

// semicolonsOnOneLine, set by -compat, writes the separators of a table that is on one line as semicolons, so it stays on one line.
var semicolonsOnOneLine bool

// parseErrors renders the parser's errors as one error listing each failure.
func parseErrors(errs []ParseError) error {
	var b strings.Builder

	b.WriteString("parse failed with errors:")

	for _, err := range errs {
		fmt.Fprintf(&b, "\n- %s at %s", err.Message, err.Location)
	}

	return errors.New(b.String())
}

// formatSource formats Luau source, returning its formatted form.
func formatSource(src string) (string, error) {
	// the formatter marks newlines in raw strings with a byte that is never valid UTF-8, so the source must be valid UTF-8 for that byte to be unambiguous
	if !utf8.ValidString(src) {
		return "", errors.New("source is not valid UTF-8")
	}

	ok, res := Parse(src, Options{
		SemicolonsOnOneLine: semicolonsOnOneLine,
	})
	if !ok {
		return "", parseErrors(res.Errors)
	}

	return formatAST(res).Root.Source(), nil
}

// formatFile reads and formats the .luau file at path, returning its formatted source, which ends with a newline, along with the original content.
func formatFile(path string) (formatted, original string, err error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("read file: %w", err)
	}

	formatted, err = formatSource(string(content))
	if err != nil {
		return "", "", err
	}

	return formatted + "\n", string(content), nil
}

// plural renders a count with its noun, adding an s to the noun for any count but one.
func plural(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, noun)
	}

	return fmt.Sprintf("%d %ss", count, noun)
}

// printFormattedFile prints the formatted source of the .luau file at path.
func printFormattedFile(path string) error {
	formatted, _, err := formatFile(path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if _, err := fmt.Print(formatted); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}

// usage prints how to use the formatter.
func usage() {
	fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [-w] [-compat] [path]\n\nFormat Luau source read from stdin, or the .luau file at path.\nWith -w, write the result back in place instead of printing it. When path is a directory, format every .luau file inside it, in its subdirectories too.\nWith -compat, code from less strict formatters is migrated with small diffs: the commas of a table on one line are written as semicolons, an and or or chain of two or more operators that is already on several lines gets a leading true or false and is split, and a union or intersection that is over several lines is split with a leading | or &.\n\n", filepath.Base(os.Args[0]))
	flag.PrintDefaults()
}

// writeBackup writes content to a new file next to the file at path, returning the path of the new file.
func writeBackup(path, content string) (backup string, err error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.bak")
	if err != nil {
		return "", err
	}

	_, err = f.WriteString(content)

	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())

		return "", err
	}

	return f.Name(), nil
}

// replaceContent writes content over the file at path, which holds original. The file is written in place, so its permissions, owner and links survive, and original is kept in a backup until the write succeeds, so a write that fails halfway doesn't lose it.
func replaceContent(path, original, content string) error {
	backup, err := writeBackup(path, original)
	if err != nil {
		return fmt.Errorf("back up file: %w", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		if restoreErr := os.WriteFile(path, []byte(original), 0o644); restoreErr != nil {
			return fmt.Errorf("write file: %w (original kept in %s)", err, backup)
		}

		return errors.Join(fmt.Errorf("write file: %w", err), os.Remove(backup))
	}

	if err := os.Remove(backup); err != nil {
		return fmt.Errorf("remove backup: %w", err)
	}

	return nil
}

// writeFormattedFile formats the .luau file at path in place, reporting whether it changed, and leaving a file that already matches untouched so its timestamp and permissions survive.
func writeFormattedFile(path string) (bool, error) {
	formatted, original, err := formatFile(path)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}

	if formatted == original {
		return false, nil
	}

	if err := replaceContent(path, original, formatted); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}

	return true, nil
}

// formatDir writes the formatted version of every .luau file inside dir, including those in its subdirectories, carrying on past files that fail so one bad file doesn't hold up the rest. It returns the number of files changed and an error listing every failure.
func formatDir(dir string) (int, error) {
	var (
		changed int
		errs []error
	)

	// WalkDir doesn't follow a link, even when it is the directory to walk
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return 0, fmt.Errorf("resolve directory: %w", err)
	}

	if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)

			return nil
		}

		if entry.IsDir() || filepath.Ext(entry.Name()) != LuauExt {
			return nil
		}

		wrote, err := writeFormattedFile(path)
		if err != nil {
			errs = append(errs, err)

			return nil
		}

		if wrote {
			changed++
		}

		return nil
	}); err != nil {
		errs = append(errs, fmt.Errorf("walk directory: %w", err))
	}

	return changed, errors.Join(errs...)
}

// formatPath formats the .luau file at path, or every .luau file inside it, in its subdirectories too, when it is a directory.
func formatPath(path string, write bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("get file info: %w", err)
	}

	if info.IsDir() {
		if !write {
			return errors.New("can't print a directory, pass -w to format its files in place")
		}

		formatted, err := formatDir(path)
		if formatted > 0 {
			fmt.Printf("formatted %s in %s\n", plural(formatted, "file"), path)
		}

		return err
	}

	if filepath.Ext(path) != LuauExt {
		return fmt.Errorf("%s is not a %s file", path, LuauExt)
	}

	if write {
		_, err := writeFormattedFile(path)

		return err
	}

	return printFormattedFile(path)
}

// run formats the source read from stdin, or the paths given on the command line.
func run(paths []string, write bool) error {
	if len(paths) > 1 {
		return errors.New("expected at most one file or directory")
	}

	if len(paths) == 0 {
		if write {
			return errors.New("-w needs a file or directory to write to")
		}

		content, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("read stdin: %w", err)
		}

		formatted, err := formatSource(string(content))
		if err != nil {
			return err
		}

		if _, err := fmt.Println(formatted); err != nil {
			return fmt.Errorf("write output: %w", err)
		}

		return nil
	}

	return formatPath(paths[0], write)
}

// main formats the Luau source read from stdin and writes it to stdout, or formats the files given with -w in place.
func main() {
	write := flag.Bool("w", false, "write formatted files in place instead of printing them")
	compat := flag.Bool("compat", false, "migrate code from less strict formatters with small diffs: semicolons for tables on one line, leading true or false for multi-line and/or chains, and leading | or & for multi-line unions and intersections")
	flag.Usage = usage

	flag.Parse()

	semicolonsOnOneLine = *compat
	splitMultilineLogical = *compat
	splitMultilineTypes = *compat

	if err := run(flag.Args(), *write); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

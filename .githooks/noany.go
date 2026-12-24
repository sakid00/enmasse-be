package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type goFile struct {
	path  string
	all   bool
	lines map[int]bool
}

func main() {
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		fail(err)
	}
	if err := os.Chdir(strings.TrimSpace(root)); err != nil {
		fail(err)
	}
	files, err := changedGoFiles()
	if err != nil {
		fail(err)
	}
	fset := token.NewFileSet()
	var issues []string
	for _, file := range files {
		found, err := checkFile(fset, file)
		if err != nil {
			fail(fmt.Errorf("%s: %w", file.path, err))
		}
		issues = append(issues, found...)
	}
	if len(issues) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "name the concrete type; any and interface{} are forbidden on new code")
	for _, issue := range issues {
		fmt.Fprintln(os.Stderr, issue)
	}
	os.Exit(1)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "noany: %v\n", err)
	os.Exit(1)
}

func changedGoFiles() ([]goFile, error) {
	base := strings.TrimSpace(os.Getenv("NOANY_BASE"))
	if base == "" {
		base = "HEAD"
	}
	listed, err := git("diff", "--name-only", "--diff-filter=ACMR", base, "--", "*.go")
	if err != nil {
		return nil, err
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	var files []goFile
	for _, path := range splitLines(listed) {
		diff, err := git("diff", "-U0", base, "--", path)
		if err != nil {
			return nil, err
		}
		files = append(files, goFile{path: path, lines: addedLines(diff)})
	}
	for _, path := range splitLines(untracked) {
		files = append(files, goFile{path: path, all: true})
	}
	return files, nil
}

func checkFile(fset *token.FileSet, file goFile) ([]string, error) {
	src, err := os.ReadFile(file.path)
	if err != nil {
		return nil, err
	}
	if generated(src) {
		return nil, nil
	}
	parsed, err := parser.ParseFile(fset, file.path, src, 0)
	if err != nil {
		return nil, err
	}
	allowedIdent := map[*ast.Ident]bool{}
	allowedIface := map[*ast.InterfaceType]bool{}
	var issues []string
	report := func(pos token.Pos, kind string) {
		position := fset.Position(pos)
		if !file.all && !file.lines[position.Line] {
			return
		}
		issues = append(issues, fmt.Sprintf("%s:%d:%d: %s", position.Filename, position.Line, position.Column, kind))
	}
	ast.Inspect(parsed, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncType:
			markConstraints(n.TypeParams, allowedIdent, allowedIface)
		case *ast.TypeSpec:
			markConstraints(n.TypeParams, allowedIdent, allowedIface)
		case *ast.Ident:
			if n.Name == "any" && !allowedIdent[n] {
				report(n.Pos(), "any")
			}
		case *ast.InterfaceType:
			if !allowedIface[n] && (n.Methods == nil || len(n.Methods.List) == 0) {
				report(n.Pos(), "interface{}")
			}
		}
		return true
	})
	return issues, nil
}

func markConstraints(list *ast.FieldList, idents map[*ast.Ident]bool, ifaces map[*ast.InterfaceType]bool) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		switch t := field.Type.(type) {
		case *ast.Ident:
			if t.Name == "any" {
				idents[t] = true
			}
		case *ast.InterfaceType:
			if t.Methods == nil || len(t.Methods.List) == 0 {
				ifaces[t] = true
			}
		}
	}
}

func addedLines(diff string) map[int]bool {
	added := map[int]bool{}
	next := 0
	inHunk := false
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "@@") {
			start, ok := newStart(line)
			inHunk = ok
			next = start
			continue
		}
		if !inHunk {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			added[next] = true
			next++
		case strings.HasPrefix(line, "-"):
		default:
			next++
		}
	}
	return added
}

func newStart(hunk string) (int, bool) {
	for _, field := range strings.Fields(hunk) {
		if !strings.HasPrefix(field, "+") {
			continue
		}
		n := strings.TrimPrefix(field, "+")
		n, _, _ = strings.Cut(n, ",")
		v, err := strconv.Atoi(n)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	return 0, false
}

func generated(src []byte) bool {
	head := src
	if len(head) > 4096 {
		head = head[:4096]
	}
	text := string(head)
	return strings.Contains(text, "Code generated") && strings.Contains(text, "DO NOT EDIT")
}

func splitLines(text string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

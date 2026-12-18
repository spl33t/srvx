package sshcmd

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSSHConnectionsBelongToSSHCommand(t *testing.T) {
	root := filepath.Clean("../..")
	files := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (entry.Name() == "dist" || strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		tree, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		files++
		for _, spec := range tree.Imports {
			name, _ := strconv.Unquote(spec.Path.Value)
			if strings.HasSuffix(name, "/internal/ssh") || (name == "golang.org/x/crypto/ssh" && filepath.Dir(path) != filepath.Join(root, "commands", "ssh")) {
				t.Errorf("%s bypasses commands/ssh with import %s", path, name)
			}
			if filepath.Dir(path) == filepath.Join(root, "commands", "ssh") && name == "os/exec" {
				t.Errorf("%s reintroduces an external executable into native SSH", path)
			}
		}
		if filepath.Dir(path) == filepath.Join(root, "commands", "ssh") {
			return nil
		}
		ast.Inspect(tree, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "Command" && selector.Sel.Name != "CommandContext" {
				return true
			}
			owner, ok := selector.X.(*ast.Ident)
			if !ok || owner.Name != "exec" {
				return true
			}
			index := 0
			if selector.Sel.Name == "CommandContext" {
				index = 1
			}
			if len(call.Args) > index {
				if literal, ok := call.Args[index].(*ast.BasicLit); ok {
					program, _ := strconv.Unquote(literal.Value)
					switch strings.ToLower(filepath.Base(program)) {
					case "ssh", "ssh.exe", "scp", "scp.exe", "sftp", "sftp.exe":
						t.Errorf("%s launches %s directly; use commands/ssh", path, program)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 10 {
		t.Fatalf("architecture check did not scan the source tree: %d files", files)
	}
}

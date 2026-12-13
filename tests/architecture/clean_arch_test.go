package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "github.com/Davidjc13/OpenGameHUB/"

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !st.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root (go.mod not found)")
		}
		dir = parent
	}
}

func collectImports(t *testing.T, dir string) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	results := make(map[string][]string)

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		f, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", path, parseErr)
		}
		var imports []string
		for _, imp := range f.Imports {
			unquoted, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import %s in %s: %v", imp.Path.Value, path, err)
			}
			imports = append(imports, unquoted)
		}
		results[path] = imports
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return results
}

// isStdlibImport returns true when an import path belongs to the Go standard library
// (first path element contains no dot).
func isStdlibImport(imp string) bool {
	if imp == "" {
		return false
	}
	firstSeg := imp
	if idx := strings.IndexByte(imp, '/'); idx >= 0 {
		firstSeg = imp[:idx]
	}
	return !strings.ContainsRune(firstSeg, '.')
}

func relPath(root, full string) string {
	if r, err := filepath.Rel(root, full); err == nil {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(full)
}

// Rule 1 (Domain Purity): internal/domain must NOT import any other internal/* package
// or third-party module (gioui.org, modernc.org, golang.org/x/sys, etc.).
func TestRule1_DomainPurity(t *testing.T) {
	root := findRepoRoot(t)
	domainDir := filepath.Join(root, "internal", "domain")

	for file, imports := range collectImports(t, domainDir) {
		for _, imp := range imports {
			if !isStdlibImport(imp) {
				t.Errorf("Rule 1 violation: %s imports non-stdlib package %q", relPath(root, file), imp)
			}
		}
	}
}

// Rule 2 (Application Purity): internal/application must ONLY import Go stdlib and internal/domain.
func TestRule2_ApplicationPurity(t *testing.T) {
	root := findRepoRoot(t)
	appDir := filepath.Join(root, "internal", "application")
	allowedDomain := modulePrefix + "internal/domain"

	for file, imports := range collectImports(t, appDir) {
		for _, imp := range imports {
			if isStdlibImport(imp) {
				continue
			}
			if imp == allowedDomain || strings.HasPrefix(imp, allowedDomain+"/") {
				continue
			}
			t.Errorf("Rule 2 violation: %s imports forbidden package %q (only stdlib and internal/domain allowed)", relPath(root, file), imp)
		}
	}
}

// Rule 3 (Covers Decoupling): internal/covers must NOT import internal/providers/* or internal/storage.
func TestRule3_CoversDecoupling(t *testing.T) {
	root := findRepoRoot(t)
	coversDir := filepath.Join(root, "internal", "covers")
	forbiddenPrefixes := []string{
		modulePrefix + "internal/providers",
		modulePrefix + "internal/storage",
	}

	for file, imports := range collectImports(t, coversDir) {
		for _, imp := range imports {
			for _, prefix := range forbiddenPrefixes {
				if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
					t.Errorf("Rule 3 violation: %s imports forbidden package %q", relPath(root, file), imp)
				}
			}
		}
	}
}

// Rule 4 (UI Presentation Boundary): internal/ui must NOT import internal/storage,
// internal/providers/*, internal/covers, internal/winapi, internal/auth, internal/updates,
// internal/media, internal/logging, internal/library, or golang.org/x/sys/*.
func TestRule4_UIPresentationBoundary(t *testing.T) {
	root := findRepoRoot(t)
	uiDir := filepath.Join(root, "internal", "ui")
	forbiddenPrefixes := []string{
		modulePrefix + "internal/storage",
		modulePrefix + "internal/providers",
		modulePrefix + "internal/covers",
		modulePrefix + "internal/winapi",
		modulePrefix + "internal/auth",
		modulePrefix + "internal/updates",
		modulePrefix + "internal/media",
		modulePrefix + "internal/logging",
		modulePrefix + "internal/library",
		"golang.org/x/sys",
	}

	for file, imports := range collectImports(t, uiDir) {
		for _, imp := range imports {
			for _, prefix := range forbiddenPrefixes {
				if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
					t.Errorf("Rule 4 violation: %s imports forbidden package %q", relPath(root, file), imp)
				}
			}
		}
	}
}

// Rule 5 (Zero Coupled Test Files): ZERO *_test.go files inside internal/, cmd/, or scripts/.
func TestRule5_ZeroCoupledTestFiles(t *testing.T) {
	root := findRepoRoot(t)
	checkedRoots := []string{"internal", "cmd", "scripts"}

	for _, sub := range checkedRoots {
		dir := filepath.Join(root, sub)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(d.Name(), "_test.go") {
				t.Errorf("Rule 5 violation: coupled test file found at %s (move to tests/)", relPath(root, path))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}

// Rule 6 (Zero C#/.NET Artifacts): ZERO *.cs, *.csx, *.csproj, *.sln, *.axaml, *.resx files anywhere in the repo.
func TestRule6_ZeroDotNetArtifacts(t *testing.T) {
	root := findRepoRoot(t)
	forbiddenExts := map[string]bool{
		".cs":     true,
		".csx":    true,
		".csproj": true,
		".sln":    true,
		".axaml":  true,
		".resx":   true,
	}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if forbiddenExts[ext] {
			t.Errorf("Rule 6 violation: forbidden C#/.NET artifact found at %s", relPath(root, path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo root: %v", err)
	}
}

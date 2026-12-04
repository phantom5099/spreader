package app_test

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

const modulePrefix = "github.com/phantom5099/spreader"

// identity 为 Phase 0 过渡目录，PR-0.2 拆入 domain/edge/job 后从白名单移除。
var allowedAppTopDirs = map[string]bool{
	"cmd":      true,
	"configs":  true,
	"edge":     true,
	"job":      true,
	"domain":   true,
	"platform": true,
	"identity": true,
}

var allowedEdgeSurfaces = map[string]bool{
	"client":   true,
	"admin":    true,
	"realtime": true,
}

// 禁建无明确业务归属的共享包，防止演变为跨层环形依赖中转站。
var forbiddenPkgNames = map[string]bool{
	"common":       true,
	"shared":       true,
	"util":         true,
	"utils":        true,
	"models":       true,
	"orchestrator": true,
}

func TestArchitectureLayoutAndImports(t *testing.T) {
	repoRoot := filepath.Clean("..")
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err != nil {
		t.Fatalf("locate repo root go.mod: %v", err)
	}

	appEntries, err := os.ReadDir(filepath.Join(repoRoot, "app"))
	if err != nil {
		t.Fatalf("read app dir: %v", err)
	}
	for _, entry := range appEntries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if reason := checkTopLevelAppDir(entry.Name()); reason != "" {
			t.Errorf("app/%s: %s", entry.Name(), reason)
		}
	}

	edgeDir := filepath.Join(repoRoot, "app", "edge")
	if edgeEntries, err := os.ReadDir(edgeDir); err == nil {
		for _, entry := range edgeEntries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			if !allowedEdgeSurfaces[entry.Name()] {
				t.Errorf("app/edge/%s: edge surface must be one of client, admin, realtime", entry.Name())
			}
		}
	}

	fset := token.NewFileSet()
	for _, root := range []string{"app", "pkg"} {
		absRoot := filepath.Join(repoRoot, root)
		if _, err := os.Stat(absRoot); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				relDir, relErr := filepath.Rel(repoRoot, path)
				if relErr != nil {
					return relErr
				}
				relDir = filepath.ToSlash(relDir)
				if reason := checkDirPath(relDir); reason != "" {
					t.Errorf("%s: %s", relDir, reason)
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}

			fileAST, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if parseErr != nil {
				t.Errorf("parse %s: %v", path, parseErr)
				return nil
			}
			relFile, relErr := filepath.Rel(repoRoot, path)
			if relErr != nil {
				return relErr
			}
			relFile = filepath.ToSlash(relFile)
			relDir := filepath.ToSlash(filepath.Dir(relFile))

			pkgName := strings.TrimSuffix(fileAST.Name.Name, "_test")
			if forbiddenPkgNames[pkgName] {
				t.Errorf("%s: package name %q is forbidden", relFile, fileAST.Name.Name)
			}

			isTestFile := strings.HasSuffix(d.Name(), "_test.go")
			for _, imp := range fileAST.Imports {
				impPath, unqErr := strconv.Unquote(imp.Path.Value)
				if unqErr != nil {
					t.Errorf("%s: unquote import %s: %v", relFile, imp.Path.Value, unqErr)
					continue
				}
				if reason := checkImport(relDir, isTestFile, impPath); reason != "" {
					pos := fset.Position(imp.Pos())
					t.Errorf("%s:%d: import %q violates architecture: %s", relFile, pos.Line, impPath, reason)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
}

func checkTopLevelAppDir(name string) string {
	if !allowedAppTopDirs[name] {
		return "top-level app directory not allowed in Route A 2D matrix"
	}
	return ""
}

func checkDirPath(relDir string) string {
	parts := strings.Split(relDir, "/")
	base := parts[len(parts)-1]
	if forbiddenPkgNames[base] {
		return "directory name " + strconv.Quote(base) + " is forbidden"
	}
	if len(parts) > 2 && (base == "cmd" || base == "configs") {
		return "nested " + base + " directory is forbidden; keep entrypoints in app/cmd and configs in app/configs"
	}
	if len(parts) >= 2 && parts[0] == "app" && !allowedAppTopDirs[parts[1]] {
		return "top-level app directory " + strconv.Quote(parts[1]) + " not allowed in Route A 2D matrix"
	}
	if len(parts) >= 3 && parts[0] == "app" && parts[1] == "edge" && !allowedEdgeSurfaces[parts[2]] {
		return "edge surface " + strconv.Quote(parts[2]) + " must be client, admin, or realtime"
	}
	return ""
}

func checkImport(fromRelDir string, isTestFile bool, imp string) string {
	isInternal := imp == modulePrefix || strings.HasPrefix(imp, modulePrefix+"/")
	var targetRel string
	if strings.HasPrefix(imp, modulePrefix+"/") {
		targetRel = strings.TrimPrefix(imp, modulePrefix+"/")
	}

	if isInternal && targetRel != "" {
		if reason := checkInternalVisibility(fromRelDir, targetRel); reason != "" {
			return reason
		}
	}

	switch {
	case fromRelDir == "pkg" || strings.HasPrefix(fromRelDir, "pkg/"):
		if isInternal && (targetRel == "app" || strings.HasPrefix(targetRel, "app/")) {
			return "pkg must not import app packages"
		}

	case fromRelDir == "app/platform" || strings.HasPrefix(fromRelDir, "app/platform/"):
		if isInternal && !isPkgOrPlatform(targetRel) {
			return "app/platform may only import pkg or app/platform"
		}

	case strings.HasPrefix(fromRelDir, "app/domain/"):
		return checkDomainImport(fromRelDir, isTestFile, imp, isInternal, targetRel)

	case fromRelDir == "app/identity" || strings.HasPrefix(fromRelDir, "app/identity/"):
		return checkLegacyIdentityImport(fromRelDir, isTestFile, imp, isInternal, targetRel)

	case strings.HasPrefix(fromRelDir, "app/edge/"):
		return checkEdgeImport(fromRelDir, isInternal, targetRel)

	case fromRelDir == "app/job" || strings.HasPrefix(fromRelDir, "app/job/"):
		if isInternal && (hasPathPrefix(targetRel, "app/edge") || hasPathPrefix(targetRel, "app/cmd")) {
			return "app/job must not import app/edge or app/cmd"
		}

	case strings.HasPrefix(fromRelDir, "app/cmd/"):
		entry, _ := splitFirstSeg(strings.TrimPrefix(fromRelDir, "app/cmd/"))
		if isInternal && strings.HasPrefix(targetRel, "app/cmd/") {
			other, _ := splitFirstSeg(strings.TrimPrefix(targetRel, "app/cmd/"))
			if other != "" && other != entry {
				return "app/cmd/" + entry + " must not import sibling entrypoint app/cmd/" + other
			}
		}
	}
	return ""
}

func checkDomainImport(fromRelDir string, isTestFile bool, imp string, isInternal bool, targetRel string) string {
	dom, subPath := splitFirstSeg(strings.TrimPrefix(fromRelDir, "app/domain/"))
	inPlatformAdapter := hasPathPrefix(subPath, "internal/platform")

	if hasPathPrefix(imp, "github.com/go-kratos/kratos/v3/transport/http") {
		return "domain packages must not import Kratos HTTP transport; keep routes in app/edge"
	}
	// internal/platform 下的短信、对象存储、检索等出站适配器允许使用标准库 http.Client。
	if !inPlatformAdapter && !isTestFile && hasPathPrefix(imp, "net/http") {
		return "domain core packages must stay protocol-agnostic and not import net/http"
	}
	if !isInternal {
		return ""
	}
	if isPkgOrPlatform(targetRel) {
		return ""
	}
	if strings.HasPrefix(targetRel, "app/domain/") {
		otherDom, otherSub := splitFirstSeg(strings.TrimPrefix(targetRel, "app/domain/"))
		if otherDom != dom {
			return "domain/" + dom + " must not import sibling domain/" + otherDom
		}
		if strings.HasPrefix(subPath, "internal/") && !inPlatformAdapter && hasPathPrefix(otherSub, "internal/platform") {
			return "domain core internal package must not import internal/platform (invert dependency via interface)"
		}
		return ""
	}
	return "domain/" + dom + " may only import its own subtree, app/platform, or pkg"
}

func checkLegacyIdentityImport(fromRelDir string, isTestFile bool, imp string, isInternal bool, targetRel string) string {
	subPath := strings.TrimPrefix(fromRelDir, "app/identity")
	subPath = strings.TrimPrefix(subPath, "/")
	inAdapter := hasPathPrefix(subPath, "internal/platform") ||
		hasPathPrefix(subPath, "internal/transport") ||
		hasPathPrefix(subPath, "internal/dev")

	if strings.HasPrefix(subPath, "internal/") && !inAdapter && !isTestFile {
		if hasPathPrefix(imp, "net/http") || hasPathPrefix(imp, "github.com/go-kratos/kratos/v3/transport/http") {
			return "identity core internal package must not import HTTP transport"
		}
	}
	if !isInternal || isPkgOrPlatform(targetRel) {
		return ""
	}
	if hasPathPrefix(targetRel, "app/identity") {
		targetSub := strings.TrimPrefix(targetRel, "app/identity")
		targetSub = strings.TrimPrefix(targetSub, "/")
		if strings.HasPrefix(subPath, "internal/") && !inAdapter {
			if hasPathPrefix(targetSub, "internal/platform") ||
				hasPathPrefix(targetSub, "internal/transport") ||
				hasPathPrefix(targetSub, "internal/dev") {
				return "identity core internal package must not import platform/transport/dev adapters"
			}
		}
		return ""
	}
	return "app/identity must not import upper layers or other domains"
}

func checkEdgeImport(fromRelDir string, isInternal bool, targetRel string) string {
	if !isInternal {
		return ""
	}
	surface, _ := splitFirstSeg(strings.TrimPrefix(fromRelDir, "app/edge/"))
	if hasPathPrefix(targetRel, "app/job") || hasPathPrefix(targetRel, "app/cmd") {
		return "app/edge/" + surface + " must not import app/job or app/cmd"
	}
	if strings.HasPrefix(targetRel, "app/edge/") {
		otherSurface, _ := splitFirstSeg(strings.TrimPrefix(targetRel, "app/edge/"))
		if otherSurface != surface {
			return "app/edge/" + surface + " must not import sibling surface app/edge/" + otherSurface
		}
	}
	return ""
}

func checkInternalVisibility(fromRelDir, targetRel string) string {
	const marker = "/internal"
	idx := strings.Index(targetRel, marker)
	if idx < 0 {
		return ""
	}
	rest := targetRel[idx+len(marker):]
	if rest != "" && !strings.HasPrefix(rest, "/") {
		return ""
	}
	owner := targetRel[:idx]
	if !hasPathPrefix(fromRelDir, owner) {
		return "cannot import private internal package owned by " + owner
	}
	return ""
}

func isPkgOrPlatform(targetRel string) bool {
	return hasPathPrefix(targetRel, "pkg") || hasPathPrefix(targetRel, "app/platform")
}

func hasPathPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func splitFirstSeg(rel string) (first, rest string) {
	if idx := strings.IndexByte(rel, '/'); idx >= 0 {
		return rel[:idx], rel[idx+1:]
	}
	return rel, ""
}

func TestCheckImportRules(t *testing.T) {
	cases := []struct {
		name     string
		fromDir  string
		isTest   bool
		imp      string
		wantPass bool
	}{
		{
			name:     "cmd server wires edge, job, domain, platform",
			fromDir:  "app/cmd/server",
			imp:      modulePrefix + "/app/edge/client/auth",
			wantPass: true,
		},
		{
			name:     "edge client calls multiple domains",
			fromDir:  "app/edge/client/feed",
			imp:      modulePrefix + "/app/domain/content",
			wantPass: true,
		},
		{
			name:     "job worker calls domain",
			fromDir:  "app/job/fanout",
			imp:      modulePrefix + "/app/domain/feed",
			wantPass: true,
		},
		{
			name:     "domain platform adapter uses outbound stdlib http client",
			fromDir:  "app/domain/identity/internal/platform/sms",
			imp:      "net/http",
			wantPass: true,
		},
		{
			name:     "domain platform adapter implements domain interface",
			fromDir:  "app/domain/identity/internal/platform/postgres",
			imp:      modulePrefix + "/app/domain/identity/internal/login",
			wantPass: true,
		},
		{
			name:     "pkg cannot import app",
			fromDir:  "pkg/ratelimit",
			imp:      modulePrefix + "/app/platform/config",
			wantPass: false,
		},
		{
			name:     "platform cannot import domain",
			fromDir:  "app/platform/httpx",
			imp:      modulePrefix + "/app/domain/identity",
			wantPass: false,
		},
		{
			name:     "sibling domains cannot import each other",
			fromDir:  "app/domain/content/internal/post",
			imp:      modulePrefix + "/app/domain/relation",
			wantPass: false,
		},
		{
			name:     "domain cannot import edge",
			fromDir:  "app/domain/content",
			imp:      modulePrefix + "/app/edge/client/post",
			wantPass: false,
		},
		{
			name:     "domain cannot import job",
			fromDir:  "app/domain/content",
			imp:      modulePrefix + "/app/job/fanout",
			wantPass: false,
		},
		{
			name:     "domain core cannot import net/http",
			fromDir:  "app/domain/content/internal/post",
			imp:      "net/http",
			wantPass: false,
		},
		{
			name:     "domain platform adapter cannot import kratos http server",
			fromDir:  "app/domain/media/internal/platform/s3",
			imp:      "github.com/go-kratos/kratos/v3/transport/http",
			wantPass: false,
		},
		{
			name:     "domain core internal cannot import internal/platform",
			fromDir:  "app/domain/content/internal/post",
			imp:      modulePrefix + "/app/domain/content/internal/platform/postgres",
			wantPass: false,
		},
		{
			name:     "legacy identity core internal cannot import internal/platform",
			fromDir:  "app/identity/internal/login",
			imp:      modulePrefix + "/app/identity/internal/platform/postgres",
			wantPass: false,
		},
		{
			name:     "edge client cannot import edge admin",
			fromDir:  "app/edge/client/post",
			imp:      modulePrefix + "/app/edge/admin/moderation",
			wantPass: false,
		},
		{
			name:     "edge admin cannot import edge realtime",
			fromDir:  "app/edge/admin/users",
			imp:      modulePrefix + "/app/edge/realtime",
			wantPass: false,
		},
		{
			name:     "edge cannot import job",
			fromDir:  "app/edge/client/post",
			imp:      modulePrefix + "/app/job/outbox",
			wantPass: false,
		},
		{
			name:     "job cannot import edge",
			fromDir:  "app/job/fanout",
			imp:      modulePrefix + "/app/edge/realtime",
			wantPass: false,
		},
		{
			name:     "edge cannot reach into domain internal",
			fromDir:  "app/edge/client/auth",
			imp:      modulePrefix + "/app/domain/identity/internal/login",
			wantPass: false,
		},
		{
			name:     "cmd entrypoints cannot import each other",
			fromDir:  "app/cmd/api",
			imp:      modulePrefix + "/app/cmd/worker",
			wantPass: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason := checkImport(tc.fromDir, tc.isTest, tc.imp)
			gotPass := reason == ""
			if gotPass != tc.wantPass {
				t.Fatalf("checkImport(%q, %v, %q) = %q (pass=%v, wantPass=%v)",
					tc.fromDir, tc.isTest, tc.imp, reason, gotPass, tc.wantPass)
			}
		})
	}
}

func TestCheckDirPathRules(t *testing.T) {
	cases := []struct {
		dir      string
		wantPass bool
	}{
		{dir: "app/domain/relation/internal/follow", wantPass: true},
		{dir: "app/edge/client/feed", wantPass: true},
		{dir: "pkg/singleflightx", wantPass: true},
		{dir: "app/orchestrator", wantPass: false},
		{dir: "app/feed", wantPass: false},
		{dir: "app/edge/internal_api", wantPass: false},
		{dir: "app/domain/content/common", wantPass: false},
		{dir: "pkg/utils", wantPass: false},
		{dir: "app/domain/content/configs", wantPass: false},
		{dir: "app/domain/content/cmd", wantPass: false},
	}
	for _, tc := range cases {
		t.Run(tc.dir, func(t *testing.T) {
			reason := checkDirPath(tc.dir)
			gotPass := reason == ""
			if gotPass != tc.wantPass {
				t.Fatalf("checkDirPath(%q) = %q (pass=%v, wantPass=%v)",
					tc.dir, reason, gotPass, tc.wantPass)
			}
		})
	}
}

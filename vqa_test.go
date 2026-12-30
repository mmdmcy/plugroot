package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupCheckDoesNotCreateOutputDir(t *testing.T) {
	code, state, parent := t.TempDir(), t.TempDir(), t.TempDir()
	outDir := filepath.Join(parent, "new-exports")
	ctx := symlinkCtx(code, state)
	codeExit, err := runEmergencyExport(ctx, emergencyExportOptions{
		outputDir:       outDir,
		yes:             true,
		dryRun:          true,
		createOutputDir: true,
	})
	if err != nil || codeExit != 0 {
		t.Fatalf("dry-run failed: code=%d err=%v", codeExit, err)
	}
	if exists(outDir) {
		t.Fatalf("backup check created output dir %s", outDir)
	}
}

func TestBackupCheckRejectsMissingOrNestedStateRoot(t *testing.T) {
	code, outDir := t.TempDir(), t.TempDir()
	missingState := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := runEmergencyExport(symlinkCtx(code, missingState), emergencyExportOptions{
		outputDir: outDir, dryRun: true,
	}); err == nil {
		t.Fatal("expected error for missing state root")
	}
	nestedState := filepath.Join(code, "state")
	if err := os.MkdirAll(nestedState, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runEmergencyExport(symlinkCtx(code, nestedState), emergencyExportOptions{
		outputDir: outDir, dryRun: true,
	}); err == nil {
		t.Fatal("expected error for nested state root")
	}
}

func TestCopyFileRefusesSameFileAndSymlinkAlias(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "config.toml")
	writeFile(t, src, "important = true\n")
	if err := copyFile(src, src); err == nil {
		t.Fatal("expected error copying file onto itself")
	}
	alias := filepath.Join(dir, "alias.toml")
	if err := os.Symlink(src, alias); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, alias); err == nil {
		t.Fatal("expected error copying file onto symlink alias")
	}
	got, err := os.ReadFile(src)
	if err != nil || string(got) != "important = true\n" {
		t.Fatalf("source was modified: %q err=%v", string(got), err)
	}
	dst := filepath.Join(dir, "copy.toml")
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(dst)
	if err != nil || string(copied) != "important = true\n" {
		t.Fatalf("copied mismatch: %q err=%v", string(copied), err)
	}
}

func TestCLIRejectsExtraArgsAndDisallowedRestartBeforeMutation(t *testing.T) {
	state := t.TempDir()
	build := filepath.Join(state, "demo-bin")
	writeFile(t, build, "#!/bin/sh\necho ok\n")
	ctx := &Context{
		Root: state,
		Manifest: Manifest{
			Plugroot: &PlugrootConfig{StateRoot: strp(state)},
			Service: []Service{
				{ID: "demo", Name: "Demo", Kind: "systemd", Unit: strp("demo.service"), Controls: []string{"logs"}},
			},
		},
		EnvValues: map[string]string{},
	}
	if code, err := cmdAction(ctx, "logs", []string{"demo", "--dry-run"}); err != nil || code != 2 {
		t.Fatalf("expected exit 2 for extra arg, got code=%d err=%v", code, err)
	}
	if code, err := cmdRepos(ctx, []string{"sync", "--dry-run"}); err != nil || code != 2 {
		t.Fatalf("expected exit 2 for repos sync extra arg, got code=%d err=%v", code, err)
	}
	if code, err := cmdRelease(ctx, []string{"demo", build, "--restart"}); err != nil || code != 2 {
		t.Fatalf("expected exit 2 for disallowed restart, got code=%d err=%v", code, err)
	}
	if exists(filepath.Join(state, "releases", "demo", "current")) {
		t.Fatal("current symlink was mutated despite disallowed --restart")
	}
}

func TestReleaseRollbackTracksActualPredecessor(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(state, "releases", "app")
	build := filepath.Join(state, "app-bin")
	writeFile(t, build, "#!/bin/sh\necho app\n")

	if _, err := installRelease(dir, "app", build, "20260101000001"); err != nil {
		t.Fatal(err)
	}
	if _, err := installRelease(dir, "app", build, "20260101000002"); err != nil {
		t.Fatal(err)
	}
	back1, err := rollbackReleaseFor(dir, "app")
	if err != nil || back1.current != "20260101000001" {
		t.Fatalf("first rollback got %+v err=%v", back1, err)
	}
	if _, err := installRelease(dir, "app", build, "20260101000003"); err != nil {
		t.Fatal(err)
	}
	back2, err := rollbackReleaseFor(dir, "app")
	if err != nil || back2.current != "20260101000001" {
		t.Fatalf("expected rollback from C to return to A (20260101000001), got %+v err=%v", back2, err)
	}
	// Missing executable must block rollback.
	if err := os.Remove(filepath.Join(dir, "20260101000001", "app")); err != nil {
		t.Fatal(err)
	}
	if _, err := installRelease(dir, "app", build, "20260101000004"); err != nil {
		t.Fatal(err)
	}
	if _, err := rollbackReleaseFor(dir, "app"); err == nil {
		t.Fatal("expected rollback to fail when predecessor executable is missing")
	}
}

func TestComposeStatusFlagsUnhealthyContainers(t *testing.T) {
	fakeDocker(t, map[string]string{
		"inspect --format {{json .State}} web": `{"Running":true,"Paused":false,"Status":"running","Health":{"Status":"unhealthy"}}`,
	})
	state, detail := composeStatus(Service{ID: "web", Kind: "compose", Containers: []string{"web"}})
	if state != "unhealthy" || !strings.Contains(detail, "unhealthy") {
		t.Fatalf("got state=%q detail=%q", state, detail)
	}
}

func TestDoctorDockerContainersFlagsUnhealthy(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"ps\" ]; then\n  printf 'web\\tUp 5 minutes (unhealthy)\\tapp\\n'\n  exit 0\nfi\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	findings := doctorDockerContainers(&Context{})
	found := false
	for _, f := range findings {
		if f.check == "docker-health" && f.severity == "error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected docker-health error finding, got %+v", findings)
	}
}

func TestDoctorLoopbackPortDoesNotPermitWildcard(t *testing.T) {
	ctx := &Context{
		Manifest: Manifest{
			Service: []Service{
				{ID: "gui", Kind: "port", Host: strp("127.0.0.1"), Port: func() *uint16 { p := uint16(8786); return &p }()},
				{ID: "pub", Kind: "port", Host: strp("0.0.0.0"), Port: func() *uint16 { p := uint16(9000); return &p }()},
			},
		},
	}
	allowed := expectedManifestTCPWildcardPorts(ctx)
	if allowed[8786] {
		t.Fatal("loopback-only port 8786 must not permit wildcard listener")
	}
	if !allowed[9000] {
		t.Fatal("explicit 0.0.0.0 port 9000 should permit wildcard listener")
	}
}

func TestDoctorUFWParsesPolicyAndColumns(t *testing.T) {
	if !ufwDefaultIncomingPermissive("Status: active\nDefault: allow (incoming), allow (outgoing)\n") {
		t.Fatal("expected permissive incoming default to be detected")
	}
	if ufwDefaultIncomingPermissive("Status: active\nDefault: deny (incoming), allow (outgoing)\n") {
		t.Fatal("deny incoming should not be flagged as permissive")
	}
	rules := broadUFWAllowRules(strings.Join([]string{
		"Status: active",
		"Anywhere                   ALLOW IN    10.0.0.0/8",
		"443/tcp                    ALLOW IN    Anywhere",
	}, "\n"))
	if len(rules) != 1 || !strings.Contains(rules[0], "443/tcp") {
		t.Fatalf("unexpected broad rules: %v", rules)
	}
}

func TestWebBlocksCrossOriginAndMissingCSRF(t *testing.T) {
	state := t.TempDir()
	ctx := &Context{
		Root: state,
		Manifest: Manifest{
			Plugroot: &PlugrootConfig{StateRoot: strp(state)},
			Service:  []Service{{ID: "alpha", Name: "Alpha", Kind: "noop", Controls: []string{"restart"}}},
		},
		EnvValues: map[string]string{},
	}
	live := &webContext{root: state, binds: []string{"127.0.0.1:8786"}, ctx: ctx}
	writeFile(t, filepath.Join(state, "plugroot.toml"), "[[service]]\nid = \"alpha\"\nname = \"Alpha\"\nkind = \"noop\"\ncontrols = [\"restart\"]\n")

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8786/api/action/alpha/restart", nil)
	req.Host = "127.0.0.1:8786"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	live.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8786/api/action/alpha/restart", nil)
	req2.Host = "127.0.0.1:8786"
	req2.Header.Set("Origin", "http://127.0.0.1:8786")
	rec2 := httptest.NewRecorder()
	live.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing CSRF token, got %d", rec2.Code)
	}
}

func TestLoadEnvFileStrictDistinguishesMissingFromUnreadable(t *testing.T) {
	dir := t.TempDir()
	if vals, err := loadEnvFileStrict(filepath.Join(dir, "missing.env")); err != nil || len(vals) != 0 {
		t.Fatalf("missing file should succeed empty: vals=%v err=%v", vals, err)
	}
	if _, err := loadEnvFileStrict(dir); err == nil {
		t.Fatal("expected error reading directory as env file")
	}
}

func TestGitDirtyDetailsRejectsMissingPath(t *testing.T) {
	if _, err := gitDirtyDetails(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing checkout path")
	}
}

func TestPortStatusSupportsIPv6Loopback(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	defer ln.Close()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, ok := parseUnsigned(portStr, 16)
	if !ok {
		t.Fatalf("bad port: %s", portStr)
	}
	state, detail := portStatus("::1", uint16(port))
	if state != "online" {
		t.Fatalf("expected IPv6 listener online, got state=%q detail=%q", state, detail)
	}
}

func TestPhoneCSSKeepsServiceControlsAccessible(t *testing.T) {
	if strings.Contains(pageTemplate, ".svc-more{display:none}") {
		t.Fatal("phone media query must not hide .svc-more")
	}
}

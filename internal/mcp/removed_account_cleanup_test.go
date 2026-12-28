package mcp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMCPRemoveAndEditCleanRemovedAccountReferences(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(`mcp:
  servers:
    docs:
      url: https://example.com/docs
      targets: [work]
    api:
      url: https://example.com/api
      targets: [work]
`), 0644); err != nil {
		t.Fatal(err)
	}
	svc := &Service{ConfigPath: cfgPath, StateDir: filepath.Join(home, "state")}

	// Sync/LoadSource still fail closed until dangling references are cleaned up.
	if _, err := LoadSource(cfgPath); err == nil || !strings.Contains(err.Error(), `unsupported MCP target "work"`) {
		t.Fatalf("LoadSource = %v, want unsupported MCP target", err)
	}

	// ReferenceWarning still works even if another removed account is already dangling.
	if warn := ReferenceWarning(cfgPath, "work"); !strings.Contains(warn, "mcp.servers.api, mcp.servers.docs still name work") {
		t.Fatalf("ReferenceWarning = %q", warn)
	}

	// mcp remove works even while another server still names the removed account.
	if _, err := svc.Mutate(Mutation{Name: "docs", Remove: true}, "", false); err != nil {
		t.Fatalf("remove docs: %v", err)
	}

	// mcp edit rejects introducing a brand-new unknown target.
	bad := Server{URL: "https://example.com/api", Targets: TargetList{"nonexistent"}}
	if _, err := svc.Mutate(Mutation{Name: "api", Server: &bad, Replace: true}, "", false); err == nil || !strings.Contains(err.Error(), `unsupported MCP target "nonexistent"`) {
		t.Fatalf("edit with new bogus target = %v, want unsupported MCP target", err)
	}

	// mcp edit replaces the removed account target with a valid target.
	fixed := Server{URL: "https://example.com/api", Targets: TargetList{"claude"}}
	if _, err := svc.Mutate(Mutation{Name: "api", Server: &fixed, Replace: true}, "", false); err != nil {
		t.Fatalf("edit api: %v", err)
	}

	// After cleanup, strict LoadSource succeeds.
	src, err := LoadSource(cfgPath)
	if err != nil {
		t.Fatalf("LoadSource after cleanup: %v", err)
	}
	if _, ok := src.Servers["docs"]; ok {
		t.Fatalf("docs should be removed")
	}
	if !slices.Equal(src.Servers["api"].Targets, TargetList{"claude"}) {
		t.Fatalf("api targets = %v, want [claude]", src.Servers["api"].Targets)
	}
}

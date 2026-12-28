package plugin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReferenceWarningNamesDanglingPluginPackages(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(`plugins:
  version: 2
  packages:
    review:
      source: https://example.com/review.git
      bindings:
        claude: {}
        work: {}
    audit:
      source: https://example.com/audit.git
      bindings:
        work: {}
        already-gone: {}
`), 0644); err != nil {
		t.Fatal(err)
	}

	got := ReferenceWarning(cfgPath, "work")
	want := "plugins.packages.audit, plugins.packages.review still name work; remove it there too or the next plugin sync fails"
	if got != want {
		t.Fatalf("ReferenceWarning(work) = %q, want %q", got, want)
	}
	if got := ReferenceWarning(cfgPath, "unused"); got != "" {
		t.Fatalf("ReferenceWarning(unused) = %q, want empty", got)
	}
	if got := ReferenceWarning(filepath.Join(t.TempDir(), "missing.yaml"), "work"); got != "" {
		t.Fatalf("ReferenceWarning(missing) = %q, want empty", got)
	}
}

func TestPluginRemoveCleansBindingForRemovedAccount(t *testing.T) {
	agents := &fakeAgents{version: "1.0.0"}
	s := agents.service(t)
	if err := os.WriteFile(s.ConfigPath, []byte(`plugins:
  version: 2
  packages:
    review:
      source: https://example.com/review.git
      bindings:
        claude: {}
        work: {}
    workonly:
      source: https://example.com/workonly.git
      bindings:
        work: {}
`), 0644); err != nil {
		t.Fatal(err)
	}

	// Non-remove commands still fail closed and name the missing target.
	if _, err := s.Preview(context.Background(), Request{Action: "sync"}); err == nil || !strings.Contains(err.Error(), `unknown target "work"`) {
		t.Fatalf("sync error = %v, want unknown target \"work\"", err)
	}

	// Bogus targets not bound to the package are still rejected by remove.
	if _, err := s.Preview(context.Background(), Request{Action: "remove", Name: "review", Targets: []string{"bogus"}}); err == nil || !strings.Contains(err.Error(), `unsupported plugin target "bogus"`) {
		t.Fatalf("remove bogus target error = %v, want unsupported plugin target", err)
	}

	// Targeted removal drops only the removed account's binding and preserves claude.
	applyPluginRequest(t, s, Request{Action: "remove", Name: "review", Targets: []string{"work"}})
	// Whole-package removal drops a package bound solely to the removed account.
	applyPluginRequest(t, s, Request{Action: "remove", Name: "workonly"})

	// Once dangling bindings are removed, config loads normally again.
	d, err := s.load()
	if err != nil {
		t.Fatalf("load after cleanup: %v", err)
	}
	if _, ok := d.intent["workonly"]; ok {
		t.Fatalf("workonly still present after remove: %+v", d.intent)
	}
	if _, ok := d.intent["review"].Bindings["work"]; ok {
		t.Fatalf("work binding still present on review: %+v", d.intent["review"].Bindings)
	}
	if _, ok := d.intent["review"].Bindings["claude"]; !ok {
		t.Fatalf("claude binding should remain on review: %+v", d.intent["review"].Bindings)
	}
}

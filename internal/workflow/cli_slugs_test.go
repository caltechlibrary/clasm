package workflow

import (
	"testing"

	"github.com/caltechlibrary/clasm"
)

func TestDomainCLISlugs_ListsEveryDomain(t *testing.T) {
	got := DomainCLISlugs()
	if len(got) != len(domainItems) {
		t.Fatalf("DomainCLISlugs() = %v, want one per domain (%d)", got, len(domainItems))
	}
	for _, s := range got {
		if !DomainCLISlugExists(s) {
			t.Errorf("%q is listed but does not exist", s)
		}
		if clasm.IsReservedWord(s) {
			t.Errorf("domain %q uses a reserved word", s)
		}
	}
}

func TestLeafCLISlugs_ListsExactlyWhatExists(t *testing.T) {
	for _, d := range DomainCLISlugs() {
		leaves := LeafCLISlugs(d)
		if len(leaves) == 0 && d != ConfigurationDomainCLISlug && DomainHasLeafCLIForms(d) {
			t.Errorf("%s has CLI forms but lists no leaves", d)
		}
		seen := map[string]bool{}
		for _, l := range leaves {
			if seen[l] {
				t.Errorf("%s: %q listed twice", d, l)
			}
			seen[l] = true
			if !LeafCLISlugExists(d, l) {
				t.Errorf("%s: %q is listed but LeafCLISlugExists says no", d, l)
			}
			if clasm.IsReservedWord(l) {
				t.Errorf("%s: leaf %q uses a reserved word", d, l)
			}
		}
	}
	if got := LeafCLISlugs("no-such-domain"); got != nil {
		t.Errorf("an unknown domain lists %v", got)
	}
}

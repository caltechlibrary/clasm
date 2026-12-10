package workflow

import (
	"testing"

	"github.com/caltechlibrary/clasm/internal/config"
)

// A bucket is tagged with Origin next to its Purpose (DR-0190). It is merged into the
// one tag set this workflow writes, not added by a wrapper on PutBucketTagging, which
// replaces the whole set and would also rewrite every Tag Management edit.

func createdBucketTags(t *testing.T, origin config.OriginTagConfig) map[string]string {
	t.Helper()
	fake := newMissingBucketFake()
	if out, err := runMenuCreate(t, fake, []string{"us-west-2"}, origin, "1\nmy-bucket\n1\n3\n1\n"); err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if len(fake.putBucketTaggingCalls) != 1 {
		t.Fatalf("want one PutBucketTagging, got %d", len(fake.putBucketTaggingCalls))
	}
	return createdTagsOf(fake)
}

func TestCreateBucket_IsTaggedWithOriginNextToPurpose(t *testing.T) {
	tags := createdBucketTags(t, config.OriginTagConfig{Key: "origin", DLDValue: "dld"})
	if tags["origin"] != "dld" || tags["Purpose"] == "" || tags["Environment"] == "" || len(tags) != 3 {
		t.Errorf("want Purpose, Environment and origin=dld, got %v", tags)
	}
}

func TestCreateBucket_NoConfiguredOriginMeansNoOriginTag(t *testing.T) {
	for name, origin := range map[string]config.OriginTagConfig{
		"no value": {Key: "origin"},
		"no key":   {DLDValue: "dld"},
	} {
		tags := createdBucketTags(t, origin)
		if len(tags) != 2 || tags["Purpose"] == "" || tags["Environment"] == "" {
			t.Errorf("%s: want Purpose and Environment only, got %v", name, tags)
		}
	}
}

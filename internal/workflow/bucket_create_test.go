package workflow

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
)

// The menu's Create Bucket (DR-0214) shares one accessible-mode reader across its
// prompts, read one line at a time: kind, name, region, environment, then a purpose
// (private only) or a distribution ID (website-cloudfront only). Cancelling a picker
// is only reachable via 'q'/ctrl+c, which accessible mode cannot simulate, so there is
// no cancel test.
//
// Kind picks: 1 private, 2 website-campus, 3 website-public, 4 website-cloudfront.
// Environment picks: 1 production, 2 staged, 3 development, 4 test.

func runMenuCreate(t *testing.T, fake *fakeS3Client, regions []string, origin config.OriginTagConfig, input string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	newClient := func(ctx context.Context, region string) (awsclient.S3API, error) { return fake, nil }
	err := createBucket(context.Background(), &buf, newClient, regions, origin, "074441911104", newHuhAccessibleInput(input), &buf)
	return buf.String(), err
}

func TestCreateBucket_InvalidNameNeverCallsAWS(t *testing.T) {
	fake := newMissingBucketFake()
	input := "1\n" + // private
		"Bad_Name\n" + // uppercase/underscore -- rejected locally, re-prompt
		"valid-bucket-name\n" +
		"1\n" + // region
		"3\n" + // development
		"1\n" // purpose internal
	out, err := runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fake.createBucketCalls) != 1 {
		t.Fatalf("createBucketCalls = %d, want 1 (only after a valid name)", len(fake.createBucketCalls))
	}
	if got := aws.ToString(fake.createBucketCalls[0].Bucket); got != "valid-bucket-name" {
		t.Errorf("created bucket name = %q, want %q", got, "valid-bucket-name")
	}
	if out == "" {
		t.Errorf("expected the invalid-name rejection to be shown")
	}
}

func TestCreateBucket_PrivateSuccessPath(t *testing.T) {
	fake := newMissingBucketFake()
	input := "1\nmy-backup-bucket\n2\n3\n2\n" // private, name, us-west-2, development, backup
	out, err := runMenuCreate(t, fake, []string{"us-east-1", "us-west-2"}, config.OriginTagConfig{}, input)
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if len(fake.createBucketCalls) != 1 || aws.ToString(fake.createBucketCalls[0].Bucket) != "my-backup-bucket" {
		t.Fatalf("createBucketCalls = %+v", fake.createBucketCalls)
	}
	if len(fake.putPublicAccessBlockCalls) != 1 || !allOnBlock(fake.putPublicAccessBlockCalls[0].PublicAccessBlockConfiguration) {
		t.Errorf("want one all-on PutPublicAccessBlock, got %+v", fake.putPublicAccessBlockCalls)
	}
	tags := createdTagsOf(fake)
	if tags["Purpose"] != "backup" || tags["Environment"] != "development" {
		t.Errorf("tags = %v, want Purpose=backup Environment=development", tags)
	}
	if len(fake.putBucketPolicyCalls) != 0 {
		t.Errorf("a private bucket gets no policy")
	}
}

func TestCreateBucket_UsEast1OmitsLocationConstraint(t *testing.T) {
	fake := newMissingBucketFake()
	if _, err := runMenuCreate(t, fake, []string{"us-east-1"}, config.OriginTagConfig{}, "1\nmy-bucket\n1\n3\n1\n"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg := fake.createBucketCalls[0].CreateBucketConfiguration; cfg != nil {
		t.Errorf("CreateBucketConfiguration = %+v, want nil for us-east-1", cfg)
	}
}

func TestCreateBucket_NonDefaultRegionSetsLocationConstraint(t *testing.T) {
	fake := newMissingBucketFake()
	if _, err := runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, "1\nmy-bucket\n1\n3\n1\n"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg := fake.createBucketCalls[0].CreateBucketConfiguration
	if cfg == nil || string(cfg.LocationConstraint) != "us-west-2" {
		t.Errorf("CreateBucketConfiguration = %+v, want LocationConstraint us-west-2", cfg)
	}
}

func TestCreateBucket_CampusKindWritesCampusPolicy(t *testing.T) {
	fake := newMissingBucketFake()
	out, err := runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, "2\nmy-test-site\n1\n4\n") // campus, test
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if len(fake.putBucketPolicyCalls) != 1 || !strings.Contains(aws.ToString(fake.putBucketPolicyCalls[0].Policy), "131.215.0.0/16") {
		t.Errorf("want the campus policy, got %+v", fake.putBucketPolicyCalls)
	}
	if len(fake.putBucketWebsiteCalls) != 1 {
		t.Errorf("want website hosting configured")
	}
}

func TestCreateBucket_CampusKindRefusedForProductionBeforeAWS(t *testing.T) {
	fake := newMissingBucketFake()
	_, err := runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, "2\nmy-test-site\n1\n1\n") // production
	if err == nil {
		t.Fatal("want an error for a campus-only production bucket")
	}
	if len(fake.createBucketCalls) != 0 {
		t.Errorf("nothing may be created, got %d CreateBucket calls", len(fake.createBucketCalls))
	}
}

func TestCreateBucket_PublicKindNeedsTheNameTypedBack(t *testing.T) {
	// A wrong typed name cancels: nothing is created.
	fake := newMissingBucketFake()
	out, err := runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, "3\nmy-public-site\n1\n1\nwrong-name\n")
	if err != nil {
		t.Fatalf("a declined confirmation is not an error: %v", err)
	}
	if len(fake.createBucketCalls) != 0 {
		t.Errorf("a wrong typed name must create nothing\n%s", out)
	}

	fake = newMissingBucketFake()
	out, err = runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, "3\nmy-public-site\n1\n1\nmy-public-site\n")
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if len(fake.createBucketCalls) != 1 || len(fake.putBucketPolicyCalls) != 1 {
		t.Errorf("want the bucket and its public policy after the right name; create=%d policy=%d", len(fake.createBucketCalls), len(fake.putBucketPolicyCalls))
	}
}

func TestCreateBucket_CloudFrontKindWithNoDistributionStaysPrivate(t *testing.T) {
	fake := newMissingBucketFake()
	out, err := runMenuCreate(t, fake, []string{"us-west-2"}, config.OriginTagConfig{}, "4\nmy-cdn-bucket\n1\n1\n\n") // cloudfront, production, empty ID
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if len(fake.createBucketCalls) != 1 || len(fake.putBucketPolicyCalls) != 0 {
		t.Errorf("want a private bucket and no policy yet; create=%d policy=%d", len(fake.createBucketCalls), len(fake.putBucketPolicyCalls))
	}
	if !strings.Contains(out, "--distribution") {
		t.Errorf("want the hint naming --distribution, got:\n%s", out)
	}
}

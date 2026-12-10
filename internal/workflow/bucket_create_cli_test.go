package workflow

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
)

func TestParseCreateBucketArgs(t *testing.T) {
	o, err := ParseCreateBucketArgs([]string{"--environment", "test", "private", "my-data"})
	if err != nil || o.Spec.Kind != "private" || o.Spec.Name != "my-data" || o.Spec.Environment != "test" || o.Spec.Region != "" {
		t.Fatalf("private = %+v %v", o, err)
	}
	o, err = ParseCreateBucketArgs([]string{"--environment", "development", "--region", "us-east-1", "--purpose", "backup", "private", "my-backups"})
	if err != nil || o.Spec.Purpose != "backup" || o.Spec.Region != "us-east-1" {
		t.Errorf("backup = %+v %v", o, err)
	}
	o, err = ParseCreateBucketArgs([]string{"--environment", "test", "--allow", "203.0.113.7/32=tk-home", "--allow", "198.51.100.0/24=lab", "website-campus", "site"})
	if err != nil || len(o.Spec.Allow) != 2 || o.Spec.Allow[0].Label != "tk-home" || o.Spec.Allow[1].CIDR != "198.51.100.0/24" {
		t.Errorf("campus = %+v %v", o, err)
	}
	o, err = ParseCreateBucketArgs([]string{"--environment", "production", "--confirm", "site", "--index-document", "home.html", "website-public", "site"})
	if err != nil || len(o.Confirms) != 1 || o.Spec.IndexDocument != "home.html" {
		t.Errorf("public = %+v %v", o, err)
	}
	o, err = ParseCreateBucketArgs([]string{"--environment", "production", "--distribution", "E1ABCDEF23GHIJ", "website-cloudfront", "site"})
	if err != nil || o.Spec.DistributionID != "E1ABCDEF23GHIJ" {
		t.Errorf("cloudfront = %+v %v", o, err)
	}
}

func TestParseCreateBucketArgs_Errors(t *testing.T) {
	cases := map[string][]string{
		"no words":                {"--environment", "test"},
		"no environment":          {"private", "my-data"},
		"bad environment":         {"--environment", "prod", "private", "my-data"},
		"unknown kind":            {"--environment", "test", "open", "my-data"},
		"bad name":                {"--environment", "test", "private", "Bad_Name"},
		"three words":             {"--environment", "test", "private", "a-b", "c-d"},
		"confirm on private":      {"--environment", "test", "--confirm", "my-data", "private", "my-data"},
		"confirm on campus":       {"--environment", "test", "--confirm", "site", "website-campus", "site"},
		"allow on private":        {"--environment", "test", "--allow", "203.0.113.7/32=x", "private", "my-data"},
		"allow without a label":   {"--environment", "test", "--allow", "203.0.113.7/32", "website-campus", "site"},
		"allow world":             {"--environment", "test", "--allow", "0.0.0.0/0=x", "website-campus", "site"},
		"campus in production":    {"--environment", "production", "website-campus", "site"},
		"purpose on a website":    {"--environment", "test", "--purpose", "backup", "website-public", "site"},
		"bad purpose":             {"--environment", "test", "--purpose", "website", "private", "my-data"},
		"distribution on public":  {"--environment", "test", "--distribution", "E1ABCDEF23GHIJ", "website-public", "site"},
		"bad distribution":        {"--environment", "test", "--distribution", "nope", "website-cloudfront", "site"},
		"documents on cloudfront": {"--environment", "test", "--index-document", "i.html", "website-cloudfront", "site"},
		"option after the words":  {"--environment", "test", "private", "my-data", "--region", "us-east-1"},
	}
	for name, args := range cases {
		_, err := ParseCreateBucketArgs(args)
		var u *UsageError
		if !errors.As(err, &u) {
			t.Errorf("%s: err = %v, want a *UsageError", name, err)
		}
	}
	var h *HelpRequested
	if _, err := ParseCreateBucketArgs([]string{"--help"}); !errors.As(err, &h) || !strings.Contains(h.Usage, "website-cloudfront") {
		t.Errorf("--help: %v", err)
	}
}

func runCreateCLI(t *testing.T, fake *fakeS3Client, args []string, interactive bool, input string) (string, error) {
	t.Helper()
	opts, err := ParseCreateBucketArgs(args)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	newClient := func(context.Context, string) (awsclient.S3API, error) { return fake, nil }
	var buf bytes.Buffer
	err = RunCreateBucketCLI(context.Background(), &buf, []string{"us-west-2", "us-east-1"}, "074441911104", config.OriginTagConfig{Key: "Origin", DLDValue: "dld"}, newClient, opts, interactive, newHuhAccessibleInput(input), &buf)
	return buf.String(), err
}

func TestRunCreateBucketCLI_PrivateCreatesInTheFirstConfiguredRegion(t *testing.T) {
	fake := newMissingBucketFake()
	out, err := runCreateCLI(t, fake, []string{"--environment", "test", "private", "my-data"}, false, "")
	if err != nil || len(fake.createBucketCalls) != 1 || !strings.Contains(out, "Created bucket my-data in us-west-2") {
		t.Fatalf("err=%v creates=%d\n%s", err, len(fake.createBucketCalls), out)
	}
}

func TestRunCreateBucketCLI_PublicIsADryRunUntilConfirmed(t *testing.T) {
	fake := newMissingBucketFake()
	out, err := runCreateCLI(t, fake, []string{"--environment", "test", "website-public", "site-1"}, false, "")
	if err != nil || len(fake.createBucketCalls) != 0 {
		t.Fatalf("dry run: err=%v creates=%d", err, len(fake.createBucketCalls))
	}
	if !strings.Contains(strings.ToLower(out), "world-readable") || !strings.Contains(out, "Nothing was changed") || !strings.Contains(out, "--confirm site-1") {
		t.Errorf("dry run output:\n%s", out)
	}
	out, err = runCreateCLI(t, fake, []string{"--environment", "test", "--confirm", "site-1", "website-public", "site-1"}, false, "")
	if err != nil || len(fake.createBucketCalls) != 1 || !strings.Contains(fake.policyDoc, "PublicRead") {
		t.Errorf("confirmed: err=%v creates=%d policy=%q\n%s", err, len(fake.createBucketCalls), fake.policyDoc, out)
	}
}

func TestRunCreateBucketCLI_WrongConfirmAndInteractiveTypedName(t *testing.T) {
	fake := newMissingBucketFake()
	_, err := runCreateCLI(t, fake, []string{"--environment", "test", "--confirm", "other", "website-public", "site-1"}, false, "")
	var u *UsageError
	if !errors.As(err, &u) || len(fake.createBucketCalls) != 0 {
		t.Errorf("wrong confirm: err=%v creates=%d", err, len(fake.createBucketCalls))
	}
	if _, err := runCreateCLI(t, fake, []string{"--environment", "test", "website-public", "site-1"}, true, "site-1\n"); err != nil || len(fake.createBucketCalls) != 1 {
		t.Errorf("typed name: err=%v creates=%d", err, len(fake.createBucketCalls))
	}
	fake2 := newMissingBucketFake()
	out, err := runCreateCLI(t, fake2, []string{"--environment", "test", "website-public", "site-1"}, true, "nope\n")
	if err != nil || len(fake2.createBucketCalls) != 0 || !strings.Contains(out, "Cancelled") {
		t.Errorf("wrong typed name: err=%v creates=%d\n%s", err, len(fake2.createBucketCalls), out)
	}
}

func TestRunCreateBucketCLI_RegionMustBeConfigured(t *testing.T) {
	fake := newMissingBucketFake()
	_, err := runCreateCLI(t, fake, []string{"--environment", "test", "--region", "eu-west-1", "private", "my-data"}, false, "")
	var u *UsageError
	if !errors.As(err, &u) || len(fake.createBucketCalls) != 0 {
		t.Errorf("err=%v creates=%d", err, len(fake.createBucketCalls))
	}
	if _, err := runCreateCLI(t, fake, []string{"--environment", "test", "--region", "us-east-1", "private", "my-data"}, false, ""); err != nil || fake.createBucketCalls[0].CreateBucketConfiguration != nil {
		t.Errorf("us-east-1: err=%v", err)
	}
}

func TestRunCreateBucketCLI_CloudFrontThenFinishWithTheDistribution(t *testing.T) {
	fake := newMissingBucketFake()
	out, err := runCreateCLI(t, fake, []string{"--environment", "production", "website-cloudfront", "site-cf"}, false, "")
	if err != nil || !strings.Contains(out, "--distribution") || fake.policyDoc != "" {
		t.Fatalf("first run: err=%v\n%s", err, out)
	}
	// What the first run wrote is what the second run reads.
	made := matching(t, CreateSpec{Kind: KindWebsiteCloudFront, Name: "site-cf", Region: "us-west-2", Environment: "production", AccountID: "074441911104", OriginTag: config.OriginTagConfig{Key: "Origin", DLDValue: "dld"}})
	if _, err := runCreateCLI(t, made, []string{"--environment", "production", "--distribution", "E1ABCDEF23GHIJ", "website-cloudfront", "site-cf"}, false, ""); err != nil || !strings.Contains(made.policyDoc, "distribution/E1ABCDEF23GHIJ") || len(made.createBucketCalls) != 0 {
		t.Errorf("second run: err=%v creates=%d doc=%s", err, len(made.createBucketCalls), made.policyDoc)
	}
}

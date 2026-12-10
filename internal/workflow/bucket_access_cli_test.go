package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/inventory"
	"github.com/caltechlibrary/clasm/internal/ui"
)

func TestParseRestrictWebsiteAccessArgs(t *testing.T) {
	o, err := ParseRestrictWebsiteAccessArgs([]string{"add", "--label", "tk-home", "--confirm", "b", "b", "203.0.113.7/32"})
	if err != nil || o.Verb != "add" || o.Bucket != "b" || o.CIDR != "203.0.113.7/32" || o.Label != "tk-home" || len(o.Confirms) != 1 {
		t.Fatalf("add = %+v %v", o, err)
	}
	o, err = ParseRestrictWebsiteAccessArgs([]string{"add", "b", "campus"})
	if err != nil || o.CIDR != campusCIDR || o.Label != "Campus" {
		t.Errorf("campus alias = %+v %v", o, err)
	}
	o, err = ParseRestrictWebsiteAccessArgs([]string{"remove", "b", "campus"})
	if err != nil || o.CIDR != campusCIDR {
		t.Errorf("remove campus = %+v %v", o, err)
	}
	o, err = ParseRestrictWebsiteAccessArgs([]string{"show", "-json", "b"})
	if err != nil || o.Format != ui.FormatJSON || o.Bucket != "b" {
		t.Errorf("show = %+v %v", o, err)
	}
	if o, err = ParseRestrictWebsiteAccessArgs([]string{"private", "--confirm", "b", "b"}); err != nil || o.Verb != "private" {
		t.Errorf("private = %+v %v", o, err)
	}
}

func TestParseRestrictWebsiteAccessArgs_Errors(t *testing.T) {
	cases := map[string][]string{
		"no verb":               {},
		"unknown verb":          {"open", "b"},
		"no bucket":             {"show"},
		"add needs a cidr":      {"add", "b"},
		"add non-campus label":  {"add", "b", "203.0.113.7/32"},
		"bad cidr":              {"add", "--label", "x", "b", "nonsense"},
		"world cidr":            {"add", "--label", "x", "b", "0.0.0.0/0"},
		"extra word":            {"private", "b", "extra"},
		"show takes no confirm": {"show", "--confirm", "b", "b"},
		"two formats":           {"show", "-text", "-json", "b"},
		"private takes no cidr": {"private", "b", "131.215.0.0/16"},
	}
	for name, args := range cases {
		_, err := ParseRestrictWebsiteAccessArgs(args)
		var u *UsageError
		if !errors.As(err, &u) {
			t.Errorf("%s: err = %v, want a *UsageError", name, err)
		}
	}
	var h *HelpRequested
	if _, err := ParseRestrictWebsiteAccessArgs([]string{"add", "--help"}); !errors.As(err, &h) {
		t.Errorf("--help: err = %v", err)
	}
}

func cliHarness(fake *fakeS3Client) (func(context.Context, string) (awsclient.S3API, error), []inventory.Bucket) {
	return func(context.Context, string) (awsclient.S3API, error) { return fake, nil },
		[]inventory.Bucket{{Name: "b", Region: "us-west-2"}}
}

func runAccessCLI(t *testing.T, fake *fakeS3Client, args []string, interactive bool, input string) (string, error, string) {
	t.Helper()
	opts, err := ParseRestrictWebsiteAccessArgs(args)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	newClient, buckets := cliHarness(fake)
	dir := t.TempDir()
	var buf bytes.Buffer
	err = RunRestrictWebsiteAccessCLI(context.Background(), &buf, buckets, newClient, opts, dir, interactive, newHuhAccessibleInput(input), &buf)
	return buf.String(), err, dir
}

func TestRunAccessCLI_AddWithoutConfirmIsADryRun(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked()}
	out, err, dir := runAccessCLI(t, fake, []string{"add", "b", "campus"}, false, "")
	if err != nil || len(fake.putBucketPolicyCalls) != 0 {
		t.Fatalf("err=%v puts=%d", err, len(fake.putBucketPolicyCalls))
	}
	if !strings.Contains(out, "131.215.0.0/16") || !strings.Contains(out, "Nothing was changed") || !strings.Contains(out, "--confirm b") {
		t.Errorf("dry run output:\n%s", out)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 0 {
		t.Errorf("a dry run saved a pre-image: %v", files)
	}
}

func TestRunAccessCLI_AddWithConfirmWritesAndIsIdempotent(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked()}
	args := []string{"add", "--confirm", "b", "--label", "tk-home", "b", "203.0.113.7/32"}
	out, err, dir := runAccessCLI(t, fake, args, false, "")
	if err != nil || len(fake.putBucketPolicyCalls) != 1 || !strings.Contains(fake.policyDoc, "203.0.113.7/32") || !strings.Contains(fake.policyDoc, "TkHome") {
		t.Fatalf("err=%v policy=%s\n%s", err, fake.policyDoc, out)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "s3-access-b-*.json")); len(files) != 1 {
		t.Errorf("pre-image: %v", files)
	}
	out, err, _ = runAccessCLI(t, fake, args, false, "")
	if err != nil || len(fake.putBucketPolicyCalls) != 1 || !strings.Contains(out, "already") {
		t.Errorf("second run err=%v puts=%d\n%s", err, len(fake.putBucketPolicyCalls), out)
	}
}

func TestRunAccessCLI_WrongConfirmIsAUsageErrorAndWritesNothing(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked()}
	_, err, _ := runAccessCLI(t, fake, []string{"add", "--confirm", "other", "b", "campus"}, false, "")
	var u *UsageError
	if !errors.As(err, &u) || len(fake.putBucketPolicyCalls) != 0 {
		t.Errorf("err=%v puts=%d", err, len(fake.putBucketPolicyCalls))
	}
}

func TestRunAccessCLI_ProductionIsRefusedEvenWithConfirm(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), tagSet: []types.Tag{{Key: aws.String("Environment"), Value: aws.String("production")}}}
	for _, args := range [][]string{{"add", "--confirm", "b", "b", "campus"}, {"private", "--confirm", "b", "b"}} {
		if _, err, _ := runAccessCLI(t, fake, args, false, ""); err == nil {
			t.Errorf("%v: want a refusal", args)
		}
	}
	if len(fake.putBucketPolicyCalls)+len(fake.deleteBucketPolicyCalls)+len(fake.putPublicAccessBlockCalls) != 0 {
		t.Error("a production bucket was written")
	}
}

func TestRunAccessCLI_InteractiveTypesTheBucketName(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked()}
	_, err, _ := runAccessCLI(t, fake, []string{"add", "b", "campus"}, true, "b\n")
	if err != nil || len(fake.putBucketPolicyCalls) != 1 {
		t.Errorf("typed name: err=%v puts=%d", err, len(fake.putBucketPolicyCalls))
	}
	fake2 := &fakeS3Client{publicAccessBlock: allBlocked()}
	out, err, _ := runAccessCLI(t, fake2, []string{"add", "b", "campus"}, true, "nope\n")
	if err != nil || len(fake2.putBucketPolicyCalls) != 0 || !strings.Contains(out, "Cancelled") {
		t.Errorf("wrong name: err=%v puts=%d\n%s", err, len(fake2.putBucketPolicyCalls), out)
	}
}

func TestRunAccessCLI_RemoveAndPrivate(t *testing.T) {
	doc, _ := buildAccessPolicy("b", "", []accessEntry{{CIDR: campusCIDR, Label: "Campus"}, {CIDR: "203.0.113.7/32", Label: "TkHome"}})
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	if _, err, _ := runAccessCLI(t, fake, []string{"remove", "--confirm", "b", "b", "203.0.113.7/32"}, false, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fake.policyDoc, "203.0.113.7") || !strings.Contains(fake.policyDoc, campusCIDR) {
		t.Errorf("policy after remove: %s", fake.policyDoc)
	}
	out, err, _ := runAccessCLI(t, fake, []string{"remove", "--confirm", "b", "b", "198.51.100.1/32"}, false, "")
	if err != nil || len(fake.putBucketPolicyCalls) != 1 || !strings.Contains(out, "not in") {
		t.Errorf("absent remove: err=%v puts=%d\n%s", err, len(fake.putBucketPolicyCalls), out)
	}
	// Removing the last CIDR returns the bucket to private.
	if _, err, _ := runAccessCLI(t, fake, []string{"remove", "--confirm", "b", "b", "campus"}, false, ""); err != nil || fake.policyDoc != "" {
		t.Errorf("last remove: err=%v policy=%q", err, fake.policyDoc)
	}
	again := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	if _, err, _ := runAccessCLI(t, again, []string{"private", "--confirm", "b", "b"}, false, ""); err != nil || again.policyDoc != "" {
		t.Errorf("private: err=%v policy=%q", err, again.policyDoc)
	}
}

func TestRunAccessCLI_RelaxNeedsItsOwnFlag(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), rejectPolicyWhileBlocked: true}
	_, err, _ := runAccessCLI(t, fake, []string{"add", "--confirm", "b", "b", "campus"}, false, "")
	if err == nil || !strings.Contains(err.Error(), "--relax-public-access-block") || len(fake.putPublicAccessBlockCalls) != 0 {
		t.Fatalf("err=%v block calls=%d", err, len(fake.putPublicAccessBlockCalls))
	}
	if _, err, _ = runAccessCLI(t, fake, []string{"add", "--confirm", "b", "--relax-public-access-block", "b", "campus"}, false, ""); err != nil {
		t.Fatal(err)
	}
	if aws.ToBool(fake.publicAccessBlock.BlockPublicPolicy) || !aws.ToBool(fake.publicAccessBlock.BlockPublicAcls) || !strings.Contains(fake.policyDoc, campusCIDR) {
		t.Errorf("block=%+v policy=%q", fake.publicAccessBlock, fake.policyDoc)
	}
}

func TestRunAccessCLI_ShowTextAndJSON(t *testing.T) {
	doc, _ := buildAccessPolicy("b", "", campusOnly)
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	out, err, _ := runAccessCLI(t, fake, []string{"show", "b"}, false, "")
	if err != nil || !strings.Contains(out, "restricted to 1 CIDR") {
		t.Errorf("text: %v\n%s", err, out)
	}
	out, err, _ = runAccessCLI(t, fake, []string{"show", "-json", "b"}, false, "")
	var rep struct {
		Bucket     string
		Restricted bool
		CIDRs      []struct{ CIDR, Label string }
	}
	if err != nil || json.Unmarshal([]byte(out), &rep) != nil || rep.Bucket != "b" || !rep.Restricted || len(rep.CIDRs) != 1 || rep.CIDRs[0].CIDR != campusCIDR {
		t.Errorf("json: %v\n%s", err, out)
	}
}

func TestRunAccessCLI_UnknownBucket(t *testing.T) {
	fake := &fakeS3Client{}
	opts, _ := ParseRestrictWebsiteAccessArgs([]string{"show", "nope"})
	newClient, buckets := cliHarness(fake)
	var buf bytes.Buffer
	if err := RunRestrictWebsiteAccessCLI(context.Background(), &buf, buckets, newClient, opts, t.TempDir(), false, nil, &buf); err == nil {
		t.Error("want an error for a bucket that is not in the account")
	}
}

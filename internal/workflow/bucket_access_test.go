package workflow

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

func allBlocked() *types.PublicAccessBlockConfiguration {
	return &types.PublicAccessBlockConfiguration{
		BlockPublicAcls: aws.Bool(true), IgnorePublicAcls: aws.Bool(true),
		BlockPublicPolicy: aws.Bool(true), RestrictPublicBuckets: aws.Bool(true),
	}
}

func testAccessOpts(t *testing.T, answers ...bool) (accessOpts, *[]string) {
	t.Helper()
	var asked []string
	i := 0
	return accessOpts{
		Dir: t.TempDir(),
		Now: func() time.Time { return time.Date(2026, 12, 10, 15, 4, 5, 0, time.UTC) },
		Confirm: func(q string, plan []string) (bool, error) {
			asked = append(asked, q+"\n"+strings.Join(plan, "\n"))
			if i >= len(answers) {
				return false, nil
			}
			i++
			return answers[i-1], nil
		},
	}, &asked
}

var campusOnly = []accessEntry{{CIDR: "131.215.0.0/16", Label: "Campus"}}

func TestAccessSid_IsAlphanumericCamelCase(t *testing.T) {
	cases := map[string]string{"Campus": "Campus", "tk-home laptop": "TkHomeLaptop", "": "Entry"}
	for in, want := range cases {
		if got := accessSid(in); got != want {
			t.Errorf("accessSid(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildAccessPolicy_RoundTripsAndHasTheRequiredShape(t *testing.T) {
	entries := []accessEntry{{CIDR: "131.215.0.0/16", Label: "Campus"}, {CIDR: "203.0.113.7/32", Label: "tk-home"}}
	doc, err := buildAccessPolicy("b", "", entries)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"arn:aws:s3:::b/*"`, `"s3:GetObject"`, `"aws:SourceIp"`, `"IpAddress"`, `"Principal": "*"`, `"Sid": "TkHome"`} {
		if !strings.Contains(doc, want) {
			t.Errorf("policy lacks %s:\n%s", want, doc)
		}
	}
	got, foreign, err := parseAccessEntries(doc)
	if err != nil || foreign != 0 || len(got) != 2 || got[0].CIDR != entries[0].CIDR || got[1].CIDR != entries[1].CIDR || got[1].Label != "TkHome" {
		t.Errorf("round trip = %+v foreign=%d err=%v", got, foreign, err)
	}
}

func TestBuildAccessPolicy_RejectsBadCIDRAndWorldOpen(t *testing.T) {
	for _, c := range []string{"nonsense", "10.0.0.1", "0.0.0.0/0", "::/0", "131.215.0.0/7"} {
		if _, err := buildAccessPolicy("b", "", []accessEntry{{CIDR: c, Label: "x"}}); err == nil {
			t.Errorf("CIDR %q accepted, want an error", c)
		}
	}
}

func TestBuildAccessPolicy_KeepsForeignStatementsAndReplacesOurs(t *testing.T) {
	existing := `{"Version":"2012-10-17","Statement":[
	 {"Sid":"Other","Effect":"Allow","Principal":{"AWS":"arn:aws:iam::1:root"},"Action":"s3:ListBucket","Resource":"arn:aws:s3:::b"},
	 {"Sid":"Old","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::b/*","Condition":{"IpAddress":{"aws:SourceIp":"198.51.100.0/24"}}}]}`
	doc, err := buildAccessPolicy("b", existing, campusOnly)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc, `"Other"`) || strings.Contains(doc, "198.51.100.0/24") || !strings.Contains(doc, "131.215.0.0/16") {
		t.Errorf("foreign kept / ours replaced wrongly:\n%s", doc)
	}
	_, foreign, _ := parseAccessEntries(doc)
	if foreign != 1 {
		t.Errorf("foreign = %d, want 1", foreign)
	}
}

func TestAddRemoveAccessEntry_Idempotent(t *testing.T) {
	e := accessEntry{CIDR: "203.0.113.7/32", Label: "tk-home"}
	once, changed, err := addAccessEntry(campusOnly, e)
	if err != nil || !changed || len(once) != 2 {
		t.Fatalf("add = %+v %v %v", once, changed, err)
	}
	twice, changed, _ := addAccessEntry(once, e)
	if changed || len(twice) != 2 {
		t.Errorf("second add changed=%v len=%d, want no-op", changed, len(twice))
	}
	back, changed := removeAccessEntry(twice, "203.0.113.7/32")
	if !changed || len(back) != 1 {
		t.Errorf("remove = %+v %v", back, changed)
	}
	_, changed = removeAccessEntry(back, "203.0.113.7/32")
	if changed {
		t.Error("removing an absent CIDR reported a change")
	}
}

func TestRestrictBucketAccess_DryRunWritesNothingWhenDeclined(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked()}
	o, asked := testAccessOpts(t, false)
	var buf bytes.Buffer
	if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err != nil {
		t.Fatal(err)
	}
	if len(fake.putBucketPolicyCalls) != 0 || len(*asked) != 1 {
		t.Errorf("puts=%d asked=%d, want 0 and 1", len(fake.putBucketPolicyCalls), len(*asked))
	}
	if !strings.Contains((*asked)[0], "131.215.0.0/16") {
		t.Errorf("the plan handed to the confirmation must show the CIDR list:\n%s", (*asked)[0])
	}
}

func TestRestrictBucketAccess_WritesPolicySavesPreImageKeepsBlockOn(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: `{"Version":"2012-10-17","Statement":[]}`}
	o, _ := testAccessOpts(t, true)
	var buf bytes.Buffer
	if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err != nil {
		t.Fatal(err)
	}
	if len(fake.putBucketPolicyCalls) != 1 || !strings.Contains(fake.policyDoc, "131.215.0.0/16") {
		t.Fatalf("policy not written: %v", fake.policyDoc)
	}
	if len(fake.putPublicAccessBlockCalls) != 0 {
		t.Error("Public Access Block was touched though S3 accepted the policy")
	}
	files, _ := filepath.Glob(filepath.Join(o.Dir, "s3-access-b-*.json"))
	if len(files) != 1 {
		t.Fatalf("pre-image files = %v", files)
	}
	pre, _ := os.ReadFile(files[0])
	if !strings.Contains(string(pre), `"Statement":[]`) && !strings.Contains(string(pre), `\"Statement\":[]`) {
		t.Errorf("pre-image lacks the old policy:\n%s", pre)
	}
}

func TestRestrictBucketAccess_PreImageIsWrittenBeforeThePut(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), putBucketPolicyErr: awsAPIError("InternalError")}
	o, _ := testAccessOpts(t, true)
	var buf bytes.Buffer
	if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err == nil {
		t.Fatal("want the put error")
	}
	if files, _ := filepath.Glob(filepath.Join(o.Dir, "s3-access-b-*.json")); len(files) != 1 {
		t.Errorf("no pre-image after a failed put: %v", files)
	}
}

func TestRestrictBucketAccess_NoChangeIsANoOp(t *testing.T) {
	doc, _ := buildAccessPolicy("b", "", campusOnly)
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	o, asked := testAccessOpts(t, true)
	var buf bytes.Buffer
	if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err != nil {
		t.Fatal(err)
	}
	if len(fake.putBucketPolicyCalls) != 0 || len(*asked) != 0 || !strings.Contains(buf.String(), "already") {
		t.Errorf("puts=%d asked=%d out=%q", len(fake.putBucketPolicyCalls), len(*asked), buf.String())
	}
}

func TestRestrictBucketAccess_RefusesProtectedEnvironment(t *testing.T) {
	for _, env := range []string{"production", "staged"} {
		fake := &fakeS3Client{publicAccessBlock: allBlocked(), tagSet: []types.Tag{{Key: aws.String("Environment"), Value: aws.String(env)}}}
		o, asked := testAccessOpts(t, true)
		var buf bytes.Buffer
		if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err == nil {
			t.Errorf("%s: want a refusal", env)
		}
		if len(fake.putBucketPolicyCalls) != 0 || len(*asked) != 0 {
			t.Errorf("%s: wrote or asked despite the refusal", env)
		}
	}
}

func TestRestrictBucketAccess_RejectedPolicyOffersNarrowRelaxThenRetries(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), rejectPolicyWhileBlocked: true}
	o, asked := testAccessOpts(t, true, true) // write the policy; relax the block
	var buf bytes.Buffer
	if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err != nil {
		t.Fatal(err)
	}
	b := fake.publicAccessBlock
	if aws.ToBool(b.BlockPublicPolicy) || aws.ToBool(b.RestrictPublicBuckets) || !aws.ToBool(b.BlockPublicAcls) || !aws.ToBool(b.IgnorePublicAcls) {
		t.Errorf("relax must turn off only the two policy settings: %+v", b)
	}
	if len(*asked) != 2 || !strings.Contains(fake.policyDoc, "131.215.0.0/16") {
		t.Errorf("asked=%d policy=%q", len(*asked), fake.policyDoc)
	}
}

func TestRestrictBucketAccess_RejectedPolicyDeclinedRelaxLeavesBlockOn(t *testing.T) {
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), rejectPolicyWhileBlocked: true}
	o, _ := testAccessOpts(t, true, false)
	var buf bytes.Buffer
	if err := restrictBucketAccess(context.Background(), &buf, fake, "b", campusOnly, o); err == nil {
		t.Fatal("want an error when the policy cannot be written")
	}
	if len(fake.putPublicAccessBlockCalls) != 0 {
		t.Error("Public Access Block changed without consent")
	}
}

func TestReturnBucketToPrivate_RemovesOurStatementsAndRestoresBlock(t *testing.T) {
	doc, _ := buildAccessPolicy("b", "", campusOnly)
	relaxed := allBlocked()
	relaxed.BlockPublicPolicy, relaxed.RestrictPublicBuckets = aws.Bool(false), aws.Bool(false)
	fake := &fakeS3Client{publicAccessBlock: relaxed, policyDoc: doc}
	o, _ := testAccessOpts(t, true)
	var buf bytes.Buffer
	if err := returnBucketToPrivate(context.Background(), &buf, fake, "b", o); err != nil {
		t.Fatal(err)
	}
	if len(fake.deleteBucketPolicyCalls) != 1 || fake.policyDoc != "" {
		t.Errorf("policy not removed: %q", fake.policyDoc)
	}
	b := fake.publicAccessBlock
	if !aws.ToBool(b.BlockPublicAcls) || !aws.ToBool(b.IgnorePublicAcls) || !aws.ToBool(b.BlockPublicPolicy) || !aws.ToBool(b.RestrictPublicBuckets) {
		t.Errorf("block not fully restored: %+v", b)
	}
	if files, _ := filepath.Glob(filepath.Join(o.Dir, "s3-access-b-*.json")); len(files) != 1 {
		t.Errorf("no pre-image: %v", files)
	}
}

func TestReturnBucketToPrivate_KeepsForeignStatements(t *testing.T) {
	existing := `{"Version":"2012-10-17","Statement":[{"Sid":"Other","Effect":"Allow","Principal":{"AWS":"arn:aws:iam::1:root"},"Action":"s3:ListBucket","Resource":"arn:aws:s3:::b"}]}`
	doc, _ := buildAccessPolicy("b", existing, campusOnly)
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	o, _ := testAccessOpts(t, true)
	var buf bytes.Buffer
	if err := returnBucketToPrivate(context.Background(), &buf, fake, "b", o); err != nil {
		t.Fatal(err)
	}
	if len(fake.deleteBucketPolicyCalls) != 0 || !strings.Contains(fake.policyDoc, "Other") || strings.Contains(fake.policyDoc, "131.215.0.0/16") {
		t.Errorf("policy after = %q", fake.policyDoc)
	}
}

func TestReturnBucketToPrivate_RefusesProtectedAndHonoursDecline(t *testing.T) {
	doc, _ := buildAccessPolicy("b", "", campusOnly)
	prod := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc, tagSet: []types.Tag{{Key: aws.String("Environment"), Value: aws.String("production")}}}
	o, _ := testAccessOpts(t, true)
	var buf bytes.Buffer
	if err := returnBucketToPrivate(context.Background(), &buf, prod, "b", o); err == nil || len(prod.deleteBucketPolicyCalls) != 0 {
		t.Error("production bucket not refused")
	}
	no := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	o2, _ := testAccessOpts(t, false)
	if err := returnBucketToPrivate(context.Background(), &buf, no, "b", o2); err != nil || len(no.deleteBucketPolicyCalls) != 0 {
		t.Error("declined confirmation still changed the bucket")
	}
}

func TestShowBucketAccess_ReportsEffectiveState(t *testing.T) {
	doc, _ := buildAccessPolicy("b", "", append(campusOnly, accessEntry{CIDR: "203.0.113.7/32", Label: "tk-home"}))
	fake := &fakeS3Client{publicAccessBlock: allBlocked(), policyDoc: doc}
	var buf bytes.Buffer
	if err := showBucketAccess(context.Background(), &buf, fake, "b"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"restricted to 2 CIDR", "131.215.0.0/16", "203.0.113.7/32", "TkHome", "block public access"} {
		if !strings.Contains(strings.ToLower(buf.String()), strings.ToLower(want)) {
			t.Errorf("show lacks %q:\n%s", want, buf.String())
		}
	}
	var priv bytes.Buffer
	_ = showBucketAccess(context.Background(), &priv, &fakeS3Client{publicAccessBlock: allBlocked()}, "b")
	if !strings.Contains(priv.String(), "private") {
		t.Errorf("a bucket with no policy must read as private:\n%s", priv.String())
	}
}

func TestS3Menu_HasRestrictWebsiteAccessEntryAfterWebsiteConfig(t *testing.T) {
	var labels []string
	for _, it := range s3MenuItems {
		labels = append(labels, it.label)
	}
	got := strings.Join(labels, "|")
	if !strings.Contains(got, "Configure Static Website Hosting|Restrict Website Access") {
		t.Errorf("menu = %s", got)
	}
}

// ~/.clasm is the config FILE, so pre-images cannot live under it; a live run on
// 2026-12-10 failed with "mkdir ~/.clasm: not a directory". The directory must be
// creatable when ~/.clasm is a file, and must not be inside it.
func TestAccessPreimageDir_WorksWhenDotClasmIsAFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, ".clasm"), []byte("regions: [us-west-2]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := AccessPreimageDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("cannot create the pre-image directory %s: %v", dir, err)
	}
	if strings.HasPrefix(dir, filepath.Join(home, ".clasm")+string(filepath.Separator)) {
		t.Errorf("%s is inside the config file's path", dir)
	}
	o := accessOpts{Dir: dir, Now: func() time.Time { return time.Date(2026, 12, 10, 15, 4, 5, 0, time.UTC) }}
	if _, err := savePreImage(o, "b", accessState{}); err != nil {
		t.Errorf("savePreImage into %s: %v", dir, err)
	}
}

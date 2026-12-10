package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/caltechlibrary/clasm/internal/config"
)

// newMissingBucketFake is a fake S3 for a bucket that does not exist yet.
func newMissingBucketFake() *fakeS3Client {
	return &fakeS3Client{headBucketErr: awsAPIError("NotFound")}
}

func spec(kind string) CreateSpec {
	return CreateSpec{Kind: kind, Name: "my-site", Region: "us-west-2", Environment: "test",
		AccountID: "074441911104", OriginTag: config.OriginTagConfig{Key: "Origin", DLDValue: "dld"}}
}

func createKind(t *testing.T, fake *fakeS3Client, s CreateSpec, confirm ...bool) (string, error, *[]string) {
	t.Helper()
	var asked []string
	i := 0
	o := createOpts{Confirm: func(q string, plan []string) (bool, error) {
		asked = append(asked, q+"\n"+strings.Join(plan, "\n"))
		if i >= len(confirm) {
			return false, nil
		}
		i++
		return confirm[i-1], nil
	}}
	var buf bytes.Buffer
	err := createBucketKind(context.Background(), &buf, fake, s, o)
	return buf.String(), err, &asked
}

func createdTagsOf(fake *fakeS3Client) map[string]string {
	m := map[string]string{}
	if len(fake.putBucketTaggingCalls) == 0 {
		return m
	}
	for _, tg := range fake.putBucketTaggingCalls[len(fake.putBucketTaggingCalls)-1].Tagging.TagSet {
		m[aws.ToString(tg.Key)] = aws.ToString(tg.Value)
	}
	return m
}

func allOnBlock(c *types.PublicAccessBlockConfiguration) bool {
	return c != nil && aws.ToBool(c.BlockPublicAcls) && aws.ToBool(c.IgnorePublicAcls) && aws.ToBool(c.BlockPublicPolicy) && aws.ToBool(c.RestrictPublicBuckets)
}

func TestCreateKind_PrivateMakesAPrivateTaggedBucket(t *testing.T) {
	fake := newMissingBucketFake()
	out, err, asked := createKind(t, fake, spec(KindPrivate))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(fake.createBucketCalls) != 1 || aws.ToString(fake.createBucketCalls[0].Bucket) != "my-site" || fake.createBucketCalls[0].CreateBucketConfiguration == nil {
		t.Errorf("create calls: %+v", fake.createBucketCalls)
	}
	if len(fake.putPublicAccessBlockCalls) != 1 || !allOnBlock(fake.publicAccessBlock) {
		t.Errorf("block calls=%d state=%+v", len(fake.putPublicAccessBlockCalls), fake.publicAccessBlock)
	}
	if got := createdTagsOf(fake); !reflect.DeepEqual(got, map[string]string{"Purpose": "internal", "Environment": "test", "Origin": "dld"}) {
		t.Errorf("tags = %v", got)
	}
	if len(fake.putBucketWebsiteCalls)+len(fake.putBucketPolicyCalls) != 0 || len(*asked) != 0 {
		t.Error("a private bucket gets no website, no policy and no question")
	}
}

func TestCreateKind_PrivateBackupPurposeAndUsEast1(t *testing.T) {
	s := spec(KindPrivate)
	s.Purpose, s.Region = "backup", "us-east-1"
	fake := newMissingBucketFake()
	if _, err, _ := createKind(t, fake, s); err != nil {
		t.Fatal(err)
	}
	if createdTagsOf(fake)["Purpose"] != "backup" || fake.createBucketCalls[0].CreateBucketConfiguration != nil {
		t.Errorf("tags=%v config=%+v (us-east-1 takes no LocationConstraint)", createdTagsOf(fake), fake.createBucketCalls[0].CreateBucketConfiguration)
	}
}

func TestCreateKind_CampusIsAWebsiteWithTheCIDRPolicyAndBlockStillOn(t *testing.T) {
	s := spec(KindWebsiteCampus)
	s.Allow = []accessEntry{{CIDR: "203.0.113.7/32", Label: "tk-home"}}
	fake := newMissingBucketFake()
	out, err, asked := createKind(t, fake, s)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfg := fake.putBucketWebsiteCalls[0].WebsiteConfiguration
	if aws.ToString(cfg.IndexDocument.Suffix) != "index.html" || aws.ToString(cfg.ErrorDocument.Key) != "error.html" {
		t.Errorf("website defaults: %+v", cfg)
	}
	entries, _, _ := parseAccessEntries(fake.policyDoc)
	if len(entries) != 2 || entries[0].CIDR != campusCIDR || entries[1].CIDR != "203.0.113.7/32" {
		t.Errorf("policy entries: %+v", entries)
	}
	if !allOnBlock(fake.publicAccessBlock) || len(fake.putPublicAccessBlockCalls) != 1 {
		t.Errorf("campus keeps Block Public Access on: %+v (%d calls)", fake.publicAccessBlock, len(fake.putPublicAccessBlockCalls))
	}
	if createdTagsOf(fake)["Purpose"] != "website" || len(*asked) != 0 {
		t.Errorf("tags=%v asked=%d", createdTagsOf(fake), len(*asked))
	}
}

func TestCreateKind_CampusRefusesProtectedEnvironmentBeforeAnyCall(t *testing.T) {
	for _, env := range []string{"production", "staged"} {
		s := spec(KindWebsiteCampus)
		s.Environment = env
		fake := newMissingBucketFake()
		if _, err, _ := createKind(t, fake, s); err == nil || len(fake.createBucketCalls) != 0 || fake.headBucketCalls != 0 {
			t.Errorf("%s: err=%v creates=%d head=%d", env, err, len(fake.createBucketCalls), fake.headBucketCalls)
		}
	}
}

func TestCreateKind_PublicNeedsTheConfirmationAndSaysWorldReadable(t *testing.T) {
	fake := newMissingBucketFake()
	_, err, asked := createKind(t, fake, spec(KindWebsitePublic), false)
	if err != nil || len(fake.createBucketCalls) != 0 {
		t.Fatalf("declined: err=%v creates=%d (nothing may be created before the answer)", err, len(fake.createBucketCalls))
	}
	if len(*asked) != 1 || !strings.Contains(strings.ToLower((*asked)[0]), "world-readable") {
		t.Errorf("the plan must say world-readable: %v", *asked)
	}
	fake = newMissingBucketFake()
	if _, err, _ := createKind(t, fake, spec(KindWebsitePublic), true); err != nil {
		t.Fatal(err)
	}
	if len(fake.putPublicAccessBlockCalls) != 2 || len(fake.putBucketPolicyCalls) != 1 {
		t.Fatalf("block calls=%d policy calls=%d: want all-on first, then only the policy pair relaxed", len(fake.putPublicAccessBlockCalls), len(fake.putBucketPolicyCalls))
	}
	first, final := fake.putPublicAccessBlockCalls[0].PublicAccessBlockConfiguration, fake.publicAccessBlock
	if !allOnBlock(first) || aws.ToBool(final.BlockPublicPolicy) || aws.ToBool(final.RestrictPublicBuckets) || !aws.ToBool(final.BlockPublicAcls) || !aws.ToBool(final.IgnorePublicAcls) {
		t.Errorf("first=%+v final=%+v", first, final)
	}
	var doc struct{ Statement []map[string]any }
	if json.Unmarshal([]byte(fake.policyDoc), &doc) != nil || len(doc.Statement) != 1 || doc.Statement[0]["Principal"] != "*" || doc.Statement[0]["Action"] != "s3:GetObject" || doc.Statement[0]["Condition"] != nil {
		t.Errorf("public policy: %s", fake.policyDoc)
	}
}

func TestCreateKind_CloudFrontHasNoWebsiteAndScopesThePolicyToTheDistribution(t *testing.T) {
	fake := newMissingBucketFake()
	out, err, _ := createKind(t, fake, spec(KindWebsiteCloudFront))
	if err != nil || len(fake.putBucketWebsiteCalls) != 0 || len(fake.putBucketPolicyCalls) != 0 || !allOnBlock(fake.publicAccessBlock) {
		t.Fatalf("without a distribution: err=%v website=%d policy=%d\n%s", err, len(fake.putBucketWebsiteCalls), len(fake.putBucketPolicyCalls), out)
	}
	if !strings.Contains(out, "--distribution") {
		t.Errorf("the next step must be named:\n%s", out)
	}
	s := spec(KindWebsiteCloudFront)
	s.DistributionID = "E1ABCDEF23GHIJ"
	fake = newMissingBucketFake()
	if _, err, _ := createKind(t, fake, s); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Statement []struct {
			Principal map[string]string
			Action    string
			Resource  string
			Condition map[string]map[string]string
		}
	}
	if json.Unmarshal([]byte(fake.policyDoc), &doc) != nil || len(doc.Statement) != 1 {
		t.Fatalf("policy: %s", fake.policyDoc)
	}
	st := doc.Statement[0]
	if st.Principal["Service"] != "cloudfront.amazonaws.com" || st.Action != "s3:GetObject" || st.Resource != "arn:aws:s3:::my-site/*" ||
		st.Condition["StringEquals"]["AWS:SourceArn"] != "arn:aws:cloudfront::074441911104:distribution/E1ABCDEF23GHIJ" {
		t.Errorf("OAC statement: %+v", st)
	}
	if !allOnBlock(fake.publicAccessBlock) || len(fake.putBucketWebsiteCalls) != 0 {
		t.Error("CloudFront keeps Block Public Access on and configures no website")
	}
}

func TestCreateKind_ValidationFailsBeforeAnyCall(t *testing.T) {
	bad := map[string]CreateSpec{}
	add := func(name, kind string, mut func(*CreateSpec)) {
		s := spec(kind)
		mut(&s)
		bad[name] = s
	}
	add("unknown kind", "nonsense", func(*CreateSpec) {})
	add("bad name", KindPrivate, func(s *CreateSpec) { s.Name = "Bad_Name" })
	add("bad environment", KindPrivate, func(s *CreateSpec) { s.Environment = "prod" })
	add("no environment", KindPrivate, func(s *CreateSpec) { s.Environment = "" })
	add("bad purpose", KindPrivate, func(s *CreateSpec) { s.Purpose = "website" })
	add("purpose on a website kind", KindWebsiteCampus, func(s *CreateSpec) { s.Purpose = "backup" })
	add("allow on private", KindPrivate, func(s *CreateSpec) { s.Allow = []accessEntry{{CIDR: "203.0.113.7/32", Label: "x"}} })
	add("allow with a world CIDR", KindWebsiteCampus, func(s *CreateSpec) { s.Allow = []accessEntry{{CIDR: "0.0.0.0/0", Label: "x"}} })
	add("allow without a label", KindWebsiteCampus, func(s *CreateSpec) { s.Allow = []accessEntry{{CIDR: "203.0.113.7/32"}} })
	add("distribution on public", KindWebsitePublic, func(s *CreateSpec) { s.DistributionID = "E1ABCDEF23GHIJ" })
	add("bad distribution id", KindWebsiteCloudFront, func(s *CreateSpec) { s.DistributionID = "not an id" })
	add("distribution without an account", KindWebsiteCloudFront, func(s *CreateSpec) { s.DistributionID, s.AccountID = "E1ABCDEF23GHIJ", "" })
	add("website documents on cloudfront", KindWebsiteCloudFront, func(s *CreateSpec) { s.IndexDocument = "index.html" })
	add("website documents on private", KindPrivate, func(s *CreateSpec) { s.ErrorDocument = "error.html" })
	for name, s := range bad {
		fake := newMissingBucketFake()
		if _, err, _ := createKind(t, fake, s, true); err == nil || len(fake.createBucketCalls) != 0 || fake.headBucketCalls != 0 {
			t.Errorf("%s: err=%v creates=%d head=%d", name, err, len(fake.createBucketCalls), fake.headBucketCalls)
		}
	}
}

func TestCreateKind_AFailureAfterCreateLeavesAPrivateBucketAndSaysSo(t *testing.T) {
	fake := newMissingBucketFake()
	fake.putBucketWebsiteErr = awsAPIError("InternalError")
	_, err, _ := createKind(t, fake, spec(KindWebsiteCampus))
	if err == nil || !strings.Contains(err.Error(), "was created") || !strings.Contains(err.Error(), "private") || len(fake.putBucketPolicyCalls) != 0 || len(fake.deleteBucketPolicyCalls) != 0 {
		t.Errorf("err=%v policy calls=%d", err, len(fake.putBucketPolicyCalls))
	}
}

// matching returns a fake for a bucket that already exists as spec(kind) would make it.
func matching(t *testing.T, s CreateSpec) *fakeS3Client {
	t.Helper()
	fake := newMissingBucketFake()
	if _, err, _ := createKind(t, fake, s, true); err != nil {
		t.Fatal(err)
	}
	// Carry what the creating calls wrote into the state the reads return.
	existing := &fakeS3Client{policyDoc: fake.policyDoc, publicAccessBlock: fake.publicAccessBlock}
	for _, tg := range fake.putBucketTaggingCalls[0].Tagging.TagSet {
		existing.tagSet = append(existing.tagSet, tg)
	}
	if len(fake.putBucketWebsiteCalls) > 0 {
		c := fake.putBucketWebsiteCalls[0].WebsiteConfiguration
		existing.websiteIndexSuffix, existing.websiteErrorKey = aws.ToString(c.IndexDocument.Suffix), aws.ToString(c.ErrorDocument.Key)
	}
	return existing
}

func TestCreateKind_AnExistingBucketThatMatchesIsANoOp(t *testing.T) {
	for _, kind := range BucketKinds {
		s := spec(kind)
		if kind == KindWebsiteCloudFront {
			s.DistributionID = "E1ABCDEF23GHIJ"
		}
		existing := matching(t, s)
		out, err, asked := createKind(t, existing, s, true)
		writes := len(existing.createBucketCalls) + len(existing.putPublicAccessBlockCalls) + len(existing.putBucketTaggingCalls) + len(existing.putBucketWebsiteCalls) + len(existing.putBucketPolicyCalls)
		if err != nil || writes != 0 || !strings.Contains(out, "already") || len(*asked) != 0 {
			t.Errorf("%s: err=%v writes=%d asked=%d\n%s", kind, err, writes, len(*asked), out)
		}
	}
}

func TestCreateKind_RerunFinishesTheMissingPolicyOnly(t *testing.T) {
	// A CloudFront bucket made before its distribution existed.
	made := matching(t, spec(KindWebsiteCloudFront))
	s := spec(KindWebsiteCloudFront)
	s.DistributionID = "E1ABCDEF23GHIJ"
	if _, err, _ := createKind(t, made, s); err != nil {
		t.Fatal(err)
	}
	if len(made.createBucketCalls) != 0 || len(made.putBucketTaggingCalls) != 0 || len(made.putBucketPolicyCalls) != 1 || !strings.Contains(made.policyDoc, "E1ABCDEF23GHIJ") {
		t.Errorf("creates=%d tags=%d policies=%d doc=%s", len(made.createBucketCalls), len(made.putBucketTaggingCalls), len(made.putBucketPolicyCalls), made.policyDoc)
	}
	// A public bucket whose last step failed: finishing it widens it, so it asks again.
	pub := matching(t, spec(KindWebsitePublic))
	pub.policyDoc, pub.publicAccessBlock = "", &types.PublicAccessBlockConfiguration{BlockPublicAcls: aws.Bool(true), IgnorePublicAcls: aws.Bool(true), BlockPublicPolicy: aws.Bool(true), RestrictPublicBuckets: aws.Bool(true)}
	if _, err, asked := createKind(t, pub, spec(KindWebsitePublic), false); err != nil || len(pub.putBucketPolicyCalls) != 0 || len(*asked) != 1 {
		t.Errorf("declined resume: err=%v policies=%d asked=%d", err, len(pub.putBucketPolicyCalls), len(*asked))
	}
	if _, err, _ := createKind(t, pub, spec(KindWebsitePublic), true); err != nil || len(pub.putBucketPolicyCalls) != 1 || aws.ToBool(pub.publicAccessBlock.BlockPublicPolicy) {
		t.Errorf("confirmed resume: err=%v policies=%d block=%+v", err, len(pub.putBucketPolicyCalls), pub.publicAccessBlock)
	}
}

func TestCreateKind_AnExistingBucketThatDiffersIsRefusedAndNamed(t *testing.T) {
	existing := matching(t, spec(KindPrivate))
	existing.tagSet = []types.Tag{{Key: aws.String("Purpose"), Value: aws.String("backup")}, {Key: aws.String("Environment"), Value: aws.String("test")}}
	_, err, _ := createKind(t, existing, spec(KindPrivate))
	if err == nil || !strings.Contains(err.Error(), "Purpose") || len(existing.putBucketTaggingCalls) != 0 {
		t.Errorf("tag differs: err=%v", err)
	}
	// A private request over a bucket that already has a policy.
	withPolicy := matching(t, spec(KindPrivate))
	withPolicy.policyDoc = publicRead("my-site")
	if _, err, _ := createKind(t, withPolicy, spec(KindPrivate)); err == nil || !strings.Contains(err.Error(), "policy") || len(withPolicy.putBucketPolicyCalls)+len(withPolicy.deleteBucketPolicyCalls) != 0 {
		t.Errorf("policy differs: err=%v", err)
	}
	// A campus request over a bucket without website hosting.
	noSite := matching(t, spec(KindPrivate))
	if _, err, _ := createKind(t, noSite, spec(KindWebsiteCampus)); err == nil || !strings.Contains(err.Error(), "website") {
		t.Errorf("website differs: err=%v", err)
	}
}

func TestCreateKind_ABucketOwnedByAnotherAccountOrUnreadableIsAnError(t *testing.T) {
	fake := &fakeS3Client{headBucketErr: awsAPIError("Forbidden")}
	if _, err, _ := createKind(t, fake, spec(KindPrivate)); err == nil || len(fake.createBucketCalls) != 0 {
		t.Errorf("err=%v creates=%d", err, len(fake.createBucketCalls))
	}
}

// publicRead is a public-read policy document for the tests.
func publicRead(bucket string) string {
	return `{"Version":"2012-10-17","Statement":[{"Sid":"PublicRead","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::` + bucket + `/*"}]}`
}

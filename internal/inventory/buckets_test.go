package inventory

import (
	"context"
	"errors"
	"net"
	"net/url"
	"reflect"
	"sort"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/caltechlibrary/clasm/internal/awsclient"
)

// fakeBucketsS3Client is a fake S3API for ListBuckets' tests. One
// instance plays the control-plane client (ListBuckets/GetBucketLocation);
// newBucketsClient below hands out one per-region instance per call,
// carrying that region's canned GetBucketWebsite/GetBucketTagging
// responses, so tests can confirm the region-scoped client (not the
// control-plane one) is what those two calls land on.
type fakeBucketsS3Client struct {
	awsclient.S3API

	mu sync.Mutex

	buckets        []types.Bucket
	listBucketsErr error

	locationByBucket map[string]types.BucketLocationConstraint
	locationErr      error
	// locationErrSeq[bucket] is consumed one error per GetBucketLocation call
	// for that bucket; once it is empty the call succeeds. locationCalls counts
	// the calls per bucket.
	locationErrSeq map[string][]error
	locationCalls  map[string]int

	region                     string // "" for the control-plane client
	websiteConfigured          map[string]bool
	websiteErrByBucket         map[string]error
	purposeByBucket            map[string]string
	taggingErrByBucket         map[string]error
	getBucketWebsiteCalls      []string
	policyByBucket             map[string]string // "" or missing: NoSuchBucketPolicy
	policyErrByBucket          map[string]error
	getBucketPolicyCalls       []string
	policyPublicByBucket       map[string]bool
	policyStatusErrByBucket    map[string]error
	getBucketPolicyStatusCalls []string
	getBucketTaggingCalls      []string
}

func (f *fakeBucketsS3Client) ListBuckets(ctx context.Context, params *s3.ListBucketsInput, optFns ...func(*s3.Options)) (*s3.ListBucketsOutput, error) {
	if f.listBucketsErr != nil {
		return nil, f.listBucketsErr
	}
	return &s3.ListBucketsOutput{Buckets: f.buckets}, nil
}

func (f *fakeBucketsS3Client) GetBucketLocation(ctx context.Context, params *s3.GetBucketLocationInput, optFns ...func(*s3.Options)) (*s3.GetBucketLocationOutput, error) {
	name := aws.ToString(params.Bucket)
	f.mu.Lock()
	if f.locationCalls == nil {
		f.locationCalls = map[string]int{}
	}
	f.locationCalls[name]++
	var seqErr error
	if seq := f.locationErrSeq[name]; len(seq) > 0 {
		seqErr, f.locationErrSeq[name] = seq[0], seq[1:]
	}
	f.mu.Unlock()
	if seqErr != nil {
		return nil, seqErr
	}
	if f.locationErr != nil {
		return nil, f.locationErr
	}
	return &s3.GetBucketLocationOutput{LocationConstraint: f.locationByBucket[aws.ToString(params.Bucket)]}, nil
}

func (f *fakeBucketsS3Client) GetBucketWebsite(ctx context.Context, params *s3.GetBucketWebsiteInput, optFns ...func(*s3.Options)) (*s3.GetBucketWebsiteOutput, error) {
	name := aws.ToString(params.Bucket)
	f.mu.Lock()
	f.getBucketWebsiteCalls = append(f.getBucketWebsiteCalls, name)
	f.mu.Unlock()
	if err, ok := f.websiteErrByBucket[name]; ok {
		return nil, err
	}
	if f.websiteConfigured[name] {
		return &s3.GetBucketWebsiteOutput{IndexDocument: &types.IndexDocument{Suffix: aws.String("index.html")}}, nil
	}
	return nil, awsAPIError("NoSuchWebsiteConfiguration")
}

func (f *fakeBucketsS3Client) GetBucketTagging(ctx context.Context, params *s3.GetBucketTaggingInput, optFns ...func(*s3.Options)) (*s3.GetBucketTaggingOutput, error) {
	name := aws.ToString(params.Bucket)
	f.mu.Lock()
	f.getBucketTaggingCalls = append(f.getBucketTaggingCalls, name)
	f.mu.Unlock()
	if err, ok := f.taggingErrByBucket[name]; ok {
		return nil, err
	}
	purpose, ok := f.purposeByBucket[name]
	if !ok {
		return nil, awsAPIError("NoSuchTagSet")
	}
	return &s3.GetBucketTaggingOutput{TagSet: []types.Tag{{Key: aws.String("Purpose"), Value: aws.String(purpose)}}}, nil
}

func awsAPIError(code string) error {
	return &smithy.GenericAPIError{Code: code, Message: code}
}

// newBucketsClient returns a newClient factory that hands every region
// its own *fakeBucketsS3Client, sharing controlPlane's canned website/
// tagging data by region-independent bucket name (fakes don't actually
// filter by region) but recording which region each call went through.
func newBucketsClient(perRegion map[string]*fakeBucketsS3Client) func(context.Context, string) (awsclient.S3API, error) {
	return func(_ context.Context, region string) (awsclient.S3API, error) {
		c, ok := perRegion[region]
		if !ok {
			return nil, errors.New("no client configured for region " + region)
		}
		return c, nil
	}
}

func sortBuckets(buckets []Bucket) {
	sort.Slice(buckets, func(i, j int) bool { return buckets[i].Name < buckets[j].Name })
}

func TestListBuckets_AggregatesAndEnriches(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{
		buckets: []types.Bucket{{Name: aws.String("website-bucket")}, {Name: aws.String("backup-bucket")}},
		locationByBucket: map[string]types.BucketLocationConstraint{
			"website-bucket": "us-west-2",
			"backup-bucket":  "", // empty LocationConstraint means us-east-1
		},
	}
	usWest2 := &fakeBucketsS3Client{
		websiteConfigured: map[string]bool{"website-bucket": true},
		purposeByBucket:   map[string]string{"website-bucket": "website"},
	}
	usEast1 := &fakeBucketsS3Client{
		websiteConfigured: map[string]bool{},
		purposeByBucket:   map[string]string{"backup-bucket": "backup"},
	}

	got, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(map[string]*fakeBucketsS3Client{
		"us-west-2": usWest2,
		"us-east-1": usEast1,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	sortBuckets(got)

	want := []Bucket{
		{Name: "backup-bucket", Region: "us-east-1", StaticWebsite: false, Purpose: "backup"},
		{Name: "website-bucket", Region: "us-west-2", StaticWebsite: true, Purpose: "website", Access: AccessNone},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d buckets, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	if len(usWest2.getBucketWebsiteCalls) != 1 || usWest2.getBucketWebsiteCalls[0] != "website-bucket" {
		t.Errorf("expected GetBucketWebsite for website-bucket to go through the us-west-2 client, got calls: %v", usWest2.getBucketWebsiteCalls)
	}
	if len(usEast1.getBucketTaggingCalls) != 1 || usEast1.getBucketTaggingCalls[0] != "backup-bucket" {
		t.Errorf("expected GetBucketTagging for backup-bucket to go through the us-east-1 client, got calls: %v", usEast1.getBucketTaggingCalls)
	}
}

func TestListBuckets_NoSuchWebsiteConfigurationIsNotAnError(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{
		buckets:          []types.Bucket{{Name: aws.String("plain-bucket")}},
		locationByBucket: map[string]types.BucketLocationConstraint{"plain-bucket": "us-east-1"},
	}
	regionClient := &fakeBucketsS3Client{purposeByBucket: map[string]string{}}

	got, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(map[string]*fakeBucketsS3Client{"us-east-1": regionClient}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].StaticWebsite {
		t.Fatalf("got %+v, want one bucket with StaticWebsite: false", got)
	}
}

func TestListBuckets_MissingPurposeTagIsNotAnError(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{
		buckets:          []types.Bucket{{Name: aws.String("untagged-bucket")}},
		locationByBucket: map[string]types.BucketLocationConstraint{"untagged-bucket": "us-east-1"},
	}
	regionClient := &fakeBucketsS3Client{}

	got, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(map[string]*fakeBucketsS3Client{"us-east-1": regionClient}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Purpose != "" {
		t.Fatalf("got %+v, want one bucket with Purpose: \"\"", got)
	}
}

func TestListBuckets_ReturnsBucketsSortedByName(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{
		buckets: []types.Bucket{
			{Name: aws.String("zebra-bucket")},
			{Name: aws.String("apple-bucket")},
			{Name: aws.String("mango-bucket")},
		},
		locationByBucket: map[string]types.BucketLocationConstraint{
			"zebra-bucket": "",
			"apple-bucket": "",
			"mango-bucket": "",
		},
	}
	usEast1 := &fakeBucketsS3Client{}

	got, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(map[string]*fakeBucketsS3Client{
		"us-east-1": usEast1,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var names []string
	for _, b := range got {
		names = append(names, b.Name)
	}
	want := []string{"apple-bucket", "mango-bucket", "zebra-bucket"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("got %v, want %v (alphabetical order)", names, want)
	}
}

func TestListBuckets_EmptyAccount(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{}
	got, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d buckets, want 0", len(got))
	}
}

func TestListBuckets_PropagatesListBucketsError(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{listBucketsErr: errors.New("boom")}
	_, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(nil))
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestListBuckets_PropagatesGetBucketLocationError(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{
		buckets:     []types.Bucket{{Name: aws.String("b")}},
		locationErr: errors.New("boom"),
	}
	_, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(nil))
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestListBuckets_PropagatesNewClientError(t *testing.T) {
	controlPlane := &fakeBucketsS3Client{
		buckets:          []types.Bucket{{Name: aws.String("b")}},
		locationByBucket: map[string]types.BucketLocationConstraint{"b": "us-east-1"},
	}
	_, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(nil))
	if err == nil {
		t.Fatal("expected an error")
	}
}

// A single transient lookup failure (a DNS "no such host" on one of 75 buckets)
// used to end the whole run with a one-line error; a re-run worked (found
// 2026-10-19). The lookup is retried, a bounded number of times, for network
// errors only.

// dnsFailure is what the SDK surfaces for a lookup that did not resolve.
func dnsFailure() error {
	return &url.Error{Op: "Get", URL: "https://s3.amazonaws.com/b", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "s3.amazonaws.com", IsNotFound: true}}}
}

func noBackoff(t *testing.T) {
	t.Helper()
	saved := transientRetryDelays
	transientRetryDelays = []time.Duration{0, 0}
	t.Cleanup(func() { transientRetryDelays = saved })
}

func TestListBuckets_RetriesATransientLookupFailure(t *testing.T) {
	noBackoff(t)
	controlPlane := &fakeBucketsS3Client{
		buckets:          []types.Bucket{{Name: aws.String("flaky")}, {Name: aws.String("fine")}},
		locationByBucket: map[string]types.BucketLocationConstraint{"flaky": "us-west-2", "fine": "us-west-2"},
		locationErrSeq:   map[string][]error{"flaky": {dnsFailure()}},
	}
	perRegion := map[string]*fakeBucketsS3Client{"us-west-2": {}}
	got, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(perRegion))
	if err != nil {
		t.Fatalf("one transient failure should not abort the listing: %v", err)
	}
	if len(got) != 2 || got[0].Name != "fine" || got[1].Name != "flaky" || got[1].Region != "us-west-2" {
		t.Errorf("got %+v, want both buckets with their regions", got)
	}
	if controlPlane.locationCalls["flaky"] != 2 || controlPlane.locationCalls["fine"] != 1 {
		t.Errorf("calls = %v, want flaky retried once and fine not at all", controlPlane.locationCalls)
	}
}

func TestListBuckets_GivesUpAfterTheRetriesAndNamesTheBucket(t *testing.T) {
	noBackoff(t)
	controlPlane := &fakeBucketsS3Client{
		buckets:        []types.Bucket{{Name: aws.String("down")}},
		locationErrSeq: map[string][]error{"down": {dnsFailure(), dnsFailure(), dnsFailure(), dnsFailure(), dnsFailure()}},
	}
	_, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(nil))
	if err == nil || !containsAll(err.Error(), "down", "no such host") {
		t.Fatalf("want an error naming the bucket and the cause, got %v", err)
	}
	if got := controlPlane.locationCalls["down"]; got != 3 {
		t.Errorf("GetBucketLocation was called %d times, want 3 (one try and two retries)", got)
	}
}

func TestListBuckets_DoesNotRetryADefinitiveAnswer(t *testing.T) {
	noBackoff(t)
	controlPlane := &fakeBucketsS3Client{
		buckets:        []types.Bucket{{Name: aws.String("locked")}},
		locationErrSeq: map[string][]error{"locked": {awsAPIError("AccessDenied")}},
	}
	if _, err := ListBuckets(context.Background(), controlPlane, newBucketsClient(nil)); err == nil {
		t.Fatal("expected the AccessDenied error")
	}
	if got := controlPlane.locationCalls["locked"]; got != 1 {
		t.Errorf("an API error was retried: %d calls, want 1", got)
	}
}

func TestListBuckets_ARetryWaitEndsWhenTheContextIsCancelled(t *testing.T) {
	saved := transientRetryDelays
	transientRetryDelays = []time.Duration{time.Hour}
	t.Cleanup(func() { transientRetryDelays = saved })
	controlPlane := &fakeBucketsS3Client{
		buckets:        []types.Bucket{{Name: aws.String("down")}},
		locationErrSeq: map[string][]error{"down": {dnsFailure(), dnsFailure()}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { _, err := ListBuckets(ctx, controlPlane, newBucketsClient(nil)); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("expected an error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the retry wait ignored the cancelled context")
	}
}

func TestIsTransientNetworkError(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"dns no such host":   {dnsFailure(), true},
		"connection reset":   {&url.Error{Op: "Get", Err: &net.OpError{Op: "read", Err: syscall.ECONNRESET}}, true},
		"timeout":            {&url.Error{Op: "Get", Err: timeoutError{}}, true},
		"api access denied":  {awsAPIError("AccessDenied"), false},
		"api no such bucket": {awsAPIError("NoSuchBucket"), false},
		"cancelled":          {context.Canceled, false},
		"plain":              {errors.New("boom"), false},
		"nil":                {nil, false},
	} {
		if got := isTransientNetworkError(tc.err); got != tc.want {
			t.Errorf("%s: isTransientNetworkError = %v, want %v", name, got, tc.want)
		}
	}
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func websiteRegion(policy map[string]string, policyErr map[string]error, websites ...string) *fakeBucketsS3Client {
	c := &fakeBucketsS3Client{websiteConfigured: map[string]bool{}, purposeByBucket: map[string]string{}, policyByBucket: policy, policyErrByBucket: policyErr}
	for _, w := range websites {
		c.websiteConfigured[w] = true
	}
	return c
}

const campusPolicy = `{"Version":"2012-10-17","Statement":[{"Sid":"Campus","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::site/*","Condition":{"IpAddress":{"aws:SourceIp":"131.215.0.0/16"}}},{"Sid":"TkHome","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::site/*","Condition":{"IpAddress":{"aws:SourceIp":"203.0.113.7/32"}}}]}`

func listOne(t *testing.T, region *fakeBucketsS3Client, name string) Bucket {
	t.Helper()
	cp := &fakeBucketsS3Client{
		buckets:          []types.Bucket{{Name: aws.String(name)}},
		locationByBucket: map[string]types.BucketLocationConstraint{name: "us-west-2"},
	}
	got, err := ListBuckets(context.Background(), cp, newBucketsClient(map[string]*fakeBucketsS3Client{"us-west-2": region}))
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v err=%v", got, err)
	}
	return got[0]
}

func TestListBuckets_WebsiteBucketAccess(t *testing.T) {
	b := listOne(t, websiteRegion(map[string]string{"site": campusPolicy}, nil, "site"), "site")
	if b.Access != AccessRestricted || b.AccessCIDRs != "131.215.0.0/16,203.0.113.7/32" || b.AccessOther != 0 {
		t.Errorf("restricted: %+v", b)
	}
	b = listOne(t, websiteRegion(nil, nil, "site"), "site")
	if b.Access != AccessNone || b.AccessCIDRs != "" {
		t.Errorf("no policy: %+v", b)
	}
	other := `{"Version":"2012-10-17","Statement":[{"Sid":"Pub","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::site/*"}]}`
	b = listOne(t, websiteRegion(map[string]string{"site": other}, nil, "site"), "site")
	if b.Access != AccessOther || b.AccessOther != 1 {
		t.Errorf("other policy: %+v", b)
	}
	mixed := campusPolicy[:len(campusPolicy)-2] + `,{"Sid":"Pub","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::site/*"}]}`
	b = listOne(t, websiteRegion(map[string]string{"site": mixed}, nil, "site"), "site")
	if b.Access != AccessRestricted || b.AccessOther != 1 {
		t.Errorf("restricted plus other: %+v", b)
	}
}

func TestListBuckets_NonWebsiteBucketIsNotAskedForItsPolicy(t *testing.T) {
	region := websiteRegion(map[string]string{"plain": campusPolicy}, nil)
	b := listOne(t, region, "plain")
	if b.Access != AccessNotChecked || len(region.getBucketPolicyCalls) != 0 {
		t.Errorf("a non-website bucket got Access %q after %d policy reads", b.Access, len(region.getBucketPolicyCalls))
	}
}

func TestListBuckets_PolicyReadFailureIsUnknownNotAnError(t *testing.T) {
	denied := &smithy.GenericAPIError{Code: "AccessDenied", Message: "denied"}
	b := listOne(t, websiteRegion(nil, map[string]error{"site": denied}, "site"), "site")
	if b.Access != AccessUnknown {
		t.Errorf("a denied policy read must show unknown, got %+v", b)
	}
}

func (f *fakeBucketsS3Client) GetBucketPolicy(ctx context.Context, params *s3.GetBucketPolicyInput, optFns ...func(*s3.Options)) (*s3.GetBucketPolicyOutput, error) {
	name := aws.ToString(params.Bucket)
	f.mu.Lock()
	f.getBucketPolicyCalls = append(f.getBucketPolicyCalls, name)
	f.mu.Unlock()
	if err := f.policyErrByBucket[name]; err != nil {
		return nil, err
	}
	doc := f.policyByBucket[name]
	if doc == "" {
		return nil, &smithy.GenericAPIError{Code: "NoSuchBucketPolicy", Message: "none"}
	}
	return &s3.GetBucketPolicyOutput{Policy: aws.String(doc)}, nil
}

const publicReadPolicy = `{"Version":"2012-10-17","Statement":[{"Sid":"Pub","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::site/*"}]}`

func TestListBuckets_OtherPolicyIsSplitByS3sPublicVerdict(t *testing.T) {
	r := websiteRegion(map[string]string{"site": publicReadPolicy}, nil, "site")
	r.policyPublicByBucket = map[string]bool{"site": true}
	if b := listOne(t, r, "site"); b.Access != AccessOther || b.PolicyPublic != PolicyPublicYes {
		t.Errorf("public: %+v", b)
	}
	r = websiteRegion(map[string]string{"site": publicReadPolicy}, nil, "site")
	r.policyPublicByBucket = map[string]bool{"site": false}
	if b := listOne(t, r, "site"); b.PolicyPublic != PolicyPublicNo {
		t.Errorf("not public: %+v", b)
	}
	r = websiteRegion(map[string]string{"site": publicReadPolicy}, nil, "site")
	r.policyStatusErrByBucket = map[string]error{"site": &smithy.GenericAPIError{Code: "AccessDenied", Message: "denied"}}
	if b := listOne(t, r, "site"); b.PolicyPublic != PolicyPublicUnknown || b.Access != AccessOther {
		t.Errorf("a denied status read must be unknown, not an error: %+v", b)
	}
}

func TestListBuckets_RestrictedPlusOtherAsksS3IfItIsPublic(t *testing.T) {
	mixed := campusPolicy[:len(campusPolicy)-2] + `,{"Sid":"Pub","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::site/*"}]}`
	r := websiteRegion(map[string]string{"site": mixed}, nil, "site")
	r.policyPublicByBucket = map[string]bool{"site": true}
	b := listOne(t, r, "site")
	if b.Access != AccessRestricted || b.AccessOther != 1 || b.PolicyPublic != PolicyPublicYes {
		t.Errorf("a restriction beside a public statement is public: %+v", b)
	}
}

func TestListBuckets_StatusIsReadOnlyWhenThereAreOtherStatements(t *testing.T) {
	for name, pol := range map[string]string{"restricted only": campusPolicy, "no policy": ""} {
		r := websiteRegion(map[string]string{"site": pol}, nil, "site")
		b := listOne(t, r, "site")
		if len(r.getBucketPolicyStatusCalls) != 0 || b.PolicyPublic != PolicyPublicNotChecked {
			t.Errorf("%s: %d status reads, PolicyPublic %q", name, len(r.getBucketPolicyStatusCalls), b.PolicyPublic)
		}
	}
	r := websiteRegion(nil, nil)
	listOne(t, r, "plain")
	if len(r.getBucketPolicyStatusCalls) != 0 {
		t.Error("a non-website bucket was asked for its policy status")
	}
}

func (f *fakeBucketsS3Client) GetBucketPolicyStatus(ctx context.Context, params *s3.GetBucketPolicyStatusInput, optFns ...func(*s3.Options)) (*s3.GetBucketPolicyStatusOutput, error) {
	name := aws.ToString(params.Bucket)
	f.mu.Lock()
	f.getBucketPolicyStatusCalls = append(f.getBucketPolicyStatusCalls, name)
	f.mu.Unlock()
	if err := f.policyStatusErrByBucket[name]; err != nil {
		return nil, err
	}
	return &s3.GetBucketPolicyStatusOutput{PolicyStatus: &types.PolicyStatus{IsPublic: aws.Bool(f.policyPublicByBucket[name])}}, nil
}

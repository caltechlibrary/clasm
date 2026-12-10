package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/bucketaccess"
	"github.com/caltechlibrary/clasm/internal/config"
)

// create-bucket (DR-0214): the four kinds of bucket the group runs, one core shared
// by the menu's Create Bucket and `clasm s3 create-bucket`. Every kind makes the
// bucket with all four Block Public Access settings on and tags it; the kind then
// adds only what it needs, the policy last, so a failure part way leaves a private
// bucket. A bucket that already exists is never changed except for a missing
// policy, the last step, which a second run finishes.

// The kinds of bucket create-bucket makes.
const (
	KindPrivate           = "private"            // backups and internal data: private, no website
	KindWebsiteCampus     = "website-campus"     // website readable only from the campus network (DR-0213)
	KindWebsitePublic     = "website-public"     // website readable by anyone: DR-0030's explicit opt-out
	KindWebsiteCloudFront = "website-cloudfront" // private; one CloudFront distribution may read it
)

// BucketKinds lists the kinds in the order the menu and the help show them.
var BucketKinds = []string{KindPrivate, KindWebsiteCampus, KindWebsitePublic, KindWebsiteCloudFront}

var (
	privatePurposes       = []string{"internal", "backup"}
	distributionIDPattern = regexp.MustCompile(`^E[A-Z0-9]{5,20}$`)
	accountIDPattern      = regexp.MustCompile(`^[0-9]{12}$`)
)

// CreateSpec is everything create-bucket needs to make one bucket.
type CreateSpec struct {
	Kind        string
	Name        string
	Region      string
	Environment string // required; the DR-0193 values
	Purpose     string // private only: internal (default) or backup
	// IndexDocument and ErrorDocument are for the two kinds that configure website
	// hosting; they default to index.html and error.html.
	IndexDocument, ErrorDocument string
	// Allow are extra source CIDRs for website-campus, each with a label; the campus
	// block is always first.
	Allow []accessEntry
	// DistributionID (website-cloudfront) is optional at creation: the distribution
	// needs the bucket first. AccountID builds its ARN.
	DistributionID, AccountID string
	OriginTag                 config.OriginTagConfig
}

// createOpts carries the confirmation gate. Confirm is asked, with the plan, before
// anything is created for a kind that makes a bucket world-readable; nil declines.
type createOpts struct {
	Confirm func(question string, plan []string) (bool, error)
}

func needsConfirmation(kind string) bool { return kind == KindWebsitePublic }

func hostsWebsite(kind string) bool { return kind == KindWebsiteCampus || kind == KindWebsitePublic }

// prepareCreateSpec validates spec and fills its defaults, before any AWS call.
func prepareCreateSpec(s CreateSpec) (CreateSpec, error) {
	if !slices.Contains(BucketKinds, s.Kind) {
		return s, fmt.Errorf("unknown kind %q: the kinds are %s", s.Kind, strings.Join(BucketKinds, ", "))
	}
	if err := validateBucketName(s.Name); err != nil {
		return s, err
	}
	if s.Region == "" {
		return s, fmt.Errorf("a region is required")
	}
	if s.Environment == "" {
		return s, fmt.Errorf("an environment is required: one of %s", environmentList())
	}
	if err := validateEnvironment(s.Environment); err != nil {
		return s, fmt.Errorf("environment %q: %w", s.Environment, err)
	}
	switch s.Kind {
	case KindPrivate:
		if s.Purpose == "" {
			s.Purpose = "internal"
		}
		if !slices.Contains(privatePurposes, s.Purpose) {
			return s, fmt.Errorf("purpose %q: a private bucket is %s", s.Purpose, strings.Join(privatePurposes, " or "))
		}
	default:
		if s.Purpose != "" && s.Purpose != "website" {
			return s, fmt.Errorf("purpose applies to private buckets only: a %s bucket is tagged website", s.Kind)
		}
		s.Purpose = "website"
	}
	if hostsWebsite(s.Kind) {
		if s.IndexDocument == "" {
			s.IndexDocument = "index.html"
		}
		if s.ErrorDocument == "" {
			s.ErrorDocument = "error.html"
		}
	} else if s.IndexDocument != "" || s.ErrorDocument != "" {
		return s, fmt.Errorf("a %s bucket does not configure website hosting, so it takes no index or error document", s.Kind)
	}
	if s.Kind == KindWebsiteCampus {
		if isProtectedEnvironment(s.Environment) {
			return s, fmt.Errorf("a campus-only website bucket cannot be Environment=%s: Restrict Website Access refuses such buckets (production goes through CloudFront)", s.Environment)
		}
		entries := []accessEntry{{CIDR: campusCIDR, Label: "Campus"}}
		for _, e := range s.Allow {
			if strings.TrimSpace(e.Label) == "" {
				return s, fmt.Errorf("--allow %s needs a label saying whose it is and why", e.CIDR)
			}
			var err error
			if entries, _, err = addAccessEntry(entries, e); err != nil {
				return s, err
			}
		}
		s.Allow = entries
	} else if len(s.Allow) > 0 {
		return s, fmt.Errorf("--allow is for website-campus buckets only")
	}
	if s.Kind == KindWebsiteCloudFront {
		if s.DistributionID != "" {
			if !distributionIDPattern.MatchString(s.DistributionID) {
				return s, fmt.Errorf("distribution %q is not a CloudFront distribution ID (such as E1ABCDEF23GHIJ)", s.DistributionID)
			}
			if !accountIDPattern.MatchString(s.AccountID) {
				return s, fmt.Errorf("the AWS account ID is needed to build the distribution's ARN")
			}
		}
	} else if s.DistributionID != "" {
		return s, fmt.Errorf("a distribution is for website-cloudfront buckets only")
	}
	return s, nil
}

// desiredPolicy is the bucket policy the kind ends with, "" for none (a
// website-cloudfront bucket before its distribution is named).
func desiredPolicy(s CreateSpec) (string, error) {
	var stmt bucketaccess.Statement
	switch s.Kind {
	case KindWebsiteCampus:
		return buildAccessPolicy(s.Name, "", s.Allow)
	case KindWebsitePublic:
		stmt = bucketaccess.Statement{Sid: "PublicRead", Effect: "Allow", Principal: "*", Action: "s3:GetObject", Resource: "arn:aws:s3:::" + s.Name + "/*"}
	case KindWebsiteCloudFront:
		if s.DistributionID == "" {
			return "", nil
		}
		stmt = bucketaccess.Statement{
			Sid: "AllowCloudFrontServicePrincipalReadOnly", Effect: "Allow",
			Principal: map[string]string{"Service": "cloudfront.amazonaws.com"},
			Action:    "s3:GetObject", Resource: "arn:aws:s3:::" + s.Name + "/*",
			Condition: map[string]map[string]any{"StringEquals": {"AWS:SourceArn": cloudfrontDistributionArn(s.AccountID, "", s.DistributionID)}},
		}
	default:
		return "", nil
	}
	out, err := json.MarshalIndent(map[string]any{"Version": "2012-10-17", "Statement": []bucketaccess.Statement{stmt}}, "", "  ")
	return string(out), err
}

func allOnBlockConfig() types.PublicAccessBlockConfiguration {
	return types.PublicAccessBlockConfiguration{
		BlockPublicAcls: aws.Bool(true), IgnorePublicAcls: aws.Bool(true),
		BlockPublicPolicy: aws.Bool(true), RestrictPublicBuckets: aws.Bool(true),
	}
}

// desiredBlock is the Public Access Block the kind ends with: all on, except that a
// public website turns off the two settings that govern policies.
func desiredBlock(s CreateSpec) types.PublicAccessBlockConfiguration {
	b := allOnBlockConfig()
	if s.Kind == KindWebsitePublic {
		b.BlockPublicPolicy, b.RestrictPublicBuckets = aws.Bool(false), aws.Bool(false)
	}
	return b
}

func blocksEqual(a *types.PublicAccessBlockConfiguration, b types.PublicAccessBlockConfiguration) bool {
	return a != nil && aws.ToBool(a.BlockPublicAcls) == aws.ToBool(b.BlockPublicAcls) &&
		aws.ToBool(a.IgnorePublicAcls) == aws.ToBool(b.IgnorePublicAcls) &&
		aws.ToBool(a.BlockPublicPolicy) == aws.ToBool(b.BlockPublicPolicy) &&
		aws.ToBool(a.RestrictPublicBuckets) == aws.ToBool(b.RestrictPublicBuckets)
}

func policiesEqual(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

func tagSetFor(s CreateSpec) []types.Tag {
	tags := []types.Tag{
		{Key: aws.String("Purpose"), Value: aws.String(s.Purpose)},
		{Key: aws.String("Environment"), Value: aws.String(s.Environment)},
	}
	if s.OriginTag.Key != "" && s.OriginTag.DLDValue != "" {
		tags = append(tags, types.Tag{Key: aws.String(s.OriginTag.Key), Value: aws.String(s.OriginTag.DLDValue)})
	}
	return tags
}

// createPlan is what the kind does to a new bucket, one line per step.
func createPlan(s CreateSpec) []string {
	plan := []string{
		fmt.Sprintf("create bucket %s in %s", s.Name, s.Region),
		"turn all four Block Public Access settings on",
		fmt.Sprintf("tag it Purpose=%s, Environment=%s", s.Purpose, s.Environment),
	}
	if hostsWebsite(s.Kind) {
		plan = append(plan, fmt.Sprintf("configure static website hosting (index %s, error %s)", s.IndexDocument, s.ErrorDocument))
	}
	return append(plan, policyPlan(s)...)
}

func policyPlan(s CreateSpec) []string {
	switch s.Kind {
	case KindWebsiteCampus:
		plan := []string{"allow s3:GetObject only from:"}
		for _, e := range s.Allow {
			plan = append(plan, fmt.Sprintf("    %-20s %s", e.CIDR, e.Label))
		}
		return plan
	case KindWebsitePublic:
		return []string{
			"WORLD-READABLE: anyone on the internet can read every object in this bucket (s3:GetObject, no condition)",
			"turn off BlockPublicPolicy and RestrictPublicBuckets on this bucket only (the two ACL settings stay on)",
		}
	case KindWebsiteCloudFront:
		if s.DistributionID == "" {
			return []string{"no website hosting (CloudFront's origin access control needs the REST endpoint)", "no bucket policy yet: add it after the distribution exists, with --distribution"}
		}
		return []string{"no website hosting (CloudFront's origin access control needs the REST endpoint)",
			"allow only CloudFront distribution " + s.DistributionID + " to read it (AWS:SourceArn)"}
	}
	return nil
}

func bucketExists(ctx context.Context, client awsclient.S3API, name string) (bool, error) {
	_, err := client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(name)})
	if err == nil {
		return true, nil
	}
	if isS3ErrorCode(err, "NotFound") || isS3ErrorCode(err, "NoSuchBucket") {
		return false, nil
	}
	return false, fmt.Errorf("checking whether bucket %s exists (a name another account owns reads as forbidden): %w", name, err)
}

// compareExisting reports how an existing bucket differs from the kind, and whether
// only the policy step is outstanding (the bucket is otherwise exactly as new).
func compareExisting(ctx context.Context, client awsclient.S3API, s CreateSpec) (diffs []string, policyPending bool, err error) {
	tags := map[string]string{}
	if out, terr := client.GetBucketTagging(ctx, &s3.GetBucketTaggingInput{Bucket: aws.String(s.Name)}); terr == nil {
		for _, t := range out.TagSet {
			tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
		}
	} else if !isS3ErrorCode(terr, "NoSuchTagSet") {
		return nil, false, fmt.Errorf("reading the tags of bucket %s: %w", s.Name, terr)
	}
	for _, k := range []string{"Purpose", "Environment"} {
		want := map[string]string{"Purpose": s.Purpose, "Environment": s.Environment}[k]
		if tags[k] != want {
			diffs = append(diffs, fmt.Sprintf("tag %s is %q, want %q", k, tags[k], want))
		}
	}

	site, serr := client.GetBucketWebsite(ctx, &s3.GetBucketWebsiteInput{Bucket: aws.String(s.Name)})
	hasSite := serr == nil
	if serr != nil && !isS3ErrorCode(serr, "NoSuchWebsiteConfiguration") {
		return nil, false, fmt.Errorf("reading the website configuration of bucket %s: %w", s.Name, serr)
	}
	switch {
	case hostsWebsite(s.Kind) && !hasSite:
		diffs = append(diffs, "it has no website hosting")
	case hostsWebsite(s.Kind):
		if aws.ToString(site.IndexDocument.Suffix) != s.IndexDocument || (site.ErrorDocument != nil && aws.ToString(site.ErrorDocument.Key) != s.ErrorDocument) || site.ErrorDocument == nil {
			diffs = append(diffs, "its website index or error document differs")
		}
	case hasSite:
		diffs = append(diffs, fmt.Sprintf("it has website hosting, which a %s bucket does not", s.Kind))
	}

	st, err := readAccessState(ctx, client, s.Name)
	if err != nil {
		return nil, false, err
	}
	want, err := desiredPolicy(s)
	if err != nil {
		return nil, false, err
	}
	switch {
	case s.Kind == KindWebsiteCloudFront && s.DistributionID == "":
		if !blocksEqual(st.Block, allOnBlockConfig()) {
			diffs = append(diffs, "Block Public Access is not all on")
		}
	case want == "":
		if st.PolicyDoc != "" {
			diffs = append(diffs, "it has a bucket policy")
		}
		if !blocksEqual(st.Block, allOnBlockConfig()) {
			diffs = append(diffs, "Block Public Access is not all on")
		}
	case policiesEqual(st.PolicyDoc, want) && blocksEqual(st.Block, desiredBlock(s)):
	case st.PolicyDoc == "" && blocksEqual(st.Block, allOnBlockConfig()):
		policyPending = true
	default:
		diffs = append(diffs, "its bucket policy or Block Public Access differs (restrict-website-access changes an existing bucket)")
	}
	return diffs, policyPending && len(diffs) == 0, nil
}

// createBucketKind makes the bucket (or finishes its policy) for spec.
func createBucketKind(ctx context.Context, w io.Writer, client awsclient.S3API, spec CreateSpec, o createOpts) error {
	s, err := prepareCreateSpec(spec)
	if err != nil {
		return err
	}
	exists, err := bucketExists(ctx, client, s.Name)
	if err != nil {
		return err
	}
	if exists {
		return finishExisting(ctx, w, client, s, o)
	}

	if needsConfirmation(s.Kind) {
		ok, err := o.confirm(fmt.Sprintf("Create bucket %s as a PUBLIC website?", s.Name), createPlan(s))
		if err != nil || !ok {
			return err
		}
	}
	createInput := &s3.CreateBucketInput{Bucket: aws.String(s.Name)}
	// us-east-1 is S3's implicit region: an explicit LocationConstraint is rejected there.
	if s.Region != "us-east-1" {
		createInput.CreateBucketConfiguration = &types.CreateBucketConfiguration{LocationConstraint: types.BucketLocationConstraint(s.Region)}
	}
	if _, err := client.CreateBucket(ctx, createInput); err != nil {
		return fmt.Errorf("creating bucket %s: %w", s.Name, err)
	}
	steps := func(what string, err error) error {
		return fmt.Errorf("bucket %s was created and is private, but %s failed: %w", s.Name, what, err)
	}
	if err := putBlock(ctx, client, s.Name, allOnBlockConfig()); err != nil {
		return steps("turning Block Public Access on", err)
	}
	if _, err := client.PutBucketTagging(ctx, &s3.PutBucketTaggingInput{Bucket: aws.String(s.Name), Tagging: &types.Tagging{TagSet: tagSetFor(s)}}); err != nil {
		return steps("tagging", err)
	}
	if hostsWebsite(s.Kind) {
		if _, err := client.PutBucketWebsite(ctx, &s3.PutBucketWebsiteInput{
			Bucket: aws.String(s.Name),
			WebsiteConfiguration: &types.WebsiteConfiguration{
				IndexDocument: &types.IndexDocument{Suffix: aws.String(s.IndexDocument)},
				ErrorDocument: &types.ErrorDocument{Key: aws.String(s.ErrorDocument)},
			},
		}); err != nil {
			return steps("configuring website hosting", err)
		}
	}
	if err := applyPolicyStep(ctx, w, client, s); err != nil {
		return steps("the policy step", err)
	}
	fmt.Fprintf(w, "Created bucket %s in %s (%s, Environment=%s).\n", s.Name, s.Region, s.Kind, s.Environment)
	return nil
}

func (o createOpts) confirm(question string, plan []string) (bool, error) {
	if o.Confirm == nil {
		return false, fmt.Errorf("this kind needs a confirmation and none can be asked")
	}
	return o.Confirm(question, plan)
}

// finishExisting handles a bucket that already exists: refuse if it differs, do
// nothing if it matches, finish the policy if only that is missing.
func finishExisting(ctx context.Context, w io.Writer, client awsclient.S3API, s CreateSpec, o createOpts) error {
	diffs, pending, err := compareExisting(ctx, client, s)
	if err != nil {
		return err
	}
	if len(diffs) > 0 {
		return fmt.Errorf("bucket %s already exists and is not a %s bucket: %s; create-bucket changes only a missing policy on an existing bucket", s.Name, s.Kind, strings.Join(diffs, "; "))
	}
	if !pending {
		fmt.Fprintf(w, "Bucket %s already exists as a %s bucket; nothing to do.\n", s.Name, s.Kind)
		return nil
	}
	if needsConfirmation(s.Kind) {
		ok, err := o.confirm(fmt.Sprintf("Finish bucket %s as a PUBLIC website?", s.Name), policyPlan(s))
		if err != nil || !ok {
			return err
		}
	}
	if err := applyPolicyStep(ctx, w, client, s); err != nil {
		return fmt.Errorf("finishing the policy of bucket %s: %w", s.Name, err)
	}
	fmt.Fprintf(w, "Bucket %s already existed; its policy is now in place.\n", s.Name)
	return nil
}

// applyPolicyStep is the last step: the kind's Public Access Block and policy.
func applyPolicyStep(ctx context.Context, w io.Writer, client awsclient.S3API, s CreateSpec) error {
	doc, err := desiredPolicy(s)
	if err != nil {
		return err
	}
	if doc == "" {
		if s.Kind == KindWebsiteCloudFront {
			fmt.Fprintf(w, "Bucket %s has no policy yet. Make the CloudFront distribution (an origin access control on this bucket's REST endpoint), then run this command again with --distribution ID to add the policy.\n", s.Name)
		}
		return nil
	}
	relaxed := s.Kind == KindWebsitePublic
	if relaxed {
		if err := putBlock(ctx, client, s.Name, desiredBlock(s)); err != nil {
			return fmt.Errorf("relaxing Block Public Access: %w", err)
		}
	}
	if _, err := client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{Bucket: aws.String(s.Name), Policy: aws.String(doc)}); err != nil {
		if relaxed {
			_ = putBlock(ctx, client, s.Name, allOnBlockConfig()) // best effort: back to private
		}
		if s.Kind == KindWebsiteCampus && isS3ErrorCode(err, "AccessDenied") {
			return fmt.Errorf("%w (S3 may count the policy as public: restrict-website-access --relax-public-access-block is the explicit route)", err)
		}
		return err
	}
	return nil
}

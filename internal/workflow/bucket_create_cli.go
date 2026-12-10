package workflow

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
)

// `clasm s3 create-bucket` (DR-0214): the command-line form of Create Bucket, one
// leaf with the kind as a word. website-public is the one kind that needs a
// confirmation, DR-0030's explicit opt-out: a dry run until --confirm NAME.

// CreateBucketCLISlug is the leaf's cliSlug (DR-0177's mechanical rule applied to
// the menu label "Create Bucket").
const CreateBucketCLISlug = "create-bucket"

// CreateBucketUsage is the form's usage, repeated in every usage error.
var CreateBucketUsage = "usage: clasm s3 " + CreateBucketCLISlug + " [--region REGION] --environment ENV [--purpose internal|backup]\n" +
	"           [--index-document DOC] [--error-document DOC] [--allow CIDR=LABEL]... [--distribution ID]\n" +
	"           [--confirm BUCKET] KIND BUCKET\n  kind: " + strings.Join(BucketKinds, ", ")

const createBucketHelp = `

Creates a bucket of one of the kinds the group runs. Every kind makes the bucket with
all four Block Public Access settings on and tags it Purpose, Environment and Origin;
the kind then adds only what it needs, the policy last, so a failure part way leaves a
private bucket. Options come before the kind and the name.

  private              backups and internal data: private, no website
  website-campus       website readable only from the campus network (131.215.0.0/16,
                       plus --allow); Block Public Access stays on
  website-public       website readable by anyone, with no CloudFront: needs --confirm
  website-cloudfront   private; one CloudFront distribution may read it (no website
                       hosting: CloudFront's origin access control needs the REST endpoint)

  --environment ENV       required: production, staged, development or test
  --region REGION         one of the configured regions (default: the first)
  --purpose P             private only: internal (default) or backup
  --index-document DOC    website kinds; default index.html
  --error-document DOC    website kinds; default error.html
  --allow CIDR=LABEL      website-campus only, repeatable: another source address, with
                          whose it is and why (a /32 for one person)
  --distribution ID       website-cloudfront only: the CloudFront distribution ID. It is
                          optional at creation because the distribution needs the bucket
                          first; run the command again with it to add the policy.
  --confirm BUCKET        website-public only: the bucket name, exactly. Without it a
                          terminal is asked to type the name, and with no terminal the
                          plan is printed and nothing is changed (exit 0).

A bucket that already exists is never changed, except that a missing policy is added:
one that matches the kind in everything but its policy gets the policy, one that matches
fully is left alone (exit 0), and one that differs is refused and the differences named.
`

// CreateBucketOptions are the form's parsed arguments.
type CreateBucketOptions struct {
	Spec     CreateSpec
	Confirms []string
}

// ParseCreateBucketArgs parses the leaf's arguments. Every problem (an unknown kind,
// a missing environment, an option the kind does not take, a bad name, CIDR or
// distribution) is a *UsageError raised before AWS is touched; --help is a
// *HelpRequested. The region and account are the runner's to supply.
//
// @param args {[]string} the arguments after the leaf name
// @returns {CreateBucketOptions, error} the options, or a usage error or help request
// @example
//
//	o, err := ParseCreateBucketArgs([]string{"--environment", "test", "private", "my-data"})
func ParseCreateBucketArgs(args []string) (CreateBucketOptions, error) {
	usage := func(format string, a ...any) error {
		return &UsageError{Msg: fmt.Sprintf("%s: %s\n%s", CreateBucketCLISlug, fmt.Sprintf(format, a...), CreateBucketUsage)}
	}
	fs := flag.NewFlagSet(CreateBucketCLISlug, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var s CreateSpec
	var confirms []string
	fs.StringVar(&s.Region, "region", "", "")
	fs.StringVar(&s.Environment, "environment", "", "")
	fs.StringVar(&s.Purpose, "purpose", "", "")
	fs.StringVar(&s.IndexDocument, "index-document", "", "")
	fs.StringVar(&s.ErrorDocument, "error-document", "", "")
	fs.StringVar(&s.DistributionID, "distribution", "", "")
	fs.Func("allow", "", func(v string) error {
		cidr, label, ok := strings.Cut(v, "=")
		if !ok || strings.TrimSpace(label) == "" {
			return fmt.Errorf("%q is not CIDR=LABEL (a label saying whose it is and why is required)", v)
		}
		s.Allow = append(s.Allow, accessEntry{CIDR: strings.TrimSpace(cidr), Label: strings.TrimSpace(label)})
		return nil
	})
	fs.Func("confirm", "", func(v string) error {
		if v == "" {
			return errors.New("--confirm needs a value")
		}
		confirms = append(confirms, v)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return CreateBucketOptions{}, &HelpRequested{Usage: CreateBucketUsage + createBucketHelp}
		}
		return CreateBucketOptions{}, usage("%v", err)
	}
	words := fs.Args()
	if len(words) != 2 {
		return CreateBucketOptions{}, usage("want a kind and a bucket name, got %d words", len(words))
	}
	s.Kind, s.Name = words[0], words[1]
	if len(confirms) > 0 && !needsConfirmation(s.Kind) {
		return CreateBucketOptions{}, usage("--confirm is for %s only; a %s bucket is made without one", KindWebsitePublic, s.Kind)
	}
	// Validate everything that needs no AWS: the region and account stand in.
	probe := s
	probe.Region, probe.AccountID = "us-west-2", "000000000000"
	if _, err := prepareCreateSpec(probe); err != nil {
		return CreateBucketOptions{}, usage("%v", err)
	}
	return CreateBucketOptions{Spec: s, Confirms: confirms}, nil
}

// RunCreateBucketCLI is `clasm s3 create-bucket`. The region defaults to the first
// configured one and must be one of them (a usage error otherwise). A --confirm that
// is not the bucket's name is a usage error before any AWS call. interactive says a
// terminal is attached; input and output drive its prompt in tests and are nil in
// production.
func RunCreateBucketCLI(ctx context.Context, w io.Writer, regions []string, accountID string, originTag config.OriginTagConfig, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), opts CreateBucketOptions, interactive bool, input io.Reader, output io.Writer) error {
	s := opts.Spec
	if s.Region == "" && len(regions) > 0 {
		s.Region = regions[0]
	}
	if !slices.Contains(regions, s.Region) {
		return &UsageError{Msg: fmt.Sprintf("%s: region %q is not one of the configured regions (%s)\n%s", CreateBucketCLISlug, s.Region, strings.Join(regions, ", "), CreateBucketUsage)}
	}
	s.AccountID, s.OriginTag = accountID, originTag
	gate := Gate{Name: s.Name, Kind: "S3 bucket", Confirms: opts.Confirms, Interactive: interactive}
	if err := gate.CheckConfirm(); err != nil {
		return err
	}
	client, err := newS3Client(ctx, s.Region)
	if err != nil {
		return err
	}
	return createBucketKind(ctx, w, client, s, createOpts{
		Confirm: func(question string, plan []string) (bool, error) {
			g := gate
			g.Plan, g.Summary = plan, strings.TrimSuffix(question, "?")
			decision, err := g.Decide(w, input, output)
			return decision == GateProceed, err
		},
	})
}

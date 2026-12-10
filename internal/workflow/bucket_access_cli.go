package workflow

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/inventory"
	"github.com/caltechlibrary/clasm/internal/ui"
)

// `clasm s3 restrict-website-access <verb>` is the command-line form of the S3
// menu's "Restrict Website Access" (DR-0213). One leaf, four verbs, because the
// menu has one entry with five actions and the registry takes one slug per entry:
// show, add, remove and private (the menu's "Restrict to campus" is `add campus`).
// The changing verbs use the shared gate (DR-0180): a dry run until --confirm.

// RestrictWebsiteAccessCLISlug is the leaf's cliSlug (DR-0177's mechanical rule
// applied to the menu label).
const RestrictWebsiteAccessCLISlug = "restrict-website-access"

// RestrictWebsiteAccessUsage is the form's usage, repeated in every usage error.
const RestrictWebsiteAccessUsage = "usage: clasm s3 " + RestrictWebsiteAccessCLISlug + " show [-text|-json] <bucket>\n" +
	"       clasm s3 " + RestrictWebsiteAccessCLISlug + " add [--label TEXT] [--confirm BUCKET] [--relax-public-access-block] <bucket> <cidr|campus>\n" +
	"       clasm s3 " + RestrictWebsiteAccessCLISlug + " remove [--confirm BUCKET] <bucket> <cidr|campus>\n" +
	"       clasm s3 " + RestrictWebsiteAccessCLISlug + " private [--confirm BUCKET] <bucket>"

const restrictWebsiteAccessHelp = `

Limits who can read a test website bucket to a list of source CIDRs, by a bucket
policy that allows s3:GetObject only from them. Options come after the verb and
before the words.

  show      print the bucket's access: private, or restricted to which CIDRs
  add       allow one more CIDR (the word campus means 131.215.0.0/16, labelled
            Campus); a CIDR that is already there is left alone
  remove    drop one CIDR; the last one returns the bucket to private
  private   remove the restriction and turn all four Block Public Access
            settings back on

  --label TEXT                  whose the CIDR is and why; becomes the statement's
                                Sid (letters and digits). Required except for campus.
  --confirm BUCKET              apply without a prompt; the value must be the bucket
                                name. Without it a terminal is asked to type the name,
                                and with no terminal the plan is printed and nothing
                                is changed (exit 0).
  --relax-public-access-block   if S3 rejects the policy as public, turn off
                                BlockPublicPolicy and RestrictPublicBuckets for this
                                bucket only (the other two stay on) and retry.
  -text, -json                  output format of show

The old policy and Public Access Block are saved to ~/.clasm_preimages/ before any
write. Buckets tagged Environment production or staged are refused, --confirm or not.
`

// AccessCLIOptions are the form's parsed arguments.
type AccessCLIOptions struct {
	Verb     string // show, add, remove or private
	Bucket   string
	CIDR     string // normalized; for add and remove
	Label    string // for add
	Confirms []string
	Relax    bool
	Format   ui.Format
}

// ParseRestrictWebsiteAccessArgs parses the leaf's arguments. Every problem (an
// unknown verb, a missing bucket or CIDR, a bad or world-wide CIDR, a missing
// label, an option the verb does not take) is a *UsageError raised before AWS is
// touched; --help is a *HelpRequested.
//
// @param args {[]string} the arguments after the leaf name
// @returns {AccessCLIOptions, error} the options, or a usage error or help request
// @example
//
//	o, err := ParseRestrictWebsiteAccessArgs([]string{"add", "--label", "tk-home", "my-bucket", "203.0.113.7/32"})
func ParseRestrictWebsiteAccessArgs(args []string) (AccessCLIOptions, error) {
	const leaf = RestrictWebsiteAccessCLISlug
	usage := func(format string, a ...any) error {
		return &UsageError{Msg: fmt.Sprintf("%s: %s\n%s", leaf, fmt.Sprintf(format, a...), RestrictWebsiteAccessUsage)}
	}
	if len(args) == 0 {
		return AccessCLIOptions{}, usage("want a verb: show, add, remove or private")
	}
	verb, rest := args[0], args[1:]
	if verb == "-h" || verb == "-help" || verb == "--help" {
		return AccessCLIOptions{}, &HelpRequested{Usage: RestrictWebsiteAccessUsage + restrictWebsiteAccessHelp}
	}
	if verb != "show" && verb != "add" && verb != "remove" && verb != "private" {
		return AccessCLIOptions{}, usage("unknown verb %q; the verbs are show, add, remove and private", verb)
	}

	fs := flag.NewFlagSet(leaf+" "+verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asText, asJSON, relax bool
	var label string
	var confirms []string
	if verb == "show" {
		fs.BoolVar(&asText, "text", false, "")
		fs.BoolVar(&asJSON, "json", false, "")
	} else {
		fs.Func("confirm", "", func(v string) error {
			if v == "" {
				return errors.New("--confirm needs a value")
			}
			confirms = append(confirms, v)
			return nil
		})
	}
	if verb == "add" {
		fs.StringVar(&label, "label", "", "")
		fs.BoolVar(&relax, "relax-public-access-block", false, "")
	}
	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return AccessCLIOptions{}, &HelpRequested{Usage: RestrictWebsiteAccessUsage + restrictWebsiteAccessHelp}
		}
		return AccessCLIOptions{}, usage("%s: %v", verb, err)
	}
	if asText && asJSON {
		return AccessCLIOptions{}, usage("give only one of -text, -json")
	}
	words := fs.Args()
	want := 1
	if verb == "add" || verb == "remove" {
		want = 2
	}
	if len(words) != want {
		return AccessCLIOptions{}, usage("%s wants %d word(s) (%s), got %d", verb, want, map[int]string{1: "<bucket>", 2: "<bucket> <cidr|campus>"}[want], len(words))
	}
	o := AccessCLIOptions{Verb: verb, Bucket: words[0], Confirms: confirms, Relax: relax, Format: ui.FormatText}
	if asJSON {
		o.Format = ui.FormatJSON
	}
	if want == 2 {
		raw := words[1]
		if strings.EqualFold(raw, "campus") {
			raw = campusCIDR
			if label == "" {
				label = "Campus"
			}
		}
		cidr, err := normalizeCIDR(raw)
		if err != nil {
			return AccessCLIOptions{}, usage("%v", err)
		}
		o.CIDR = cidr
		if verb == "add" && label == "" {
			return AccessCLIOptions{}, usage("add needs --label TEXT saying whose %s is and why (only campus has a default)", cidr)
		}
		o.Label = label
	}
	return o, nil
}

// RunRestrictWebsiteAccessCLI is `clasm s3 restrict-website-access`. The bucket
// must be one the account lists (its region comes from there). A --confirm that
// is not the bucket's name is a usage error before any AWS call. interactive
// says a terminal is attached; input and output drive its prompt in tests and
// are nil in production. preimageDir is where pre-images are saved.
func RunRestrictWebsiteAccessCLI(ctx context.Context, w io.Writer, buckets []inventory.Bucket, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), opts AccessCLIOptions, preimageDir string, interactive bool, input io.Reader, output io.Writer) error {
	gate := Gate{Name: opts.Bucket, Kind: "S3 bucket", Confirms: opts.Confirms, Interactive: interactive}
	if err := gate.CheckConfirm(); err != nil {
		return err
	}
	var bucket *inventory.Bucket
	for i := range buckets {
		if buckets[i].Name == opts.Bucket {
			bucket = &buckets[i]
		}
	}
	if bucket == nil {
		return fmt.Errorf("no bucket named %q in this account (see: clasm s3 show-buckets)", opts.Bucket)
	}
	client, err := newS3Client(ctx, bucket.Region)
	if err != nil {
		return err
	}
	if opts.Verb == "show" {
		rep, err := reportBucketAccess(ctx, client, bucket.Name)
		if err != nil {
			return err
		}
		return writeAccessReport(w, rep, opts.Format)
	}

	o := accessOpts{
		Dir: preimageDir, Now: time.Now,
		Confirm: func(question string, plan []string) (bool, error) {
			g := gate
			g.Plan, g.Summary = plan, strings.TrimSuffix(question, "?")
			decision, err := g.Decide(w, input, output)
			return decision == GateProceed, err
		},
		Relax: func(string) (bool, error) {
			if opts.Relax {
				fmt.Fprintln(w, "S3 rejected the policy as public; turning off BlockPublicPolicy and RestrictPublicBuckets on this bucket (--relax-public-access-block).")
			}
			return opts.Relax, nil
		},
	}
	err = runAccessVerb(ctx, w, client, bucket.Name, opts, o)
	if errors.Is(err, errPolicyRejectedAsPublic) {
		err = fmt.Errorf("%w\nRe-run with --relax-public-access-block to turn off BlockPublicPolicy and RestrictPublicBuckets on this bucket only", err)
	}
	return err
}

func runAccessVerb(ctx context.Context, w io.Writer, client awsclient.S3API, bucket string, opts AccessCLIOptions, o accessOpts) error {
	if opts.Verb == "private" {
		return returnBucketToPrivate(ctx, w, client, bucket, o)
	}
	// The writes below refuse a production or staged bucket themselves; a remove
	// of a CIDR that is not there changes nothing, so it needs no refusal.
	st, err := readAccessState(ctx, client, bucket)
	if err != nil {
		return err
	}
	if opts.Verb == "add" {
		next, _, err := addAccessEntry(st.Entries, accessEntry{CIDR: opts.CIDR, Label: opts.Label})
		if err != nil {
			return err
		}
		return restrictBucketAccess(ctx, w, client, bucket, next, o)
	}
	next, found := removeAccessEntry(st.Entries, opts.CIDR)
	switch {
	case !found:
		fmt.Fprintf(w, "%s is not in bucket %s's list; nothing to do.\n", opts.CIDR, bucket)
		return nil
	case len(next) == 0:
		fmt.Fprintln(w, "That is the last CIDR; returning the bucket to private.")
		return returnBucketToPrivate(ctx, w, client, bucket, o)
	}
	return restrictBucketAccess(ctx, w, client, bucket, next, o)
}

// AccessPreimageDir is where the command line and the menu save pre-images:
// ~/.clasm_preimages, beside ~/.clasm_state. It cannot be under ~/.clasm, which is
// the config file.
func AccessPreimageDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".clasm_preimages"
	}
	return filepath.Join(home, ".clasm_preimages")
}

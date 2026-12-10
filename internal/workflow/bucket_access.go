package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/inventory"
	"github.com/caltechlibrary/clasm/internal/ui"
)

// Restrict Website Access: a bucket policy that lets s3:GetObject through only
// from a list of source CIDRs, so a test website bucket can be browsed from
// the campus network (and named exceptions) and by nobody else. It is not
// CloudFront and not for production buckets: those are refused.

// campusCIDR is Caltech's address block, the default entry.
const campusCIDR = "131.215.0.0/16"

// accessEntry is one allowed source range. Label says whose it is and why; it
// becomes the statement's Sid, so it is alphanumeric (see accessSid).
type accessEntry struct {
	CIDR  string `json:"cidr"`
	Label string `json:"label"`
}

// accessOpts carries what the operations need besides S3: where pre-images
// go, the clock for their names, and the confirmation gates (a Confirm in the
// menu, a Gate on the command line, a stub in tests).
type accessOpts struct {
	Dir string
	Now func() time.Time
	// Confirm is asked before a write, with the plan as one line per change. The
	// caller decides how the plan is shown and how the answer is gathered.
	Confirm func(question string, plan []string) (bool, error)
	// Relax is asked only when S3 rejects the policy as public: may
	// BlockPublicPolicy and RestrictPublicBuckets be turned off for this bucket?
	// Nil means ask Confirm with no plan.
	Relax func(question string) (bool, error)
}

// errPolicyRejectedAsPublic is why a policy write failed when the user did not
// allow the Public Access Block to be relaxed.
var errPolicyRejectedAsPublic = errors.New("S3 rejected the policy as public while BlockPublicPolicy is on")

// accessSid turns a label into a policy Sid (letters and digits only): words
// split on anything else, each capitalised. An empty label is "Entry".
func accessSid(label string) string {
	var b strings.Builder
	for _, word := range strings.FieldsFunc(label, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		r := []rune(word)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	if b.Len() == 0 {
		return "Entry"
	}
	return b.String()
}

// normalizeCIDR validates and masks a CIDR, refusing ranges wide enough to be
// the world (IPv4 wider than /8, IPv6 wider than /16, so never 0.0.0.0/0).
func normalizeCIDR(s string) (string, error) {
	_, n, err := net.ParseCIDR(strings.TrimSpace(s))
	if err != nil {
		return "", fmt.Errorf("%q is not a CIDR such as 203.0.113.7/32: %w", s, err)
	}
	ones, bits := n.Mask.Size()
	if (bits == 32 && ones < 8) || (bits == 128 && ones < 16) {
		return "", fmt.Errorf("%s is too wide to be a restriction", s)
	}
	return n.String(), nil
}

type accessStatement struct {
	Sid       string                    `json:"Sid"`
	Effect    string                    `json:"Effect"`
	Principal any                       `json:"Principal"`
	Action    any                       `json:"Action"`
	Resource  any                       `json:"Resource"`
	Condition map[string]map[string]any `json:"Condition,omitempty"`
}

// ourEntry reports whether raw is a statement this feature writes (Allow, "*",
// s3:GetObject on one bucket/* resource, one aws:SourceIp string) and returns
// its entry. Anything else, including a hand-written list of CIDRs, is foreign.
func ourEntry(raw json.RawMessage) (accessEntry, bool) {
	var s accessStatement
	if json.Unmarshal(raw, &s) != nil || s.Effect != "Allow" || s.Principal != "*" || s.Action != "s3:GetObject" {
		return accessEntry{}, false
	}
	if res, ok := s.Resource.(string); !ok || !strings.HasPrefix(res, "arn:aws:s3:::") || !strings.HasSuffix(res, "/*") {
		return accessEntry{}, false
	}
	if len(s.Condition) != 1 || len(s.Condition["IpAddress"]) != 1 {
		return accessEntry{}, false
	}
	cidr, ok := s.Condition["IpAddress"]["aws:SourceIp"].(string)
	if !ok {
		return accessEntry{}, false
	}
	return accessEntry{CIDR: cidr, Label: s.Sid}, true
}

func splitPolicy(doc string) (version string, ours []accessEntry, foreign []json.RawMessage, err error) {
	version = "2012-10-17"
	if strings.TrimSpace(doc) == "" {
		return version, nil, nil, nil
	}
	var p struct {
		Version   string
		Statement json.RawMessage
	}
	if err = json.Unmarshal([]byte(doc), &p); err != nil {
		return "", nil, nil, fmt.Errorf("the bucket policy is not valid JSON: %w", err)
	}
	if p.Version != "" {
		version = p.Version
	}
	var stmts []json.RawMessage
	if len(p.Statement) > 0 {
		if err = json.Unmarshal(p.Statement, &stmts); err != nil {
			// A single statement object is also legal policy JSON.
			stmts = []json.RawMessage{p.Statement}
			err = nil
		}
	}
	for _, raw := range stmts {
		if e, ok := ourEntry(raw); ok {
			ours = append(ours, e)
		} else {
			foreign = append(foreign, raw)
		}
	}
	return version, ours, foreign, nil
}

// parseAccessEntries returns the entries this feature wrote into doc and the
// number of other statements, which it never touches.
func parseAccessEntries(doc string) ([]accessEntry, int, error) {
	_, ours, foreign, err := splitPolicy(doc)
	return ours, len(foreign), err
}

// buildAccessPolicy returns existing with its restriction statements replaced
// by one statement per entry; foreign statements are kept as they were.
func buildAccessPolicy(bucket, existing string, entries []accessEntry) (string, error) {
	version, _, foreign, err := splitPolicy(existing)
	if err != nil {
		return "", err
	}
	stmts := append([]json.RawMessage{}, foreign...)
	seen := map[string]bool{}
	sids := map[string]int{}
	for _, e := range entries {
		cidr, err := normalizeCIDR(e.CIDR)
		if err != nil {
			return "", err
		}
		if seen[cidr] {
			continue
		}
		seen[cidr] = true
		sid := accessSid(e.Label)
		if sids[sid]++; sids[sid] > 1 {
			sid = fmt.Sprintf("%s%d", sid, sids[sid])
		}
		raw, err := json.Marshal(accessStatement{
			Sid: sid, Effect: "Allow", Principal: "*", Action: "s3:GetObject",
			Resource:  "arn:aws:s3:::" + bucket + "/*",
			Condition: map[string]map[string]any{"IpAddress": {"aws:SourceIp": cidr}},
		})
		if err != nil {
			return "", err
		}
		stmts = append(stmts, raw)
	}
	out, err := json.MarshalIndent(map[string]any{"Version": version, "Statement": stmts}, "", "  ")
	return string(out), err
}

// addAccessEntry adds e (validated, masked) unless its CIDR is already present.
func addAccessEntry(entries []accessEntry, e accessEntry) ([]accessEntry, bool, error) {
	cidr, err := normalizeCIDR(e.CIDR)
	if err != nil {
		return entries, false, err
	}
	for _, have := range entries {
		if have.CIDR == cidr {
			return entries, false, nil
		}
	}
	e.CIDR = cidr
	return append(slices.Clone(entries), e), true, nil
}

// removeAccessEntry drops the entry for cidr, reporting whether one was there.
func removeAccessEntry(entries []accessEntry, cidr string) ([]accessEntry, bool) {
	out := slices.DeleteFunc(slices.Clone(entries), func(e accessEntry) bool { return e.CIDR == cidr })
	return out, len(out) != len(entries)
}

func sameCIDRs(a, b []accessEntry) bool {
	cidrs := func(es []accessEntry) []string {
		var s []string
		for _, e := range es {
			s = append(s, e.CIDR)
		}
		slices.Sort(s)
		return s
	}
	return slices.Equal(cidrs(a), cidrs(b))
}

// accessState is a bucket's current access configuration.
type accessState struct {
	PolicyDoc string // "" when the bucket has no policy
	Entries   []accessEntry
	Foreign   int
	Block     *types.PublicAccessBlockConfiguration // nil when none is set
}

func readAccessState(ctx context.Context, client awsclient.S3API, bucket string) (accessState, error) {
	var st accessState
	pol, err := client.GetBucketPolicy(ctx, &s3.GetBucketPolicyInput{Bucket: aws.String(bucket)})
	switch {
	case err == nil:
		st.PolicyDoc = aws.ToString(pol.Policy)
	case isS3ErrorCode(err, "NoSuchBucketPolicy"):
	default:
		return st, fmt.Errorf("reading the policy of bucket %s: %w", bucket, err)
	}
	if st.Entries, st.Foreign, err = parseAccessEntries(st.PolicyDoc); err != nil {
		return st, err
	}
	pab, err := client.GetPublicAccessBlock(ctx, &s3.GetPublicAccessBlockInput{Bucket: aws.String(bucket)})
	switch {
	case err == nil:
		st.Block = pab.PublicAccessBlockConfiguration
	case isS3ErrorCode(err, "NoSuchPublicAccessBlockConfiguration"):
	default:
		return st, fmt.Errorf("reading the Public Access Block of bucket %s: %w", bucket, err)
	}
	return st, nil
}

func blockSummary(b *types.PublicAccessBlockConfiguration) string {
	if b == nil {
		return "not set"
	}
	var off []string
	for name, v := range map[string]*bool{"BlockPublicAcls": b.BlockPublicAcls, "IgnorePublicAcls": b.IgnorePublicAcls,
		"BlockPublicPolicy": b.BlockPublicPolicy, "RestrictPublicBuckets": b.RestrictPublicBuckets} {
		if !aws.ToBool(v) {
			off = append(off, name)
		}
	}
	slices.Sort(off)
	if len(off) == 0 {
		return "all four settings on"
	}
	return "off: " + strings.Join(off, ", ")
}

func printEntries(w io.Writer, entries []accessEntry) {
	for _, e := range entries {
		fmt.Fprintf(w, "  %-20s %s\n", e.CIDR, e.Label)
	}
}

// accessReport is a bucket's effective website access, for the screen and -json.
type accessReport struct {
	Bucket            string        `json:"bucket"`
	Restricted        bool          `json:"restricted"`
	CIDRs             []accessEntry `json:"cidrs"`
	OtherStatements   int           `json:"otherStatements"`
	BlockPublicAccess string        `json:"blockPublicAccess"`
	PolicyIsPublic    *bool         `json:"policyIsPublic,omitempty"`
}

func reportBucketAccess(ctx context.Context, client awsclient.S3API, bucket string) (accessReport, error) {
	st, err := readAccessState(ctx, client, bucket)
	if err != nil {
		return accessReport{}, err
	}
	rep := accessReport{Bucket: bucket, Restricted: len(st.Entries) > 0, CIDRs: st.Entries, OtherStatements: st.Foreign, BlockPublicAccess: blockSummary(st.Block)}
	if rep.CIDRs == nil {
		rep.CIDRs = []accessEntry{}
	}
	if st.PolicyDoc != "" {
		if ps, err := client.GetBucketPolicyStatus(ctx, &s3.GetBucketPolicyStatusInput{Bucket: aws.String(bucket)}); err == nil && ps.PolicyStatus != nil {
			rep.PolicyIsPublic = aws.Bool(aws.ToBool(ps.PolicyStatus.IsPublic))
		}
	}
	return rep, nil
}

func writeAccessReport(w io.Writer, rep accessReport, format ui.Format) error {
	if format == ui.FormatJSON {
		data, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "%s\n", data)
		return err
	}
	if !rep.Restricted {
		fmt.Fprintf(w, "Bucket %s: private (no source-address restriction policy).\n", rep.Bucket)
	} else {
		fmt.Fprintf(w, "Bucket %s: restricted to %d CIDR(s):\n", rep.Bucket, len(rep.CIDRs))
		printEntries(w, rep.CIDRs)
	}
	if rep.OtherStatements > 0 {
		fmt.Fprintf(w, "Other policy statements (left alone): %d\n", rep.OtherStatements)
	}
	fmt.Fprintf(w, "Block Public Access: %s\n", rep.BlockPublicAccess)
	if rep.PolicyIsPublic != nil {
		fmt.Fprintf(w, "S3 counts the policy as public: %t\n", *rep.PolicyIsPublic)
	}
	return nil
}

// showBucketAccess prints the effective state: restricted to which CIDRs or
// private, the Public Access Block, and whether S3 counts the policy public.
func showBucketAccess(ctx context.Context, w io.Writer, client awsclient.S3API, bucket string) error {
	rep, err := reportBucketAccess(ctx, client, bucket)
	if err != nil {
		return err
	}
	return writeAccessReport(w, rep, ui.FormatText)
}

// refuseProtectedBucket fails for a bucket tagged production or staged, and
// fails closed when the tags cannot be read.
func refuseProtectedBucket(ctx context.Context, client awsclient.S3API, bucket string) error {
	out, err := client.GetBucketTagging(ctx, &s3.GetBucketTaggingInput{Bucket: aws.String(bucket)})
	if err != nil {
		if isS3ErrorCode(err, "NoSuchTagSet") {
			return nil
		}
		return fmt.Errorf("reading the tags of bucket %s: %w", bucket, err)
	}
	for _, t := range out.TagSet {
		if aws.ToString(t.Key) == "Environment" && isProtectedEnvironment(aws.ToString(t.Value)) {
			return fmt.Errorf("bucket %s is tagged Environment=%s: restricting website access is for test buckets only; production goes through CloudFront", bucket, aws.ToString(t.Value))
		}
	}
	return nil
}

// savePreImage records the bucket's policy and Public Access Block before a
// write, so the change can be undone by hand.
func savePreImage(o accessOpts, bucket string, st accessState) (string, error) {
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(map[string]any{
		"bucket": bucket, "savedAt": o.Now().UTC().Format(time.RFC3339),
		"hadPolicy": st.PolicyDoc != "", "policy": st.PolicyDoc, "publicAccessBlock": st.Block,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(o.Dir, fmt.Sprintf("s3-access-%s-%s.json", bucket, o.Now().UTC().Format("20060102T150405Z")))
	return path, os.WriteFile(path, data, 0o600)
}

func putBlock(ctx context.Context, client awsclient.S3API, bucket string, b types.PublicAccessBlockConfiguration) error {
	_, err := client.PutPublicAccessBlock(ctx, &s3.PutPublicAccessBlockInput{Bucket: aws.String(bucket), PublicAccessBlockConfiguration: &b})
	return err
}

// restrictBucketAccess makes the bucket readable only from entries. It shows
// the plan and asks first (nothing is written until the answer is yes), saves
// a pre-image, writes the policy, and, only if S3 rejects the policy as public
// and the user agrees, turns off BlockPublicPolicy and RestrictPublicBuckets
// for this bucket alone and retries.
func restrictBucketAccess(ctx context.Context, w io.Writer, client awsclient.S3API, bucket string, entries []accessEntry, o accessOpts) error {
	if len(entries) == 0 {
		return fmt.Errorf("no CIDRs given: use Return to Private to remove the restriction")
	}
	if err := refuseProtectedBucket(ctx, client, bucket); err != nil {
		return err
	}
	st, err := readAccessState(ctx, client, bucket)
	if err != nil {
		return err
	}
	if sameCIDRs(st.Entries, entries) {
		fmt.Fprintf(w, "Bucket %s is already restricted to these CIDR(s); nothing to do.\n", bucket)
		printEntries(w, st.Entries)
		return nil
	}
	newDoc, err := buildAccessPolicy(bucket, st.PolicyDoc, entries)
	if err != nil {
		return err
	}
	plan := []string{"allow s3:GetObject on " + bucket + " only from:"}
	for _, e := range entries {
		plan = append(plan, fmt.Sprintf("    %-20s %s", e.CIDR, e.Label))
	}
	plan = append(plan, "Block Public Access now: "+blockSummary(st.Block))
	ok, err := o.Confirm(fmt.Sprintf("Write this policy to bucket %s?", bucket), plan)
	if err != nil || !ok {
		return err
	}
	path, err := savePreImage(o, bucket, st)
	if err != nil {
		return fmt.Errorf("saving the pre-image: %w", err)
	}
	fmt.Fprintf(w, "Pre-image saved: %s\n", path)

	put := func() error {
		_, err := client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{Bucket: aws.String(bucket), Policy: aws.String(newDoc)})
		return err
	}
	if err := put(); err != nil {
		if !isS3ErrorCode(err, "AccessDenied") || st.Block == nil || !aws.ToBool(st.Block.BlockPublicPolicy) {
			return fmt.Errorf("writing the policy of bucket %s: %w", bucket, err)
		}
		fmt.Fprintln(w, "S3 refused the policy while Block Public Access's BlockPublicPolicy is on (it may count the policy as public).")
		ask := o.Relax
		if ask == nil {
			ask = func(q string) (bool, error) { return o.Confirm(q, nil) }
		}
		ok, cerr := ask(fmt.Sprintf("Turn off BlockPublicPolicy and RestrictPublicBuckets on %s only (the other two stay on)?", bucket))
		if cerr != nil {
			return cerr
		}
		if !ok {
			return fmt.Errorf("writing the policy of bucket %s: %w: %w", bucket, errPolicyRejectedAsPublic, err)
		}
		relaxed := *st.Block
		relaxed.BlockPublicPolicy, relaxed.RestrictPublicBuckets = aws.Bool(false), aws.Bool(false)
		if err := putBlock(ctx, client, bucket, relaxed); err != nil {
			return fmt.Errorf("relaxing the Public Access Block of bucket %s: %w", bucket, err)
		}
		if err := put(); err != nil {
			return fmt.Errorf("writing the policy of bucket %s: %w", bucket, err)
		}
	}
	fmt.Fprintf(w, "Bucket %s is now restricted to %d CIDR(s).\n", bucket, len(entries))
	return showBucketAccess(ctx, w, client, bucket)
}

// returnBucketToPrivate removes the restriction statements (other statements
// stay) and turns all four Public Access Block settings back on.
func returnBucketToPrivate(ctx context.Context, w io.Writer, client awsclient.S3API, bucket string, o accessOpts) error {
	if err := refuseProtectedBucket(ctx, client, bucket); err != nil {
		return err
	}
	st, err := readAccessState(ctx, client, bucket)
	if err != nil {
		return err
	}
	plan := []string{
		fmt.Sprintf("remove the restriction policy (%d CIDR(s))", len(st.Entries)),
		fmt.Sprintf("turn all four Block Public Access settings on (now: %s)", blockSummary(st.Block)),
	}
	ok, err := o.Confirm(fmt.Sprintf("Return bucket %s to private?", bucket), plan)
	if err != nil || !ok {
		return err
	}
	path, err := savePreImage(o, bucket, st)
	if err != nil {
		return fmt.Errorf("saving the pre-image: %w", err)
	}
	fmt.Fprintf(w, "Pre-image saved: %s\n", path)

	if st.PolicyDoc != "" {
		rest, err := buildAccessPolicy(bucket, st.PolicyDoc, nil)
		if err != nil {
			return err
		}
		if st.Foreign > 0 {
			_, err = client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{Bucket: aws.String(bucket), Policy: aws.String(rest)})
		} else {
			_, err = client.DeleteBucketPolicy(ctx, &s3.DeleteBucketPolicyInput{Bucket: aws.String(bucket)})
		}
		if err != nil {
			return fmt.Errorf("removing the restriction from bucket %s: %w", bucket, err)
		}
	}
	if err := putBlock(ctx, client, bucket, types.PublicAccessBlockConfiguration{
		BlockPublicAcls: aws.Bool(true), IgnorePublicAcls: aws.Bool(true),
		BlockPublicPolicy: aws.Bool(true), RestrictPublicBuckets: aws.Bool(true),
	}); err != nil {
		return fmt.Errorf("restoring the Public Access Block of bucket %s: %w", bucket, err)
	}
	fmt.Fprintf(w, "Bucket %s is private again.\n", bucket)
	return nil
}

var accessActions = []string{
	"Show access", "Restrict to campus (add " + campusCIDR + ")", "Add a CIDR", "Remove a CIDR", "Return to private",
}

// ManageBucketAccess is the S3 menu's "Restrict Website Access": pick a bucket,
// then act on it. Bucket selection runs a real bubbletea Program that a test
// cannot drive, so everything after it is in manageBucketAccess.
func ManageBucketAccess(ctx context.Context, w io.Writer, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), buckets []inventory.Bucket) error {
	if len(buckets) == 0 {
		fmt.Fprintln(w, "No buckets found.")
		return nil
	}
	bucket, err := pickBucket(ctx, "Select a bucket", "Limit who can read this bucket's website to the campus network and named addresses (test buckets only).", buckets)
	if err != nil {
		return cancelledIsNil(w, err)
	}
	return manageBucketAccess(ctx, w, newS3Client, bucket, nil, nil)
}

func manageBucketAccess(ctx context.Context, w io.Writer, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), bucket inventory.Bucket, input io.Reader, output io.Writer) error {
	client, err := newS3Client(ctx, bucket.Region)
	if err != nil {
		return err
	}
	o := accessOpts{
		Dir: AccessPreimageDir(), Now: time.Now,
		Confirm: func(q string, plan []string) (bool, error) {
			for _, line := range plan {
				fmt.Fprintln(w, "  "+line)
			}
			ok, err := Confirm(q, WithConfirmIO(input, output))
			if err == nil && !ok {
				fmt.Fprintln(w, "Cancelled; nothing was changed.")
			}
			return ok, err
		},
	}
	action, err := pickString(w, "Choose an action", "Restrict who can read bucket "+bucket.Name+".", hintGoBack, accessActions, input, output)
	if err != nil {
		return huhCancelledIsNil(err)
	}
	st, err := readAccessState(ctx, client, bucket.Name)
	if err != nil {
		return err
	}
	switch action {
	case accessActions[0]:
		return showBucketAccess(ctx, w, client, bucket.Name)
	case accessActions[1]:
		next, _, err := addAccessEntry(st.Entries, accessEntry{CIDR: campusCIDR, Label: "Campus"})
		if err != nil {
			return err
		}
		return restrictBucketAccess(ctx, w, client, bucket.Name, next, o)
	case accessActions[2]:
		cidr, err := ui.Prompt("CIDR to allow (for one address, a /32 such as 203.0.113.7/32)", ui.WithValidator(func(s string) error { _, err := normalizeCIDR(s); return err }), ui.WithIO(input, output))
		if err != nil {
			return err
		}
		label, err := ui.Prompt("Whose is it and why (becomes the statement's Sid)", ui.WithValidator(requireNonEmpty), ui.WithIO(input, output))
		if err != nil {
			return err
		}
		next, _, err := addAccessEntry(st.Entries, accessEntry{CIDR: cidr, Label: label})
		if err != nil {
			return err
		}
		return restrictBucketAccess(ctx, w, client, bucket.Name, next, o)
	case accessActions[3]:
		if len(st.Entries) == 0 {
			fmt.Fprintln(w, "No restriction CIDRs on this bucket.")
			return nil
		}
		rows := make([]string, len(st.Entries))
		for i, e := range st.Entries {
			rows[i] = e.CIDR + "  " + e.Label
		}
		picked, err := pickString(w, "Remove which CIDR?", "", hintGoBack, rows, input, output)
		if err != nil {
			return huhCancelledIsNil(err)
		}
		next, _ := removeAccessEntry(st.Entries, strings.Fields(picked)[0])
		if len(next) == 0 {
			fmt.Fprintln(w, "That is the last CIDR; returning the bucket to private instead.")
			return returnBucketToPrivate(ctx, w, client, bucket.Name, o)
		}
		return restrictBucketAccess(ctx, w, client, bucket.Name, next, o)
	default:
		return returnBucketToPrivate(ctx, w, client, bucket.Name, o)
	}
}

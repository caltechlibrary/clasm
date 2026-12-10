package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/caltechlibrary/clasm/internal/inventory"
)

// Format is how a read-only CLI form writes its result (DR-0177: experimental
// until 1.0, like every command term).
type Format string

const (
	// FormatText is the screen layout without the TUI: a header and one row per
	// resource, no colour. Columns are truncated exactly as on screen, so it is
	// for people; a program wants FormatJSON.
	FormatText Format = "text"
	// FormatJSON is one JSON document: an array of objects for a listing.
	FormatJSON Format = "json"
	// FormatJSONL is one compact JSON object per line, for streaming and
	// `jq -c`. An empty listing writes nothing.
	FormatJSONL Format = "jsonl"
)

// The JSON shapes are deliberately separate from the inventory structs: the keys
// are part of a scripting interface, so they are snake_case and fixed here
// rather than following a Go field rename. Values are complete (no truncation)
// and empty when unknown; the "unknown"/"none" placeholders are display-only.
type instanceJSON struct {
	InstanceID  string            `json:"instance_id"`
	Name        string            `json:"name"`
	State       string            `json:"state"`
	AMIID       string            `json:"ami_id"`
	Region      string            `json:"region"`
	Project     string            `json:"project"`
	Environment string            `json:"environment"`
	PublicIP    string            `json:"public_ip"`
	PrivateIP   string            `json:"private_ip"`
	KeyName     string            `json:"key_name"`
	Tags        map[string]string `json:"tags"`
}

type imageJSON struct {
	AMIID        string            `json:"ami_id"`
	Name         string            `json:"name"`
	CreationDate string            `json:"creation_date"`
	Region       string            `json:"region"`
	Project      string            `json:"project"`
	Environment  string            `json:"environment"`
	Architecture string            `json:"architecture"`
	EnaSupport   bool              `json:"ena_support"`
	Tags         map[string]string `json:"tags"`
}

type launchTemplateJSON struct {
	TemplateID     string            `json:"template_id"`
	Name           string            `json:"name"`
	DefaultVersion int64             `json:"default_version"`
	LatestVersion  int64             `json:"latest_version"`
	Region         string            `json:"region"`
	Project        string            `json:"project"`
	Environment    string            `json:"environment"`
	Tags           map[string]string `json:"tags"`
}

// nonNilTags makes an untagged resource write {} rather than null.
func nonNilTags(t map[string]string) map[string]string {
	if t == nil {
		return map[string]string{}
	}
	return t
}

// WriteInstances writes instances in format.
func WriteInstances(w io.Writer, instances []inventory.Instance, format Format) error {
	if format == FormatText {
		cfg := instanceListViewConfigColor(instances, false)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(instances))
	for i, in := range instances {
		recs[i] = instanceJSON{in.InstanceID, in.Name, in.State, in.ImageID, in.Region, in.Project, in.Environment, in.PublicIP, in.PrivateIP, in.KeyName, nonNilTags(in.Tags)}
	}
	return writeRecords(w, recs, format)
}

// WriteImages writes images in format.
func WriteImages(w io.Writer, images []inventory.Image, format Format) error {
	if format == FormatText {
		cfg := imageListViewConfig(images)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(images))
	for i, im := range images {
		recs[i] = imageJSON{im.ImageID, im.Name, im.CreationDate, im.Region, im.Project, im.Environment, im.Architecture, im.EnaSupport, nonNilTags(im.Tags)}
	}
	return writeRecords(w, recs, format)
}

// WriteLaunchTemplates writes templates in format.
func WriteLaunchTemplates(w io.Writer, templates []inventory.LaunchTemplate, format Format) error {
	if format == FormatText {
		cfg := launchTemplateListViewConfig(templates)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(templates))
	for i, lt := range templates {
		recs[i] = launchTemplateJSON{lt.TemplateID, lt.Name, lt.DefaultVersion, lt.LatestVersion, lt.Region, lt.Project, lt.Environment, nonNilTags(lt.Tags)}
	}
	return writeRecords(w, recs, format)
}

// WriteJSONValue writes one value as a single JSON document (indented) or, for
// FormatJSONL, as one compact line. Detail forms use it.
func WriteJSONValue(w io.Writer, v any, format Format) error {
	switch format {
	case FormatJSON:
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "%s\n", b)
		return err
	case FormatJSONL:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "%s\n", b)
		return err
	}
	return fmt.Errorf("unknown output format %q", format)
}

func writeText(w io.Writer, header string, rows []string) error {
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := fmt.Fprintln(w, r); err != nil {
			return err
		}
	}
	return nil
}

func writeRecords(w io.Writer, recs []any, format Format) error {
	switch format {
	case FormatJSON:
		return WriteJSONValue(w, recs, FormatJSON)
	case FormatJSONL:
		for _, r := range recs {
			if err := WriteJSONValue(w, r, FormatJSONL); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown output format %q", format)
}

type keyPairJSON struct {
	KeyName     string            `json:"key_name"`
	KeyPairID   string            `json:"key_pair_id"`
	Fingerprint string            `json:"fingerprint"`
	KeyType     string            `json:"key_type"`
	Region      string            `json:"region"`
	Tags        map[string]string `json:"tags"`
}

type iamRoleJSON struct {
	Name       string            `json:"name"`
	CreateDate string            `json:"create_date"`
	Origin     string            `json:"origin"`
	DLDOwned   bool              `json:"dld_owned"`
	SSMCapable bool              `json:"ssm_capable"`
	Tags       map[string]string `json:"tags"`
}

type iamInstanceProfileJSON struct {
	Name       string            `json:"name"`
	CreateDate string            `json:"create_date"`
	Origin     string            `json:"origin"`
	DLDOwned   bool              `json:"dld_owned"`
	RoleNames  []string          `json:"role_names"`
	Tags       map[string]string `json:"tags"`
}

type iamPolicyJSON struct {
	Name       string            `json:"name"`
	ARN        string            `json:"arn"`
	CreateDate string            `json:"create_date"`
	Origin     string            `json:"origin"`
	DLDOwned   bool              `json:"dld_owned"`
	Tags       map[string]string `json:"tags"`
}

// FormatTimeJSON renders a time as RFC 3339 in UTC, whatever zone AWS returned.
func FormatTimeJSON(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// WriteKeyPairs writes key pairs in format.
func WriteKeyPairs(w io.Writer, keyPairs []inventory.KeyPair, format Format) error {
	if format == FormatText {
		cfg := keyPairListViewConfig(keyPairs)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(keyPairs))
	for i, k := range keyPairs {
		recs[i] = keyPairJSON{k.KeyName, k.KeyPairID, k.KeyFingerprint, k.KeyType, k.Region, nonNilTags(k.Tags)}
	}
	return writeRecords(w, recs, format)
}

// WriteIAMRoles writes role rows in format.
func WriteIAMRoles(w io.Writer, rows []IAMRoleRow, format Format) error {
	if format == FormatText {
		cfg := iamRoleListViewConfig(rows)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(rows))
	for i, r := range rows {
		recs[i] = iamRoleJSON{r.Name, FormatTimeJSON(r.CreateDate), r.Origin, r.DLDOwned, r.SSMCapable, nonNilTags(r.Tags)}
	}
	return writeRecords(w, recs, format)
}

// WriteIAMInstanceProfiles writes instance profile summaries in format.
func WriteIAMInstanceProfiles(w io.Writer, summaries []inventory.IAMInstanceProfileSummary, format Format) error {
	if format == FormatText {
		cfg := iamInstanceProfileListViewConfig(summaries)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(summaries))
	for i, p := range summaries {
		roles := p.RoleNames
		if roles == nil {
			roles = []string{}
		}
		recs[i] = iamInstanceProfileJSON{p.Name, FormatTimeJSON(p.CreateDate), p.Origin, p.DLDOwned, roles, nonNilTags(p.Tags)}
	}
	return writeRecords(w, recs, format)
}

// WriteIAMPolicies writes customer-managed policy summaries in format.
func WriteIAMPolicies(w io.Writer, summaries []inventory.IAMPolicySummary, format Format) error {
	if format == FormatText {
		cfg := iamPolicyListViewConfig(summaries)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(summaries))
	for i, p := range summaries {
		recs[i] = iamPolicyJSON{p.Name, p.ARN, FormatTimeJSON(p.CreateDate), p.Origin, p.DLDOwned, nonNilTags(p.Tags)}
	}
	return writeRecords(w, recs, format)
}

type bucketJSON struct {
	Name          string `json:"name"`
	Region        string `json:"region"`
	StaticWebsite bool   `json:"static_website"`
	Purpose       string `json:"purpose"`
	// Access is "", "none", "restricted", "other" or "unknown"; "" means the policy
	// was not read (not a website bucket). AccessCIDRs is always an array.
	Access      string   `json:"access"`
	AccessCIDRs []string `json:"access_cidrs"`
	AccessOther int      `json:"access_other_statements"`
	// PolicyIsPublic is S3's verdict on the policy: null when S3 was not asked (no
	// statements besides clasm's) or could not say.
	PolicyIsPublic *bool `json:"policy_is_public"`
}

// policyIsPublic is Bucket.PolicyPublic as a nullable boolean for JSON.
func policyIsPublic(p string) *bool {
	switch p {
	case inventory.PolicyPublicYes:
		t := true
		return &t
	case inventory.PolicyPublicNo:
		f := false
		return &f
	}
	return nil
}

// WriteBuckets writes S3 buckets in format.
func WriteBuckets(w io.Writer, buckets []inventory.Bucket, format Format) error {
	if format == FormatText {
		cfg := bucketListViewConfig(buckets)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(buckets))
	for i, b := range buckets {
		recs[i] = bucketJSON{b.Name, b.Region, b.StaticWebsite, b.Purpose, b.Access, splitCIDRs(b.AccessCIDRs), b.AccessOther, policyIsPublic(b.PolicyPublic)}
	}
	return writeRecords(w, recs, format)
}

type taggedResourceJSON struct {
	Kind  string            `json:"kind"`
	ID    string            `json:"id"`
	Label string            `json:"label"`
	Tags  map[string]string `json:"tags"`
}

// WriteTaggedResources writes one kind's resources with their complete tag sets
// in format. kind is the CLI kind slug, carried on every JSON record.
func WriteTaggedResources(w io.Writer, kind string, resources []TaggedResource, format Format) error {
	if format == FormatText {
		cfg := tagsListViewConfig("", resources)
		return writeText(w, cfg.Header, cfg.Rows)
	}
	recs := make([]any, len(resources))
	for i, r := range resources {
		recs[i] = taggedResourceJSON{kind, r.ID, r.Label, nonNilTags(r.Tags)}
	}
	return writeRecords(w, recs, format)
}

// UntaggedRow is one resource in the untagged-resource report (DR-0192): it lacks the
// configured Origin tag ("missing") or has the tag with a value other than the
// DLD-owned one ("other-value").
type UntaggedRow struct {
	Kind        string // the CLI kind slug
	ID          string
	Name        string
	Region      string
	Created     string
	Status      string // "missing" or "other-value"
	OriginValue string // the value the tag has, "" when missing
	Tags        map[string]string
}

type untaggedJSON struct {
	Kind        string            `json:"kind"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Region      string            `json:"region"`
	Created     string            `json:"created"`
	OriginState string            `json:"origin_status"`
	OriginValue string            `json:"origin_value"`
	Tags        map[string]string `json:"tags"`
}

// WriteUntagged writes the untagged-resource report in format. The text view ends with
// note, which says what the report leaves out; JSON and JSON Lines are the records
// alone, so they stay machine-readable.
//
// @param w {io.Writer} where to write
// @param rows {[]UntaggedRow} the resources to report
// @param note {string} the text view's closing line, "" for none
// @param format {Format} text, JSON or JSON Lines
// @returns {error} a write failure
func WriteUntagged(w io.Writer, rows []UntaggedRow, note string, format Format) error {
	if format != FormatText {
		recs := make([]any, len(rows))
		for i, r := range rows {
			recs[i] = untaggedJSON{r.Kind, r.ID, r.Name, r.Region, r.Created, r.Status, r.OriginValue, nonNilTags(r.Tags)}
		}
		return writeRecords(w, recs, format)
	}
	if len(rows) == 0 {
		if _, err := fmt.Fprintln(w, "Nothing is missing the Origin tag."); err != nil {
			return err
		}
	} else {
		header := fmt.Sprintf("%s %s %s %s %s %s %s",
			padRight("KIND", 18), padRight("ID", 24), padRight("NAME", 30), padRight("REGION", 10), padRight("CREATED", 10), padRight("ORIGIN", 14), "TAGS")
		lines := make([]string, len(rows))
		for i, r := range rows {
			origin := "missing"
			if r.Status == "other-value" {
				origin = "other: " + r.OriginValue
			}
			lines[i] = fmt.Sprintf("%s %s %s %s %s %s %s",
				padRight(truncate(r.Kind, 18), 18), fmt.Sprintf("%-24s", r.ID), padRight(truncate(r.Name, 30), 30),
				padRight(r.Region, 10), padRight(r.Created, 10), padRight(truncate(origin, 14), 14), flattenTags(r.Tags))
		}
		if err := writeText(w, header, lines); err != nil {
			return err
		}
	}
	if note != "" {
		if _, err := fmt.Fprintf(w, "\n%s\n", note); err != nil {
			return err
		}
	}
	return nil
}

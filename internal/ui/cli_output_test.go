package ui

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/caltechlibrary/clasm/internal/inventory"
)

func testInstances() []inventory.Instance {
	return []inventory.Instance{
		{InstanceID: "i-0aaa", Name: "a-name-that-is-longer-than-twenty-columns", State: "running", ImageID: "ami-1", Region: "us-west-2",
			Project: "authors", Environment: "prod", PublicIP: "1.2.3.4", PrivateIP: "10.0.0.1", KeyName: "k",
			Tags: map[string]string{"Name": "a-name-that-is-longer-than-twenty-columns", "Owner": "dld"}},
		{InstanceID: "i-0bbb", State: "stopped", Region: "us-east-1"},
	}
}

// The text form is the screen layout without the TUI: a header, one row each,
// and never an ANSI escape even when colour is on.
func TestWriteInstances_TextHasHeaderRowsAndNoEscapes(t *testing.T) {
	SetColorEnabled(true)
	defer SetColorEnabled(false)
	var b bytes.Buffer
	if err := WriteInstances(&b, testInstances(), FormatText); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "INSTANCE ID") || !strings.HasPrefix(lines[1], "i-0aaa") {
		t.Errorf("want a header and two rows, got:\n%s", b.String())
	}
	if strings.Contains(b.String(), "\x1b") {
		t.Errorf("text output must carry no ANSI escapes:\n%q", b.String())
	}
}

// -json carries complete values (the text layout truncates) and the full tags.
func TestWriteInstances_JSONIsOneArrayWithFullValues(t *testing.T) {
	var b bytes.Buffer
	if err := WriteInstances(&b, testInstances(), FormatJSON); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, b.String())
	}
	if len(got) != 2 {
		t.Fatalf("want 2 elements, got %d", len(got))
	}
	first := got[0]
	if first["name"] != "a-name-that-is-longer-than-twenty-columns" || first["instance_id"] != "i-0aaa" || first["public_ip"] != "1.2.3.4" {
		t.Errorf("wanted complete snake_case fields, got %v", first)
	}
	if tags, _ := first["tags"].(map[string]any); tags["Owner"] != "dld" {
		t.Errorf("wanted the full tag set, got %v", first["tags"])
	}
	// Missing data stays empty: the "unknown"/"none" placeholders are display-only.
	if got[1]["project"] != "" || got[1]["public_ip"] != "" {
		t.Errorf("JSON must not carry display placeholders, got %v", got[1])
	}
	if tags, ok := got[1]["tags"].(map[string]any); !ok || len(tags) != 0 {
		t.Errorf("an untagged instance wants {} not null, got %v", got[1]["tags"])
	}
}

func TestWriteInstances_JSONLIsOneCompactObjectPerLine(t *testing.T) {
	var b bytes.Buffer
	if err := WriteInstances(&b, testInstances(), FormatJSONL); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d:\n%s", len(lines), b.String())
	}
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Errorf("line is not a JSON object: %v\n%s", err, l)
		}
	}
}

// An empty listing is valid output in every format: [] and no lines, never null.
func TestWriteListings_EmptyIsWellFormed(t *testing.T) {
	var b bytes.Buffer
	if err := WriteInstances(&b, nil, FormatJSON); err != nil || strings.TrimSpace(b.String()) != "[]" {
		t.Errorf("empty -json want [], got %q err=%v", b.String(), err)
	}
	b.Reset()
	if err := WriteImages(&b, nil, FormatJSONL); err != nil || b.Len() != 0 {
		t.Errorf("empty -jsonl want no output, got %q err=%v", b.String(), err)
	}
	b.Reset()
	if err := WriteLaunchTemplates(&b, nil, FormatText); err != nil || !strings.HasPrefix(b.String(), "TEMPLATE ID") {
		t.Errorf("empty text still prints the header, got %q err=%v", b.String(), err)
	}
}

func TestWriteImagesAndTemplates_JSONFields(t *testing.T) {
	var b bytes.Buffer
	imgs := []inventory.Image{{ImageID: "ami-1", Name: "n", CreationDate: "2026-01-02T03:04:05Z", Region: "us-west-2", Architecture: "arm64", EnaSupport: true}}
	if err := WriteImages(&b, imgs, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var gi []map[string]any
	if err := json.Unmarshal(b.Bytes(), &gi); err != nil || gi[0]["ami_id"] != "ami-1" || gi[0]["architecture"] != "arm64" || gi[0]["ena_support"] != true || gi[0]["creation_date"] != "2026-01-02T03:04:05Z" {
		t.Errorf("image JSON wrong: %v err=%v", gi, err)
	}
	b.Reset()
	lts := []inventory.LaunchTemplate{{TemplateID: "lt-1", Name: "t", DefaultVersion: 2, LatestVersion: 5, Region: "us-west-2"}}
	if err := WriteLaunchTemplates(&b, lts, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var gl []map[string]any
	if err := json.Unmarshal(b.Bytes(), &gl); err != nil || gl[0]["template_id"] != "lt-1" || gl[0]["default_version"] != float64(2) || gl[0]["latest_version"] != float64(5) {
		t.Errorf("launch template JSON wrong: %v err=%v", gl, err)
	}
}

func TestWriteListings_UnknownFormatIsAnError(t *testing.T) {
	if err := WriteInstances(&bytes.Buffer{}, nil, Format("xml")); err == nil {
		t.Error("want an error for an unknown format")
	}
}

func TestWriteKeyPairs(t *testing.T) {
	kps := []inventory.KeyPair{{KeyName: "caltechauthors", KeyPairID: "key-0abc", KeyFingerprint: "aa:bb", KeyType: "rsa", Region: "us-west-2", Tags: map[string]string{"Owner": "dld"}}, {KeyName: "bare", Region: "us-east-1"}}
	var b bytes.Buffer
	if err := WriteKeyPairs(&b, kps, FormatText); err != nil || !strings.HasPrefix(b.String(), "KEY NAME") || !strings.Contains(b.String(), "caltechauthors") {
		t.Errorf("text: %q err=%v", b.String(), err)
	}
	b.Reset()
	if err := WriteKeyPairs(&b, kps, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("%v\n%s", err, b.String())
	}
	if got[0]["key_name"] != "caltechauthors" || got[0]["key_pair_id"] != "key-0abc" || got[0]["fingerprint"] != "aa:bb" || got[0]["key_type"] != "rsa" {
		t.Errorf("got %v", got[0])
	}
	if tags, ok := got[1]["tags"].(map[string]any); !ok || len(tags) != 0 {
		t.Errorf("untagged wants {}, got %v", got[1]["tags"])
	}
}

func TestWriteIAMListings_JSONFieldsAndTimes(t *testing.T) {
	created := time.Date(2026, 7, 23, 10, 30, 0, 0, time.FixedZone("PDT", -7*3600))
	var b bytes.Buffer
	roles := []IAMRoleRow{{Name: "rdm-backups", CreateDate: created, Origin: "dld", DLDOwned: true, SSMCapable: true, Tags: map[string]string{"origin": "dld"}}}
	if err := WriteIAMRoles(&b, roles, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var gr []map[string]any
	if err := json.Unmarshal(b.Bytes(), &gr); err != nil {
		t.Fatal(err)
	}
	// RFC 3339 in UTC, whatever zone AWS handed back.
	if gr[0]["name"] != "rdm-backups" || gr[0]["create_date"] != "2026-07-23T17:30:00Z" || gr[0]["dld_owned"] != true || gr[0]["ssm_capable"] != true || gr[0]["origin"] != "dld" {
		t.Errorf("role JSON: %v", gr[0])
	}
	b.Reset()
	profiles := []inventory.IAMInstanceProfileSummary{{Name: "p", CreateDate: created, Origin: "dld", DLDOwned: true, RoleNames: []string{"r1"}}}
	if err := WriteIAMInstanceProfiles(&b, profiles, FormatJSONL); err != nil {
		t.Fatal(err)
	}
	var gp map[string]any
	if err := json.Unmarshal(b.Bytes(), &gp); err != nil || gp["name"] != "p" || len(gp["role_names"].([]any)) != 1 {
		t.Errorf("profile JSONL: %v err=%v", gp, err)
	}
	b.Reset()
	policies := []inventory.IAMPolicySummary{{Name: "pol", ARN: "arn:aws:iam::1:policy/pol", CreateDate: created}}
	if err := WriteIAMPolicies(&b, policies, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var gl []map[string]any
	if err := json.Unmarshal(b.Bytes(), &gl); err != nil || gl[0]["arn"] != "arn:aws:iam::1:policy/pol" {
		t.Errorf("policy JSON: %v err=%v", gl, err)
	}
}

func TestWriteIAMListings_TextAndEmpty(t *testing.T) {
	for name, write := range map[string]func(*bytes.Buffer, Format) error{
		"ROLE NAME":    func(b *bytes.Buffer, f Format) error { return WriteIAMRoles(b, nil, f) },
		"PROFILE NAME": func(b *bytes.Buffer, f Format) error { return WriteIAMInstanceProfiles(b, nil, f) },
		"POLICY NAME":  func(b *bytes.Buffer, f Format) error { return WriteIAMPolicies(b, nil, f) },
		"KEY NAME":     func(b *bytes.Buffer, f Format) error { return WriteKeyPairs(b, nil, f) },
	} {
		var b bytes.Buffer
		if err := write(&b, FormatText); err != nil || !strings.HasPrefix(b.String(), name) || strings.Contains(b.String(), "\x1b") {
			t.Errorf("%s text: %q err=%v", name, b.String(), err)
		}
		b.Reset()
		if err := write(&b, FormatJSON); err != nil || strings.TrimSpace(b.String()) != "[]" {
			t.Errorf("%s empty json: %q err=%v", name, b.String(), err)
		}
	}
}

func TestWriteBuckets(t *testing.T) {
	bs := []inventory.Bucket{{Name: "sql-backups.library.caltech.edu", Region: "us-west-2", StaticWebsite: false, Purpose: "backup"}, {Name: "site", Region: "us-east-1", StaticWebsite: true}}
	var b bytes.Buffer
	if err := WriteBuckets(&b, bs, FormatText); err != nil || !strings.HasPrefix(b.String(), "NAME") || !strings.Contains(b.String(), "backup") || strings.Contains(b.String(), "\x1b") {
		t.Errorf("text: %q err=%v", b.String(), err)
	}
	b.Reset()
	if err := WriteBuckets(&b, bs, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("%v\n%s", err, b.String())
	}
	if got[0]["name"] != "sql-backups.library.caltech.edu" || got[0]["region"] != "us-west-2" || got[0]["static_website"] != false || got[0]["purpose"] != "backup" {
		t.Errorf("bucket 0: %v", got[0])
	}
	// A real boolean, and an untagged bucket's purpose is empty, not a placeholder.
	if got[1]["static_website"] != true || got[1]["purpose"] != "" {
		t.Errorf("bucket 1: %v", got[1])
	}
	b.Reset()
	if err := WriteBuckets(&b, nil, FormatJSON); err != nil || strings.TrimSpace(b.String()) != "[]" {
		t.Errorf("empty: %q err=%v", b.String(), err)
	}
}

func TestWriteTaggedResources(t *testing.T) {
	rs := []TaggedResource{
		{ID: "i-1", Label: "web-1 (running)", Tags: map[string]string{"Name": "web-1", "Owner": "dld"}},
		{ID: "i-2", Label: "bare"},
	}
	var b bytes.Buffer
	if err := WriteTaggedResources(&b, "instance", rs, FormatText); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "ID") || !strings.Contains(lines[1], "Name=web-1, Owner=dld") || !strings.Contains(lines[2], "(no tags)") {
		t.Errorf("text:\n%s", b.String())
	}
	b.Reset()
	if err := WriteTaggedResources(&b, "instance", rs, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("%v\n%s", err, b.String())
	}
	// The kind travels with each record so JSONL lines stay self-describing; an
	// untagged resource has {} and never the "(no tags)" display text.
	if got[0]["kind"] != "instance" || got[0]["id"] != "i-1" || got[0]["label"] != "web-1 (running)" {
		t.Errorf("record 0: %v", got[0])
	}
	if tags, ok := got[1]["tags"].(map[string]any); !ok || len(tags) != 0 {
		t.Errorf("untagged wants {}, got %v", got[1]["tags"])
	}
	b.Reset()
	if err := WriteTaggedResources(&b, "instance", rs, FormatJSONL); err != nil || strings.Count(b.String(), "\n") != 2 || !strings.Contains(strings.Split(b.String(), "\n")[0], `"kind":"instance"`) {
		t.Errorf("jsonl: %q err=%v", b.String(), err)
	}
}

// WriteUntagged writes the untagged-resource report (DR-0192): one row per resource
// that lacks the Origin tag or has it with another value, in text, JSON or JSON Lines.

func untaggedFixture() []UntaggedRow {
	return []UntaggedRow{
		{Kind: "instance", ID: "i-0a", Name: "new-data", Region: "us-west-2", Created: "2026-05-21", Status: "missing",
			Tags: map[string]string{"Name": "new-data", "project": "authors"}},
		{Kind: "ebs-volume", ID: "vol-1", Region: "us-west-2", Created: "2026-05-21", Status: "other-value", OriginValue: "imss", Tags: nil},
	}
}

func TestWriteUntagged_TextShowsEachResourceItsReasonAndTheNote(t *testing.T) {
	var b bytes.Buffer
	if err := WriteUntagged(&b, untaggedFixture(), "Not listed: AWS-managed things.", FormatText); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"KIND", "ID", "NAME", "REGION", "CREATED", "ORIGIN", "TAGS",
		"instance", "i-0a", "new-data", "us-west-2", "2026-05-21", "missing", "Name=new-data, project=authors",
		"ebs-volume", "vol-1", "other: imss", "Not listed: AWS-managed things."} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
}

func TestWriteUntagged_TextWithNothingToReportSaysSoAndKeepsTheNote(t *testing.T) {
	var b bytes.Buffer
	if err := WriteUntagged(&b, nil, "Not listed: AWS-managed things.", FormatText); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "Nothing is missing the Origin tag") || !strings.Contains(b.String(), "Not listed:") {
		t.Errorf("output = %q", b.String())
	}
}

func TestWriteUntagged_JSONRecordsAreSelfDescribingAndTheNoteStaysOutOfThem(t *testing.T) {
	var b bytes.Buffer
	if err := WriteUntagged(&b, untaggedFixture(), "the note", FormatJSON); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "the note") {
		t.Errorf("machine-readable output must be the records alone:\n%s", b.String())
	}
	var recs []map[string]any
	if err := json.Unmarshal(b.Bytes(), &recs); err != nil || len(recs) != 2 {
		t.Fatalf("got %v, %v", recs, err)
	}
	first, second := recs[0], recs[1]
	for k, want := range map[string]any{"kind": "instance", "id": "i-0a", "name": "new-data", "region": "us-west-2", "created": "2026-05-21", "origin_status": "missing", "origin_value": ""} {
		if first[k] != want {
			t.Errorf("first[%s] = %v, want %v", k, first[k], want)
		}
	}
	if second["origin_status"] != "other-value" || second["origin_value"] != "imss" {
		t.Errorf("second = %v", second)
	}
	if tags, ok := second["tags"].(map[string]any); !ok || len(tags) != 0 {
		t.Errorf("untagged tags must be an empty object, got %v", second["tags"])
	}
}

func TestWriteUntagged_JSONLIsOneRecordPerLineAndEmptyJSONIsAnEmptyArray(t *testing.T) {
	var b bytes.Buffer
	if err := WriteUntagged(&b, untaggedFixture(), "", FormatJSONL); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(b.String()), "\n"); len(lines) != 2 || !strings.Contains(lines[1], "vol-1") {
		t.Errorf("jsonl = %q", b.String())
	}
	b.Reset()
	if err := WriteUntagged(&b, nil, "", FormatJSON); err != nil || strings.TrimSpace(b.String()) != "[]" {
		t.Errorf("empty JSON = %q, %v", b.String(), err)
	}
}

// An ID is never cut: an IAM policy's ARN is what tag-resource will be given.
func TestWriteUntagged_TextKeepsALongIDWhole(t *testing.T) {
	const arn = "arn:aws:iam::074441911104:policy/clasm-r5-restore-source-policy"
	var b bytes.Buffer
	if err := WriteUntagged(&b, []UntaggedRow{{Kind: "iam-policy", ID: arn, Status: "missing"}}, "", FormatText); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), arn) {
		t.Errorf("the whole ID must be printed:\n%s", b.String())
	}
}

func TestWriteBuckets_JSONCarriesTheWebsiteAccess(t *testing.T) {
	bs := []inventory.Bucket{
		{Name: "plain", Region: "us-west-2"},
		{Name: "site", Region: "us-west-2", StaticWebsite: true, Access: inventory.AccessRestricted, AccessCIDRs: "131.215.0.0/16,203.0.113.7/32", AccessOther: 1},
	}
	var b bytes.Buffer
	if err := WriteBuckets(&b, bs, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatalf("%v\n%s", err, b.String())
	}
	if got[0]["access"] != "" {
		t.Errorf("a bucket that was not checked has access %q, want empty", got[0]["access"])
	}
	cidrs, ok := got[0]["access_cidrs"].([]any)
	if !ok || len(cidrs) != 0 {
		t.Errorf("unchecked access_cidrs must be an empty array, got %#v", got[0]["access_cidrs"])
	}
	cidrs, ok = got[1]["access_cidrs"].([]any)
	if got[1]["access"] != "restricted" || !ok || len(cidrs) != 2 || cidrs[1] != "203.0.113.7/32" || got[1]["access_other_statements"] != float64(1) {
		t.Errorf("bucket 1: %v", got[1])
	}
}

func TestWriteBuckets_JSONCarriesTheS3PublicVerdict(t *testing.T) {
	bs := []inventory.Bucket{
		{Name: "plain"},
		{Name: "pub", StaticWebsite: true, Access: inventory.AccessOther, AccessOther: 1, PolicyPublic: inventory.PolicyPublicYes},
		{Name: "priv", StaticWebsite: true, Access: inventory.AccessOther, AccessOther: 1, PolicyPublic: inventory.PolicyPublicNo},
		{Name: "unk", StaticWebsite: true, Access: inventory.AccessOther, AccessOther: 1, PolicyPublic: inventory.PolicyPublicUnknown},
	}
	var b bytes.Buffer
	if err := WriteBuckets(&b, bs, FormatJSON); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	// null when S3 was not asked or could not say; a real boolean otherwise.
	if v, present := got[0]["policy_is_public"]; !present || v != nil {
		t.Errorf("unchecked: %v present=%v", v, present)
	}
	if got[1]["policy_is_public"] != true || got[2]["policy_is_public"] != false || got[3]["policy_is_public"] != nil {
		t.Errorf("verdicts: %v %v %v", got[1]["policy_is_public"], got[2]["policy_is_public"], got[3]["policy_is_public"])
	}
}

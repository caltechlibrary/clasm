// Package bucketaccess reads the bucket policy statements that "Restrict Website
// Access" writes: s3:GetObject allowed from one source CIDR. It is pure (no AWS
// calls) so the bucket listing in inventory and the workflow that writes the
// policy share one definition of what a restriction statement is; inventory
// cannot import workflow, which imports inventory.
package bucketaccess

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Entry is one allowed source range. Label says whose it is and why; it is the
// statement's Sid, so it is letters and digits only.
type Entry struct {
	CIDR  string `json:"cidr"`
	Label string `json:"label"`
}

// Statement is the shape of a policy statement this feature writes.
type Statement struct {
	Sid       string                    `json:"Sid"`
	Effect    string                    `json:"Effect"`
	Principal any                       `json:"Principal"`
	Action    any                       `json:"Action"`
	Resource  any                       `json:"Resource"`
	Condition map[string]map[string]any `json:"Condition,omitempty"`
}

// ours reports whether raw is a statement this feature writes (Allow, "*",
// s3:GetObject on one bucket/* resource, one aws:SourceIp string) and returns its
// entry. Anything else, including an unconditioned public read and a hand-written
// list of CIDRs, is foreign.
func ours(raw json.RawMessage) (Entry, bool) {
	var s Statement
	if json.Unmarshal(raw, &s) != nil || s.Effect != "Allow" || s.Principal != "*" || s.Action != "s3:GetObject" {
		return Entry{}, false
	}
	if res, ok := s.Resource.(string); !ok || !strings.HasPrefix(res, "arn:aws:s3:::") || !strings.HasSuffix(res, "/*") {
		return Entry{}, false
	}
	if len(s.Condition) != 1 || len(s.Condition["IpAddress"]) != 1 {
		return Entry{}, false
	}
	cidr, ok := s.Condition["IpAddress"]["aws:SourceIp"].(string)
	if !ok {
		return Entry{}, false
	}
	return Entry{CIDR: cidr, Label: s.Sid}, true
}

// Split divides a policy document into the policy version, the entries this
// feature wrote, and every other statement, untouched. An empty document is an
// empty policy.
func Split(doc string) (version string, entries []Entry, foreign []json.RawMessage, err error) {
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
		if json.Unmarshal(p.Statement, &stmts) != nil {
			// A single statement object is also legal policy JSON.
			stmts = []json.RawMessage{p.Statement}
		}
	}
	for _, raw := range stmts {
		if e, ok := ours(raw); ok {
			entries = append(entries, e)
		} else {
			foreign = append(foreign, raw)
		}
	}
	return version, entries, foreign, nil
}

// Parse returns the entries this feature wrote into doc and the number of other
// statements, which it never touches.
func Parse(doc string) ([]Entry, int, error) {
	_, entries, foreign, err := Split(doc)
	return entries, len(foreign), err
}

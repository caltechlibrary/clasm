package bucketaccess

import (
	"fmt"
	"testing"
)

const stmt = `{"Sid":"%s","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::b/*","Condition":{"IpAddress":{"aws:SourceIp":"%s"}}}`

func policy(stmts ...string) string {
	out := `{"Version":"2012-10-17","Statement":[`
	for i, s := range stmts {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out + "]}"
}

func s(sid, cidr string) string { return fmt.Sprintf(stmt, sid, cidr) }

func TestParse_OursAndForeign(t *testing.T) {
	other := `{"Sid":"Other","Effect":"Allow","Principal":{"AWS":"arn:aws:iam::1:root"},"Action":"s3:ListBucket","Resource":"arn:aws:s3:::b"}`
	got, foreign, err := Parse(policy(s("Campus", "131.215.0.0/16"), other, s("TkHome", "203.0.113.7/32")))
	if err != nil || foreign != 1 || len(got) != 2 || got[0] != (Entry{"131.215.0.0/16", "Campus"}) || got[1].Label != "TkHome" {
		t.Errorf("got %+v foreign=%d err=%v", got, foreign, err)
	}
}

func TestParse_EmptyAndMalformed(t *testing.T) {
	if got, foreign, err := Parse(""); err != nil || got != nil || foreign != 0 {
		t.Errorf("empty = %+v %d %v", got, foreign, err)
	}
	if _, _, err := Parse("{not json"); err == nil {
		t.Error("malformed JSON accepted")
	}
}

func TestParse_SingleStatementObjectAndHandWrittenList(t *testing.T) {
	single := `{"Version":"2012-10-17","Statement":` + s("Campus", "131.215.0.0/16") + `}`
	if got, _, err := Parse(single); err != nil || len(got) != 1 {
		t.Errorf("single statement object: %+v %v", got, err)
	}
	// A hand-written list of CIDRs is not a statement clasm wrote: it is foreign.
	list := `{"Version":"2012-10-17","Statement":[{"Sid":"X","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::b/*","Condition":{"IpAddress":{"aws:SourceIp":["1.2.3.0/24","5.6.7.0/24"]}}}]}`
	if got, foreign, _ := Parse(list); len(got) != 0 || foreign != 1 {
		t.Errorf("list form: %+v foreign=%d", got, foreign)
	}
}

func TestParse_PublicReadIsForeignNotOurs(t *testing.T) {
	public := `{"Sid":"Pub","Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"arn:aws:s3:::b/*"}`
	if got, foreign, _ := Parse(policy(public)); len(got) != 0 || foreign != 1 {
		t.Errorf("an unconditioned public read must not read as a restriction: %+v foreign=%d", got, foreign)
	}
}

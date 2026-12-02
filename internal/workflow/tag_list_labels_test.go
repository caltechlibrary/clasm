package workflow

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caltechlibrary/clasm/internal/inventory"
)

// "Show all tags" renders each resource as an ID column (22 wide) and a LABEL
// column that ui.tagsListViewConfig cuts at listLabelWidth characters. The label
// used to be the picker's ("<ID> (<details>)"), so for a volume with no Name tag
// the LABEL column repeated the ID and the cut came before the state:
// `vol-0d94… vol-0d94… (500 GiB gp2, in-…` (found 2026-10-19). The list label is
// now the details alone, ordered so what identifies the resource survives the cut.
const listLabelWidth = 40

func firstColumns(s string) string {
	if utf8.RuneCountInString(s) <= listLabelWidth {
		return s
	}
	return string([]rune(s)[:listLabelWidth])
}

func TestVolumeTaggedResources_LabelDropsTheIDAndKeepsTheState(t *testing.T) {
	vols := []inventory.Volume{
		{VolumeID: "vol-0d94aa11bb22cc33d", Region: "us-west-2", SizeGiB: 500, State: "in-use", VolumeType: "gp2", AttachedTo: "i-0123456789abcdef0"},
		{VolumeID: "vol-0e00aa11bb22cc33d", Region: "us-west-2", SizeGiB: 8, State: "available", VolumeType: "gp3"},
	}
	for i, r := range volumeTaggedResources(vols) {
		if r.ID != vols[i].VolumeID {
			t.Errorf("row %d: ID = %q, want %q", i, r.ID, vols[i].VolumeID)
		}
		if strings.Contains(r.Label, vols[i].VolumeID) {
			t.Errorf("row %d: label %q repeats the ID that has its own column", i, r.Label)
		}
		if !strings.Contains(firstColumns(r.Label), vols[i].State) {
			t.Errorf("row %d: state %q is cut off at %d columns: %q", i, vols[i].State, listLabelWidth, firstColumns(r.Label))
		}
	}
}

func TestSnapshotTaggedResources_LabelDropsTheIDAndKeepsStateAndDate(t *testing.T) {
	snaps := []inventory.Snapshot{{
		SnapshotID: "snap-0123456789abcdef0", Region: "us-west-2", VolumeSizeGiB: 500, State: "completed",
		Started: "2026-10-01", Description: "Created by CreateImage(i-0123456789abcdef0) for ami-0123456789abcdef0 from vol-0d94aa11bb22cc33d",
	}}
	r := snapshotTaggedResources(snaps)[0]
	if strings.Contains(r.Label, snaps[0].SnapshotID) {
		t.Errorf("label %q repeats the ID that has its own column", r.Label)
	}
	cut := firstColumns(r.Label)
	for _, want := range []string{"completed", "2026-10-01"} {
		if !strings.Contains(cut, want) {
			t.Errorf("%q is cut off at %d columns: %q", want, listLabelWidth, cut)
		}
	}
	if !strings.Contains(r.Label, "CreateImage") {
		t.Errorf("the description is gone from the label: %q", r.Label)
	}
}

func TestNetworkInterfaceTaggedResources_LabelDropsTheIDAndKeepsTheStatus(t *testing.T) {
	enis := []inventory.NetworkInterface{{
		ID: "eni-0123456789abcdef0", Region: "us-west-2", Status: "in-use", PrivateIP: "10.102.14.200", AttachedTo: "i-0123456789abcdef0",
	}}
	r := networkInterfaceTaggedResources(enis)[0]
	if strings.Contains(r.Label, enis[0].ID) {
		t.Errorf("label %q repeats the ID that has its own column", r.Label)
	}
	for _, want := range []string{"in-use", "10.102.14.200"} {
		if !strings.Contains(firstColumns(r.Label), want) {
			t.Errorf("%q is cut off at %d columns: %q", want, listLabelWidth, firstColumns(r.Label))
		}
	}
}

// The pickers have no ID column, so their rows keep the ID first. Unchanged.
func TestPickerLabelsStillLeadWithTheID(t *testing.T) {
	v := inventory.Volume{VolumeID: "vol-0d94", Region: "us-west-2", SizeGiB: 500, State: "in-use", VolumeType: "gp2"}
	if got := volumeLabel(v); !strings.HasPrefix(got, "vol-0d94 (500 GiB gp2, in-use, unattached, us-west-2") {
		t.Errorf("volumeLabel = %q", got)
	}
	s := inventory.Snapshot{SnapshotID: "snap-1", Region: "r", VolumeSizeGiB: 1, Description: "d", Started: "2026-01-02"}
	if got := snapshotLabel(s); !strings.HasPrefix(got, "snap-1 (1 GiB, d, 2026-01-02, r") {
		t.Errorf("snapshotLabel = %q", got)
	}
	n := inventory.NetworkInterface{ID: "eni-1", Region: "r", Status: "available", PrivateIP: "10.0.0.1"}
	if got := networkInterfaceLabel(n); !strings.HasPrefix(got, "eni-1 (10.0.0.1, available, unattached, r") {
		t.Errorf("networkInterfaceLabel = %q", got)
	}
}

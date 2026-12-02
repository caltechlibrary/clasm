package workflow

import (
	"context"
	"fmt"
	"io"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
	"github.com/caltechlibrary/clasm/internal/inventory"
	"github.com/caltechlibrary/clasm/internal/tui"
	"github.com/caltechlibrary/clasm/internal/ui"
)

// pickKeyPair runs a Picker-tier tui.RunPicker (DESIGN.md's full
// conversion punch list) over keyPairs and returns the chosen one --
// same shape as pickInstance/pickImage/pickLaunchTemplate, generic
// (unlike pickKeyPairForDeletion, whose Description is specific to
// deletion). Like those, this drives a real bubbletea Program that
// can't be pipe-tested -- every caller splits into a thin entry point
// (calls pickKeyPair) and a testable core taking the already-resolved
// key pair directly.
func pickKeyPair(ctx context.Context, title, description string, keyPairs []inventory.KeyPair) (inventory.KeyPair, error) {
	rows := make([]string, len(keyPairs))
	for i, kp := range keyPairs {
		rows[i] = keyPairLabel(kp)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{
		Title:        title,
		Description:  description,
		Rows:         rows,
		ColorEnabled: ui.ColorEnabled(),
	})
	if err != nil {
		return inventory.KeyPair{}, err
	}
	return keyPairs[idx], nil
}

// iamRoleLabel/iamInstanceProfileLabel/iamPolicyLabel format a Picker
// row for the three IAM kinds, same "Name (extra detail)" shape as
// keyPairLabel/instanceLabel -- showing Origin gives useful context
// when picking which resource to tag.
func iamRoleLabel(r inventory.IAMRoleSummary) string {
	return fmt.Sprintf("%s (Origin: %s)", r.Name, r.Origin)
}

func iamInstanceProfileLabel(p inventory.IAMInstanceProfileSummary) string {
	return fmt.Sprintf("%s (Origin: %s)", p.Name, p.Origin)
}

func iamPolicyLabel(p inventory.IAMPolicySummary) string {
	return fmt.Sprintf("%s (Origin: %s)", p.Name, p.Origin)
}

// pickIAMRole/pickIAMInstanceProfile/pickIAMPolicy run a Picker-tier
// tui.RunPicker (DESIGN.md's full conversion punch list) over an
// already-fetched IAM summary list and return the chosen one -- same
// shape as pickKeyPair/pickBucket. Like those, this drives a real
// bubbletea Program that can't be pipe-tested.
func pickIAMRole(ctx context.Context, title, description string, roles []inventory.IAMRoleSummary) (inventory.IAMRoleSummary, error) {
	rows := make([]string, len(roles))
	for i, r := range roles {
		rows[i] = iamRoleLabel(r)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{
		Title:        title,
		Description:  description,
		Rows:         rows,
		ColorEnabled: ui.ColorEnabled(),
	})
	if err != nil {
		return inventory.IAMRoleSummary{}, err
	}
	return roles[idx], nil
}

func pickIAMInstanceProfile(ctx context.Context, title, description string, profiles []inventory.IAMInstanceProfileSummary) (inventory.IAMInstanceProfileSummary, error) {
	rows := make([]string, len(profiles))
	for i, p := range profiles {
		rows[i] = iamInstanceProfileLabel(p)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{
		Title:        title,
		Description:  description,
		Rows:         rows,
		ColorEnabled: ui.ColorEnabled(),
	})
	if err != nil {
		return inventory.IAMInstanceProfileSummary{}, err
	}
	return profiles[idx], nil
}

func pickIAMPolicy(ctx context.Context, title, description string, policies []inventory.IAMPolicySummary) (inventory.IAMPolicySummary, error) {
	rows := make([]string, len(policies))
	for i, p := range policies {
		rows[i] = iamPolicyLabel(p)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{
		Title:        title,
		Description:  description,
		Rows:         rows,
		ColorEnabled: ui.ColorEnabled(),
	})
	if err != nil {
		return inventory.IAMPolicySummary{}, err
	}
	return policies[idx], nil
}

// volumeLabel/snapshotLabel/networkInterfaceLabel format a Picker row for the three
// kinds with no name of their own: the ID, then what identifies the resource to the
// person tagging it.
func volumeLabel(v inventory.Volume) string {
	attached := "unattached"
	if v.AttachedTo != "" {
		attached = "attached to " + v.AttachedTo
	}
	return fmt.Sprintf("%s (%d GiB %s, %s, %s, %s)", v.VolumeID, v.SizeGiB, v.VolumeType, v.State, attached, v.Region)
}

func snapshotLabel(s inventory.Snapshot) string {
	return fmt.Sprintf("%s (%d GiB, %s, %s, %s)", s.SnapshotID, s.VolumeSizeGiB, s.Description, s.Started, s.Region)
}

func networkInterfaceLabel(n inventory.NetworkInterface) string {
	attached := "unattached"
	if n.AttachedTo != "" {
		attached = "attached to " + n.AttachedTo
	}
	return fmt.Sprintf("%s (%s, %s, %s, %s)", n.ID, n.PrivateIP, n.Status, attached, n.Region)
}

func pickVolume(ctx context.Context, title, description string, volumes []inventory.Volume) (inventory.Volume, error) {
	rows := make([]string, len(volumes))
	for i, v := range volumes {
		rows[i] = volumeLabel(v)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{Title: title, Description: description, Rows: rows, ColorEnabled: ui.ColorEnabled()})
	if err != nil {
		return inventory.Volume{}, err
	}
	return volumes[idx], nil
}

func pickSnapshot(ctx context.Context, title, description string, snapshots []inventory.Snapshot) (inventory.Snapshot, error) {
	rows := make([]string, len(snapshots))
	for i, s := range snapshots {
		rows[i] = snapshotLabel(s)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{Title: title, Description: description, Rows: rows, ColorEnabled: ui.ColorEnabled()})
	if err != nil {
		return inventory.Snapshot{}, err
	}
	return snapshots[idx], nil
}

func pickNetworkInterface(ctx context.Context, title, description string, interfaces []inventory.NetworkInterface) (inventory.NetworkInterface, error) {
	rows := make([]string, len(interfaces))
	for i, n := range interfaces {
		rows[i] = networkInterfaceLabel(n)
	}
	idx, err := tui.RunPicker(ctx, tui.PickerConfig{Title: title, Description: description, Rows: rows, ColorEnabled: ui.ColorEnabled()})
	if err != nil {
		return inventory.NetworkInterface{}, err
	}
	return interfaces[idx], nil
}

// tagManagementKinds is the Tag Management domain's resource-kind
// picker, shared by ManageResourceTags and ShowAllTags (DECISIONS.md,
// "Tag Management: a fourth domain...", "'Show all tags' is scoped to
// one resource type at a time... reusing the same kind picker as
// editing"). IAM Role/Instance Profile/Policy appended (PLAN.md Phase
// 20.37) rather than interleaved, so every existing numeric-index test
// for the first five kinds stays valid unchanged.
//
// EBS Volume, EBS Snapshot and Network Interface (DR-0192) are appended the same way. Like
// the IAM kinds they are fetched fresh on every dispatch rather than preloaded: a
// fleet has far more of them than of anything else, and nothing else reads them.
var tagManagementKinds = []string{"Instance", "AMI", "Launch Template", "Key Pair", "S3 Bucket", "IAM Role", "IAM Instance Profile", "IAM Policy",
	"EBS Volume", "EBS Snapshot", "Network Interface"}

// ManageResourceTags runs the Tag Management domain's "Manage tags"
// workflow (DESIGN.md, "Tag Management Domain"; DECISIONS.md, "Tag
// Management: a fourth domain..."): pick a resource kind, pick a
// specific resource of that kind, then hand off to the same loop
// Compute's own narrower "Manage tags for an instance or AMI"
// (manageTags/manageTagsForResource, Phase 20.29) already uses --
// manageTagsForResource is fully resource-agnostic (apply, resourceID,
// resourceLabel, tags, fetchTags), so only the kind picker and the
// per-kind fetch/pick/apply functions are new here. S3 Bucket uses
// applyBucketTagChange's read-modify-write (bucket_tags.go) as its
// apply closure, instead of the EC2-backed kinds' shared
// ApplyTagChange. IAM Role/Instance Profile/Policy (Phase 20.37) fetch
// their resource list fresh on every dispatch via iamClient/originTag,
// rather than accepting a pre-fetched slice like the other kinds --
// matching Phase 20.36's IAM domain, which deliberately never caches
// IAM listings.
func ManageResourceTags(ctx context.Context, w io.Writer, clients map[string]awsclient.EC2API, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), iamClient awsclient.IAMAPI, originTag config.OriginTagConfig, instances []inventory.Instance, images []inventory.Image, launchTemplates []inventory.LaunchTemplate, keyPairs []inventory.KeyPair, buckets []inventory.Bucket) error {
	return manageResourceTags(ctx, w, clients, newS3Client, iamClient, originTag, instances, images, launchTemplates, keyPairs, buckets, nil, nil)
}

// manageResourceTags is ManageResourceTags's testable core: menuInput/
// menuOutput are nil in production and supplied by tests to drive the
// kind picker (a Menu-tier huh.Select, pipe-testable) through its
// accessible-mode path -- the resource picker for whichever kind is
// chosen (pickInstance/pickImage/pickLaunchTemplate/pickKeyPair/
// pickBucket/pickIAMRole/pickIAMInstanceProfile/pickIAMPolicy) still
// isn't, the same accepted limitation manageTags itself has, so this
// function as a whole isn't driven end-to-end by an automated test;
// manageTagsForResource (which it dispatches into) already has full
// coverage.
func manageResourceTags(ctx context.Context, w io.Writer, clients map[string]awsclient.EC2API, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), iamClient awsclient.IAMAPI, originTag config.OriginTagConfig, instances []inventory.Instance, images []inventory.Image, launchTemplates []inventory.LaunchTemplate, keyPairs []inventory.KeyPair, buckets []inventory.Bucket, menuInput io.Reader, menuOutput io.Writer) error {
	kind, err := pickString(w, "Manage tags on", "Add, update, or remove a tag on an EC2 instance, AMI, launch template, key pair, S3 bucket, IAM role, IAM instance profile, IAM policy, EBS volume, EBS snapshot, or network interface.", hintCancel, tagManagementKinds, menuInput, menuOutput)
	if err != nil {
		return cancelledIsNil(w, err)
	}

	var resourceID, resourceLabel string
	var tags map[string]string
	var apply tagApplyFunc
	var fetchTags func(ctx context.Context) (map[string]string, error)

	switch kind {
	case "Instance":
		if len(instances) == 0 {
			fmt.Fprintln(w, "No instances found.")
			return nil
		}
		inst, err := pickInstance(ctx, "Select an instance", "", instances)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, inst.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel = inst.InstanceID, instanceLabel(inst)
		tags, err = fetchInstanceTags(ctx, client, resourceID)
		if err != nil {
			return err
		}
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchInstanceTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	case "AMI":
		if len(images) == 0 {
			fmt.Fprintln(w, "No AMIs found.")
			return nil
		}
		img, err := pickImage(ctx, "Select an AMI", "", images)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, img.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel = img.ImageID, imageLabel(img)
		tags, err = fetchImageTags(ctx, client, resourceID)
		if err != nil {
			return err
		}
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchImageTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	case "Launch Template":
		if len(launchTemplates) == 0 {
			fmt.Fprintln(w, "No launch templates found.")
			return nil
		}
		lt, err := pickLaunchTemplate(ctx, "Select a launch template", "", launchTemplates)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, lt.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel = lt.TemplateID, launchTemplateLabel(lt)
		tags, err = fetchLaunchTemplateTags(ctx, client, resourceID)
		if err != nil {
			return err
		}
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchLaunchTemplateTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	case "Key Pair":
		if len(keyPairs) == 0 {
			fmt.Fprintln(w, "No key pairs found.")
			return nil
		}
		kp, err := pickKeyPair(ctx, "Select a key pair", "", keyPairs)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, kp.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel = kp.KeyPairID, keyPairLabel(kp)
		tags, err = fetchKeyPairTags(ctx, client, resourceID)
		if err != nil {
			return err
		}
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchKeyPairTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	case "S3 Bucket":
		if len(buckets) == 0 {
			fmt.Fprintln(w, "No buckets found.")
			return nil
		}
		bucket, err := pickBucket(ctx, "Select a bucket", "", buckets)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := newS3Client(ctx, bucket.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel = bucket.Name, bucketLabel(bucket)
		tags, err = fetchBucketTags(ctx, client, resourceID)
		if err != nil {
			return err
		}
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchBucketTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error {
			return applyBucketTagChange(ctx, client, params)
		}
	case "IAM Role":
		roles, err := inventory.ListIAMRoleSummaries(ctx, iamClient, originTag)
		if err != nil {
			return err
		}
		if len(roles) == 0 {
			fmt.Fprintln(w, "No IAM roles found.")
			return nil
		}
		role, err := pickIAMRole(ctx, "Select an IAM role", "", roles)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		resourceID, resourceLabel = role.Name, iamRoleLabel(role)
		tags = role.Tags
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchIAMRoleTags(ctx, iamClient, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error {
			return applyIAMRoleTagChange(ctx, iamClient, params)
		}
	case "IAM Instance Profile":
		profiles, err := inventory.ListIAMInstanceProfileSummaries(ctx, iamClient, originTag)
		if err != nil {
			return err
		}
		if len(profiles) == 0 {
			fmt.Fprintln(w, "No IAM instance profiles found.")
			return nil
		}
		profile, err := pickIAMInstanceProfile(ctx, "Select an IAM instance profile", "", profiles)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		resourceID, resourceLabel = profile.Name, iamInstanceProfileLabel(profile)
		tags = profile.Tags
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchIAMInstanceProfileTags(ctx, iamClient, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error {
			return applyIAMInstanceProfileTagChange(ctx, iamClient, params)
		}
	case "IAM Policy":
		policies, err := inventory.ListIAMPolicySummaries(ctx, iamClient, originTag)
		if err != nil {
			return err
		}
		if len(policies) == 0 {
			fmt.Fprintln(w, "No IAM policies found.")
			return nil
		}
		policy, err := pickIAMPolicy(ctx, "Select an IAM policy", "", policies)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		resourceID, resourceLabel = policy.ARN, iamPolicyLabel(policy)
		tags = policy.Tags
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchIAMPolicyTags(ctx, iamClient, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error {
			return applyIAMPolicyTagChange(ctx, iamClient, params)
		}
	case "EBS Volume":
		volumes, err := inventory.ListVolumes(ctx, clients)
		if err != nil {
			return err
		}
		if len(volumes) == 0 {
			fmt.Fprintln(w, "No EBS volumes found.")
			return nil
		}
		vol, err := pickVolume(ctx, "Select an EBS volume", "", volumes)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, vol.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel, tags = vol.VolumeID, volumeLabel(vol), vol.Tags
		fetchTags = func(ctx context.Context) (map[string]string, error) { return fetchVolumeTags(ctx, client, resourceID) }
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	case "EBS Snapshot":
		snapshots, err := inventory.ListSnapshots(ctx, clients)
		if err != nil {
			return err
		}
		if len(snapshots) == 0 {
			fmt.Fprintln(w, "No EBS snapshots found.")
			return nil
		}
		snap, err := pickSnapshot(ctx, "Select an EBS snapshot", "", snapshots)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, snap.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel, tags = snap.SnapshotID, snapshotLabel(snap), snap.Tags
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchSnapshotTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	case "Network Interface":
		interfaces, err := inventory.ListNetworkInterfaces(ctx, clients)
		if err != nil {
			return err
		}
		if len(interfaces) == 0 {
			fmt.Fprintln(w, "No network interfaces found.")
			return nil
		}
		eni, err := pickNetworkInterface(ctx, "Select a network interface", "", interfaces)
		if err != nil {
			return cancelledIsNil(w, err)
		}
		client, err := resolveEC2(clients, eni.Region)
		if err != nil {
			return err
		}
		resourceID, resourceLabel, tags = eni.ID, networkInterfaceLabel(eni), eni.Tags
		fetchTags = func(ctx context.Context) (map[string]string, error) {
			return fetchNetworkInterfaceTags(ctx, client, resourceID)
		}
		apply = func(ctx context.Context, params TagChangeParams) error { return ApplyTagChange(ctx, client, params) }
	}

	return manageTagsForResource(ctx, w, apply, resourceID, resourceLabel, tags, fetchTags, menuInput, menuOutput)
}

// instanceTaggedResources/imageTaggedResources/launchTemplateTaggedResources/
// keyPairTaggedResources convert one resource kind's already-fetched
// inventory listing into ui.TaggedResource rows for "Show all tags" --
// pure data transforms, unit-testable without driving
// tui.RunListView's interactive loop (same split as internal/ui's own
// *ListViewConfig helpers).
func instanceTaggedResources(instances []inventory.Instance) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(instances))
	for i, inst := range instances {
		rows[i] = ui.TaggedResource{ID: inst.InstanceID, Label: instanceLabel(inst), Tags: inst.Tags}
	}
	return rows
}

func imageTaggedResources(images []inventory.Image) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(images))
	for i, img := range images {
		rows[i] = ui.TaggedResource{ID: img.ImageID, Label: imageLabel(img), Tags: img.Tags}
	}
	return rows
}

func launchTemplateTaggedResources(templates []inventory.LaunchTemplate) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(templates))
	for i, lt := range templates {
		rows[i] = ui.TaggedResource{ID: lt.TemplateID, Label: launchTemplateLabel(lt), Tags: lt.Tags}
	}
	return rows
}

func keyPairTaggedResources(keyPairs []inventory.KeyPair) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(keyPairs))
	for i, kp := range keyPairs {
		rows[i] = ui.TaggedResource{ID: kp.KeyPairID, Label: keyPairLabel(kp), Tags: kp.Tags}
	}
	return rows
}

// bucketTaggedResources converts buckets into ui.TaggedResource rows
// for "Show all tags", same shape as instanceTaggedResources/etc, but
// -- unlike those four -- this makes one s3:GetBucketTagging call per
// bucket rather than reading an already-fetched field: inventory.Bucket
// only carries its single-tag-filtered Purpose (bucketPurpose), not a
// full tag map, and deliberately isn't extended to carry one -- doing
// so would mean ListBuckets (called by every S3 screen, not just this
// one) pays for a GetBucketTagging call on every bucket it lists,
// every time, even when nothing needs tags (DECISIONS.md, "Tag
// Management: a fourth domain...", "Show all tags" design). This
// on-demand fetch is scoped to this action alone.
func bucketTaggedResources(ctx context.Context, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), buckets []inventory.Bucket) ([]ui.TaggedResource, error) {
	rows := make([]ui.TaggedResource, len(buckets))
	for i, b := range buckets {
		client, err := newS3Client(ctx, b.Region)
		if err != nil {
			return nil, fmt.Errorf("%s: building client for region %s: %w", b.Name, b.Region, err)
		}
		tags, err := fetchBucketTags(ctx, client, b.Name)
		if err != nil {
			return nil, fmt.Errorf("%s: fetching tags: %w", b.Name, err)
		}
		rows[i] = ui.TaggedResource{ID: b.Name, Label: bucketLabel(b), Tags: tags}
	}
	return rows, nil
}

// iamRoleTaggedResources/iamInstanceProfileTaggedResources/
// iamPolicyTaggedResources convert an already-fetched IAM summary list
// into ui.TaggedResource rows for "Show all tags" -- pure data
// transforms, same shape as instanceTaggedResources/etc above. No extra
// API cost: each summary's Tags field is already populated by
// inventory.ListIAM*Summaries (see IAMRoleSummary.Tags' doc comment).
func iamRoleTaggedResources(roles []inventory.IAMRoleSummary) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(roles))
	for i, r := range roles {
		rows[i] = ui.TaggedResource{ID: r.Name, Label: iamRoleLabel(r), Tags: r.Tags}
	}
	return rows
}

func iamInstanceProfileTaggedResources(profiles []inventory.IAMInstanceProfileSummary) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(profiles))
	for i, p := range profiles {
		rows[i] = ui.TaggedResource{ID: p.Name, Label: iamInstanceProfileLabel(p), Tags: p.Tags}
	}
	return rows
}

func iamPolicyTaggedResources(policies []inventory.IAMPolicySummary) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(policies))
	for i, p := range policies {
		rows[i] = ui.TaggedResource{ID: p.ARN, Label: iamPolicyLabel(p), Tags: p.Tags}
	}
	return rows
}

// "Show all tags" has an ID column of its own beside the LABEL column, which the
// list view cuts at 40 characters. A picker label leads with the ID, so using it
// here repeated the ID and cut the state off (found 2026-10-19). These are the
// details alone, ordered so what identifies the resource (size, state, date) comes
// before the long parts (what it is attached to, a snapshot's description).
func volumeListDetail(v inventory.Volume) string {
	attached := "unattached"
	if v.AttachedTo != "" {
		attached = "attached to " + v.AttachedTo
	}
	return fmt.Sprintf("%d GiB %s, %s, %s, %s", v.SizeGiB, v.VolumeType, v.State, attached, v.Region)
}

func snapshotListDetail(s inventory.Snapshot) string {
	return fmt.Sprintf("%d GiB, %s, %s, %s, %s", s.VolumeSizeGiB, s.State, s.Started, s.Region, s.Description)
}

func networkInterfaceListDetail(n inventory.NetworkInterface) string {
	attached := "unattached"
	if n.AttachedTo != "" {
		attached = "attached to " + n.AttachedTo
	}
	return fmt.Sprintf("%s, %s, %s, %s", n.Status, n.PrivateIP, attached, n.Region)
}

func volumeTaggedResources(volumes []inventory.Volume) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(volumes))
	for i, v := range volumes {
		rows[i] = ui.TaggedResource{ID: v.VolumeID, Label: volumeListDetail(v), Tags: v.Tags}
	}
	return rows
}

func snapshotTaggedResources(snapshots []inventory.Snapshot) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(snapshots))
	for i, s := range snapshots {
		rows[i] = ui.TaggedResource{ID: s.SnapshotID, Label: snapshotListDetail(s), Tags: s.Tags}
	}
	return rows
}

func networkInterfaceTaggedResources(interfaces []inventory.NetworkInterface) []ui.TaggedResource {
	rows := make([]ui.TaggedResource, len(interfaces))
	for i, n := range interfaces {
		rows[i] = ui.TaggedResource{ID: n.ID, Label: networkInterfaceListDetail(n), Tags: n.Tags}
	}
	return rows
}

// ShowAllTags runs the Tag Management domain's "Show all tags" action
// (DESIGN.md, "Tag Management Domain"): pick a resource kind, then
// list every resource of that kind with its full tag set in the
// shared List-tier component. Deliberately one type-scoped listing at
// a time -- reusing the same kind picker as ManageResourceTags, not a
// separate resource picker (there's nothing to narrow down to; every
// resource of the chosen kind is shown at once) -- rather than one
// combined table across every kind (DECISIONS.md, "Tag Management: a
// fourth domain...", rejected alternatives: no shared row shape, and
// tag key sets vary per resource regardless).
func ShowAllTags(ctx context.Context, w io.Writer, ec2Clients map[string]awsclient.EC2API, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), iamClient awsclient.IAMAPI, originTag config.OriginTagConfig, instances []inventory.Instance, images []inventory.Image, launchTemplates []inventory.LaunchTemplate, keyPairs []inventory.KeyPair, buckets []inventory.Bucket) error {
	return showAllTags(ctx, w, ec2Clients, newS3Client, iamClient, originTag, instances, images, launchTemplates, keyPairs, buckets, nil, nil)
}

// showAllTags is ShowAllTags's testable core: menuInput/menuOutput are
// nil in production and supplied by tests to drive the kind picker (a
// Menu-tier huh.Select, pipe-testable) through its accessible-mode
// path. The subsequent ui.DisplayAllTags call is a real bubbletea
// Program (tui.RunListView) that can't be pipe-tested -- same accepted
// limitation as DisplayInstances/DisplayImages/etc, so only the
// row-building conversion functions above and tagsListViewConfig
// (internal/ui) are unit-tested directly. IAM Role/Instance Profile/
// Policy (Phase 20.37) fetch fresh via iamClient/originTag rather than
// accepting a pre-fetched slice, matching ManageResourceTags' own IAM
// cases above.
func showAllTags(ctx context.Context, w io.Writer, ec2Clients map[string]awsclient.EC2API, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), iamClient awsclient.IAMAPI, originTag config.OriginTagConfig, instances []inventory.Instance, images []inventory.Image, launchTemplates []inventory.LaunchTemplate, keyPairs []inventory.KeyPair, buckets []inventory.Bucket, menuInput io.Reader, menuOutput io.Writer) error {
	kind, err := pickString(w, "Show all tags for", "Lists every resource of the chosen kind with its complete tag set.", hintCancel, tagManagementKinds, menuInput, menuOutput)
	if err != nil {
		return cancelledIsNil(w, err)
	}

	title, rows, err := taggedResourcesForKind(ctx, kind, TagSources{
		EC2Clients: ec2Clients, NewS3Client: newS3Client, IAMClient: iamClient, OriginTag: originTag,
		Instances: instances, Images: images, LaunchTemplates: launchTemplates, KeyPairs: keyPairs, Buckets: buckets,
	})
	if err != nil {
		return err
	}
	if title == "" {
		return nil
	}
	return ui.DisplayAllTags(ctx, title, rows)
}

// TagSources is everything "Show all tags" reads, for either the interactive
// view or the non-interactive form: the preloaded EC2 and key pair listings,
// the S3 bucket list (whose tags are fetched on demand) and the IAM client.
type TagSources struct {
	// EC2Clients, one per region, serve the kinds listed fresh each time (EBS volumes, snapshots
	// and network interfaces).
	EC2Clients      map[string]awsclient.EC2API
	NewS3Client     func(ctx context.Context, region string) (awsclient.S3API, error)
	IAMClient       awsclient.IAMAPI
	OriginTag       config.OriginTagConfig
	Instances       []inventory.Instance
	Images          []inventory.Image
	LaunchTemplates []inventory.LaunchTemplate
	KeyPairs        []inventory.KeyPair
	Buckets         []inventory.Bucket
}

// taggedResourcesForKind returns one kind's screen title and rows, fetching
// whatever that kind needs (bucket tags, the IAM lists). An unknown kind
// returns an empty title and no error.
func taggedResourcesForKind(ctx context.Context, kind string, src TagSources) (title string, rows []ui.TaggedResource, err error) {
	switch kind {
	case "Instance":
		return "EC2 Instances -- All Tags", instanceTaggedResources(src.Instances), nil
	case "AMI":
		return "AMIs -- All Tags", imageTaggedResources(src.Images), nil
	case "Launch Template":
		return "Launch Templates -- All Tags", launchTemplateTaggedResources(src.LaunchTemplates), nil
	case "Key Pair":
		return "Key Pairs -- All Tags", keyPairTaggedResources(src.KeyPairs), nil
	case "S3 Bucket":
		rows, err := bucketTaggedResources(ctx, src.NewS3Client, src.Buckets)
		return "S3 Buckets -- All Tags", rows, err
	case "IAM Role":
		roles, err := inventory.ListIAMRoleSummaries(ctx, src.IAMClient, src.OriginTag)
		if err != nil {
			return "", nil, err
		}
		return "IAM Roles -- All Tags", iamRoleTaggedResources(roles), nil
	case "IAM Instance Profile":
		profiles, err := inventory.ListIAMInstanceProfileSummaries(ctx, src.IAMClient, src.OriginTag)
		if err != nil {
			return "", nil, err
		}
		return "IAM Instance Profiles -- All Tags", iamInstanceProfileTaggedResources(profiles), nil
	case "IAM Policy":
		policies, err := inventory.ListIAMPolicySummaries(ctx, src.IAMClient, src.OriginTag)
		if err != nil {
			return "", nil, err
		}
		return "IAM Policies -- All Tags", iamPolicyTaggedResources(policies), nil
	case "EBS Volume":
		volumes, err := inventory.ListVolumes(ctx, src.EC2Clients)
		if err != nil {
			return "", nil, err
		}
		return "EBS Volumes -- All Tags", volumeTaggedResources(volumes), nil
	case "EBS Snapshot":
		snapshots, err := inventory.ListSnapshots(ctx, src.EC2Clients)
		if err != nil {
			return "", nil, err
		}
		return "EBS Snapshots -- All Tags", snapshotTaggedResources(snapshots), nil
	case "Network Interface":
		interfaces, err := inventory.ListNetworkInterfaces(ctx, src.EC2Clients)
		if err != nil {
			return "", nil, err
		}
		return "Network Interfaces -- All Tags", networkInterfaceTaggedResources(interfaces), nil
	}
	return "", nil, nil
}

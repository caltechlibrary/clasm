package workflow

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
	"github.com/caltechlibrary/clasm/internal/ui"
)

func promptS3Region(w io.Writer, regions []string, input io.Reader, output io.Writer) (string, error) {
	return pickString(w, "Select a region", "Which configured AWS region should this bucket be created in?", hintCancel, regions, input, output)
}

// validateBucketName checks a bucket name against S3's naming rules
// locally (DESIGN.md, Feature 18), rejecting with a clear message before
// ever calling AWS: 3-63 characters, lowercase letters/digits/hyphens/
// dots only, no leading or trailing hyphen.
func validateBucketName(name string) error {
	if len(name) < 3 || len(name) > 63 {
		return errors.New("bucket name must be 3-63 characters long")
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '.':
		default:
			return fmt.Errorf("bucket name must contain only lowercase letters, digits, hyphens, and dots (found %q)", r)
		}
	}
	if name[0] == '-' || name[len(name)-1] == '-' {
		return errors.New("bucket name must not start or end with a hyphen")
	}
	return nil
}

// kindLabels are what the menu shows for each kind, in BucketKinds order.
var kindLabels = map[string]string{
	KindPrivate:           "Private data bucket (backups, internal data)",
	KindWebsiteCampus:     "Website, campus network only (test sites)",
	KindWebsitePublic:     "Website, public (anyone can read it)",
	KindWebsiteCloudFront: "Website behind CloudFront (bucket stays private)",
}

// CreateBucket runs the S3 domain's "Create Bucket" workflow (DR-0214): pick one of the
// four kinds of bucket the group runs, then the name, region and Environment (and for
// some kinds a Purpose or distribution), and hand the result to createBucketKind, the
// same core `clasm s3 create-bucket` uses. Every kind creates the bucket with all four
// Block Public Access settings on and tags it; a world-readable kind asks for the
// bucket's name typed back before anything is created.
// newS3Client builds a client scoped to the chosen region -- there is no existing
// bucket to discover a region from via BucketRegion.
func CreateBucket(ctx context.Context, w io.Writer, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), regions []string, originTag config.OriginTagConfig, accountID string) error {
	return createBucket(ctx, w, newS3Client, regions, originTag, accountID, nil, nil)
}

// createBucket is CreateBucket's testable core: menuInput/menuOutput are nil in
// production and are supplied by tests to drive the prompts through their accessible-
// mode pipe path. All prompts share one reader/writer pair, read one line at a time.
func createBucket(ctx context.Context, w io.Writer, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), regions []string, originTag config.OriginTagConfig, accountID string, menuInput io.Reader, menuOutput io.Writer) error {
	labels := make([]string, len(BucketKinds))
	for i, k := range BucketKinds {
		labels[i] = kindLabels[k]
	}
	pickedLabel, err := pickString(w, "Select the kind of bucket", "What the bucket is for decides who can read it. Every kind starts with all public access blocked.", hintCancel, labels, menuInput, menuOutput)
	if err != nil {
		return cancelledIsNil(w, err)
	}
	spec := CreateSpec{AccountID: accountID, OriginTag: originTag}
	for i, l := range labels {
		if l == pickedLabel {
			spec.Kind = BucketKinds[i]
		}
	}

	spec.Name, err = ui.Prompt("Bucket name", ui.WithValidator(validateBucketName), ui.WithIO(menuInput, menuOutput))
	if err != nil {
		return err
	}
	spec.Region, err = promptS3Region(w, regions, menuInput, menuOutput)
	if err != nil {
		return cancelledIsNil(w, err)
	}
	spec.Environment, err = pickString(w, "Select the environment", "Tagged on the bucket (Environment). Campus-only buckets are for test and development only.", hintCancel, EnvironmentValues, menuInput, menuOutput)
	if err != nil {
		return cancelledIsNil(w, err)
	}
	if spec.Kind == KindPrivate {
		spec.Purpose, err = pickString(w, "Select the bucket's purpose", "Tagged on the bucket and read back later by Manage Lifecycle Policies to decide which guided flow to offer.", hintCancel, privatePurposes, menuInput, menuOutput)
		if err != nil {
			return cancelledIsNil(w, err)
		}
	}
	if spec.Kind == KindWebsiteCloudFront {
		spec.DistributionID, err = ui.Prompt("CloudFront distribution ID (leave empty if it does not exist yet)",
			ui.WithValidator(func(s string) error {
				if s == "" || distributionIDPattern.MatchString(s) {
					return nil
				}
				return errors.New("a distribution ID looks like E1ABCDEFGHIJKL")
			}), ui.WithIO(menuInput, menuOutput))
		if err != nil {
			return err
		}
	}

	spec, err = prepareCreateSpec(spec)
	if err != nil {
		return err
	}
	client, err := newS3Client(ctx, spec.Region)
	if err != nil {
		return err
	}
	return createBucketKind(ctx, w, client, spec, createOpts{
		Confirm: func(q string, plan []string) (bool, error) {
			for _, line := range plan {
				fmt.Fprintln(w, "  "+line)
			}
			fmt.Fprintln(w, "This makes the bucket's website readable by anyone on the Internet.")
			ok, err := ConfirmDestructive([]string{spec.Name}, WithConfirmIO(menuInput, menuOutput))
			if err == nil && !ok {
				fmt.Fprintln(w, "Cancelled; nothing was created.")
			}
			return ok, err
		},
	})
}

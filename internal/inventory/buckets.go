package inventory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/caltechlibrary/clasm/internal/awsclient"
)

// Bucket is an S3 bucket as displayed/managed by awsops (DESIGN.md,
// Feature 17: "List Buckets"). Unlike Compute-domain resources, buckets
// are account-wide, not per-region.
type Bucket struct {
	Name          string
	Region        string
	StaticWebsite bool
	Purpose       string // "website", "backup", "internal", or "" (untagged)
	// Created is the creation date, YYYY-MM-DD.
	Created string
}

// ListBuckets calls s3:ListBuckets once on client (a control-plane call,
// safe from any region), then fans out one goroutine per bucket to
// resolve its region (via s3:GetBucketLocation on client, also
// control-plane-safe) and enrich it with its static-website and Purpose-
// tag state. Those last two are bucket-content calls, so each goroutine
// builds its own region-scoped client via newClient first -- calling them
// against the wrong region's client 301s with no useful detail (see
// DECISIONS.md, "Resolve a bucket's actual region before Backup Archive &
// Trim's access check"; the same risk applies here). A
// NoSuchWebsiteConfiguration error and a missing Purpose tag
// (NoSuchTagSet, or a tag set with no Purpose key) are not fan-out
// errors -- they just mean StaticWebsite: false / Purpose: "".
func ListBuckets(ctx context.Context, client awsclient.S3API, newClient func(ctx context.Context, region string) (awsclient.S3API, error)) ([]Bucket, error) {
	out, err := client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return nil, fmt.Errorf("listing buckets: %w", err)
	}

	type result struct {
		bucket Bucket
		err    error
	}

	results := make(chan result, len(out.Buckets))
	var wg sync.WaitGroup
	for _, b := range out.Buckets {
		name, created := aws.ToString(b.Name), dateOf(b.CreationDate)
		wg.Add(1)
		go func(name, created string) {
			defer wg.Done()
			bucket, err := enrichBucket(ctx, client, newClient, name)
			bucket.Created = created
			results <- result{bucket: bucket, err: err}
		}(name, created)
	}
	wg.Wait()
	close(results)

	var all []Bucket
	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		all = append(all, r.bucket)
	}
	// The fan-out above completes in whatever order each goroutine's AWS
	// calls happen to finish, so without this the list's order would be
	// nondeterministic run to run. Sorting by name also lets an operator
	// find a known bucket by eye instead of scanning an unordered list.
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all, nil
}

func enrichBucket(ctx context.Context, client awsclient.S3API, newClient func(ctx context.Context, region string) (awsclient.S3API, error), name string) (Bucket, error) {
	region, err := retryTransient(ctx, func() (string, error) { return bucketRegion(ctx, client, name) })
	if err != nil {
		return Bucket{}, fmt.Errorf("%s: determining region: %w", name, err)
	}

	regionClient, err := newClient(ctx, region)
	if err != nil {
		return Bucket{}, fmt.Errorf("%s: building client for region %s: %w", name, region, err)
	}

	staticWebsite, err := retryTransient(ctx, func() (bool, error) { return bucketHasStaticWebsite(ctx, regionClient, name) })
	if err != nil {
		return Bucket{}, fmt.Errorf("%s: checking static website configuration: %w", name, err)
	}

	purpose, err := retryTransient(ctx, func() (string, error) { return bucketPurpose(ctx, regionClient, name) })
	if err != nil {
		return Bucket{}, fmt.Errorf("%s: reading Purpose tag: %w", name, err)
	}

	return Bucket{Name: name, Region: region, StaticWebsite: staticWebsite, Purpose: purpose}, nil
}

// bucketRegion mirrors workflow.BucketRegion's LocationConstraint
// decoding -- duplicated rather than shared, since inventory cannot
// import workflow (workflow already imports inventory).
func bucketRegion(ctx context.Context, client awsclient.S3API, name string) (string, error) {
	out, err := client.GetBucketLocation(ctx, &s3.GetBucketLocationInput{Bucket: aws.String(name)})
	if err != nil {
		return "", err
	}
	switch out.LocationConstraint {
	case "":
		return "us-east-1", nil
	case "EU":
		return "eu-west-1", nil
	default:
		return string(out.LocationConstraint), nil
	}
}

func bucketHasStaticWebsite(ctx context.Context, client awsclient.S3API, name string) (bool, error) {
	_, err := client.GetBucketWebsite(ctx, &s3.GetBucketWebsiteInput{Bucket: aws.String(name)})
	if err != nil {
		if isS3ErrorCode(err, "NoSuchWebsiteConfiguration") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func bucketPurpose(ctx context.Context, client awsclient.S3API, name string) (string, error) {
	out, err := client.GetBucketTagging(ctx, &s3.GetBucketTaggingInput{Bucket: aws.String(name)})
	if err != nil {
		if isS3ErrorCode(err, "NoSuchTagSet") {
			return "", nil
		}
		return "", err
	}
	for _, tag := range out.TagSet {
		if aws.ToString(tag.Key) == "Purpose" {
			return aws.ToString(tag.Value), nil
		}
	}
	return "", nil
}

func isS3ErrorCode(err error, code string) bool {
	apiErr, ok := errors.AsType[smithy.APIError](err)
	return ok && apiErr.ErrorCode() == code
}

// transientRetryDelays is the wait before each retry of a per-bucket call that
// failed with a transient network error: one try, then one retry per entry.
// A variable so a test can shorten it.
var transientRetryDelays = []time.Duration{250 * time.Millisecond, 500 * time.Millisecond}

// isTransientNetworkError reports whether err looks like a passing network
// fault worth another try: a DNS lookup that did not resolve, a reset
// connection, a truncated response, or a timeout. An answer from S3 itself
// (AccessDenied, NoSuchBucket, ...) is definitive and never retried, and neither
// is a cancelled context.
func isTransientNetworkError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var dnsErr *net.DNSError
	var netErr net.Error
	switch {
	case errors.As(err, &dnsErr):
		return true
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.ErrUnexpectedEOF):
		return true
	case errors.As(err, &netErr):
		return netErr.Timeout()
	}
	return false
}

// retryTransient runs call, and runs it again after each of transientRetryDelays
// while it fails with a transient network error. The wait ends early, with the
// error already in hand, if ctx is done. Startup makes three calls per bucket for
// every bucket in the account, so without this one DNS blip ended the whole run
// (found 2026-10-19).
func retryTransient[T any](ctx context.Context, call func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		out, err := call()
		if err == nil || !isTransientNetworkError(err) || attempt >= len(transientRetryDelays) {
			return out, err
		}
		select {
		case <-ctx.Done():
			return out, err
		case <-time.After(transientRetryDelays[attempt]):
		}
	}
}

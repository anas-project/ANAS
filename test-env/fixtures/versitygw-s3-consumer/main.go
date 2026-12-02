// TEST_CASES: S3-T-001
// A real AWS SDK client for the isolated VersityGW release harness. Credentials
// arrive through stdin; only check names and object digests reach stdout.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type principal struct{ Access, Secret, Bucket string }
type input struct {
	Endpoint, EntryIP, Region, CAFile, Mode, ProbeBucket string
	Root, First, Second                                  principal
}

var checks []string

func require(ok bool, name string) {
	if !ok {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"passed": false, "failed_check": name, "checks": checks})
		os.Exit(1)
	}
	checks = append(checks, name)
}

func errorCode(err error) string {
	var api smithy.APIError
	if errors.As(err, &api) {
		return api.ErrorCode()
	}
	return ""
}

func denied(err error) bool {
	switch errorCode(err) {
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		return true
	}
	return false
}

func main() {
	var in input
	require(json.NewDecoder(io.LimitReader(os.Stdin, 65536)).Decode(&in) == nil, "private-input")
	u, err := url.Parse(in.Endpoint)
	require(err == nil && u.Scheme == "https" && u.User == nil && net.ParseIP(in.EntryIP) != nil && strings.HasPrefix(in.ProbeBucket, "anas-e2e-"), "isolated-endpoint")
	pem, err := os.ReadFile(in.CAFile)
	require(err == nil, "read-test-ca")
	pool := x509.NewCertPool()
	require(pool.AppendCertsFromPEM(pem), "trust-test-ca")
	port := u.Port()
	if port == "" {
		port = "443"
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(in.EntryIP, port))
		}}
	httpClient := &http.Client{Transport: transport, Timeout: 60 * time.Second}
	client := func(p principal) *s3.Client {
		return s3.New(s3.Options{BaseEndpoint: aws.String(in.Endpoint), Region: in.Region, UsePathStyle: true,
			Credentials: credentials.NewStaticCredentialsProvider(p.Access, p.Secret, ""), HTTPClient: httpClient})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	first, second, root := client(in.First), client(in.Second), client(in.Root)
	key := "release-seed.txt"
	content := []byte("ANAS VersityGW release recovery fixture\n")
	read := func(c *s3.Client, bucket, name string) ([]byte, error) {
		out, e := c.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(name)})
		if e != nil {
			return nil, e
		}
		defer out.Body.Close()
		return io.ReadAll(out.Body)
	}
	if in.Mode == "verify" {
		body, e := read(first, in.First.Bucket, key)
		require(e == nil && bytes.Equal(body, content), "restored-resource-object")
		_, e = read(first, in.Second.Bucket, key)
		require(denied(e), "restored-resource-isolation")
	} else if in.Mode == "reject" {
		_, e := read(first, in.First.Bucket, key)
		require(denied(e), "retired-credential-denied")
	} else if in.Mode == "exercise" {
		_, err = root.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(in.ProbeBucket)})
		require(err == nil, "bucket-create")
		_, err = root.ListBuckets(ctx, &s3.ListBucketsInput{})
		require(err == nil, "bucket-list")
		_, err = root.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: aws.String(in.ProbeBucket)})
		require(err == nil, "bucket-delete")
		for _, item := range []struct {
			c *s3.Client
			p principal
		}{{first, in.First}, {second, in.Second}} {
			_, err = item.c.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(item.p.Bucket), Key: aws.String(key), Body: bytes.NewReader(content)})
			require(err == nil, "resource-object-put")
		}
		body, e := read(first, in.First.Bucket, key)
		require(e == nil && bytes.Equal(body, content), "object-get-hash")
		list, e := first.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(in.First.Bucket)})
		require(e == nil && len(list.Contents) > 0, "list-objects-v2")
		rangeOut, e := first.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(key), Range: aws.String("bytes=5-14")})
		require(e == nil, "range-response")
		body, e = io.ReadAll(rangeOut.Body)
		rangeOut.Body.Close()
		require(e == nil && bytes.Equal(body, content[5:15]), "range-content")
		_, e = read(first, in.Second.Bucket, key)
		require(denied(e), "cross-principal-denied")
		wrong := client(principal{Access: in.First.Access, Secret: "virtual-wrong-secret"})
		_, e = read(wrong, in.First.Bucket, key)
		require(denied(e), "wrong-credential-denied")
		presigned, e := s3.NewPresignClient(first).PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(key)})
		require(e == nil, "presigned-url-created")
		response, e := httpClient.Get(presigned.URL)
		require(e == nil && response.StatusCode == 200, "presigned-url-accepted")
		body, e = io.ReadAll(response.Body)
		response.Body.Close()
		require(e == nil && bytes.Equal(body, content), "presigned-content")
		multiKey := "multipart-fixture.bin"
		upload, e := first.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(multiKey)})
		require(e == nil, "multipart-create")
		part := bytes.Repeat([]byte("A"), 5*1024*1024)
		one, e := first.UploadPart(ctx, &s3.UploadPartInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(multiKey), UploadId: upload.UploadId, PartNumber: aws.Int32(1), Body: bytes.NewReader(part)})
		require(e == nil, "multipart-part-one")
		two, e := first.UploadPart(ctx, &s3.UploadPartInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(multiKey), UploadId: upload.UploadId, PartNumber: aws.Int32(2), Body: bytes.NewReader(content)})
		require(e == nil, "multipart-part-two")
		_, e = first.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(multiKey), UploadId: upload.UploadId, MultipartUpload: &types.CompletedMultipartUpload{Parts: []types.CompletedPart{{ETag: one.ETag, PartNumber: aws.Int32(1)}, {ETag: two.ETag, PartNumber: aws.Int32(2)}}}})
		require(e == nil, "multipart-complete")
		body, e = read(first, in.First.Bucket, multiKey)
		require(e == nil && bytes.Equal(body, append(part, content...)), "multipart-content")
		_, e = first.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(in.First.Bucket), Key: aws.String(multiKey)})
		require(e == nil, "object-delete")
		_, e = read(first, in.First.Bucket, multiKey)
		require(errorCode(e) == "NoSuchKey", "deleted-object-absent")
	} else {
		require(false, "supported-mode")
	}
	digest := sha256.Sum256(content)
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"passed": true, "checks": checks, "object_sha256": hex.EncodeToString(digest[:]), "sdk": "aws-sdk-go-v2"})
}

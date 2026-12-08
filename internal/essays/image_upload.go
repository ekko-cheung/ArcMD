package essays

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	bucketNamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,61}[a-z0-9])$`)
	accountPattern    = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
	keyPattern        = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

type imageBucket struct {
	provider, bucket, region, endpoint, accessKey, secret string
	publicURL                                             *url.URL
}

func configuredBucket(provider string, options map[string]string) (imageBucket, error) {
	bucket := imageBucket{provider: provider, bucket: strings.TrimSpace(options["bucket"]),
		accessKey: strings.TrimSpace(options["accessKeyId"]), secret: strings.TrimSpace(options["secretAccessKey"])}
	if !bucketNamePattern.MatchString(bucket.bucket) {
		return imageBucket{}, errors.New("enter a valid image bucket name")
	}
	if !keyPattern.MatchString(bucket.accessKey) || bucket.secret == "" {
		return imageBucket{}, errors.New("enter the bucket access key and secret")
	}
	publicURL, err := url.Parse(strings.TrimSpace(options["publicUrl"]))
	if err != nil || publicURL.Scheme != "https" || publicURL.Hostname() == "" ||
		publicURL.User != nil || publicURL.RawQuery != "" || publicURL.ForceQuery || publicURL.Fragment != "" {
		return imageBucket{}, errors.New("enter an HTTPS public image URL without credentials, a query, or a fragment")
	}
	bucket.publicURL = publicURL
	switch provider {
	case "r2":
		account := strings.TrimSpace(options["accountId"])
		if !accountPattern.MatchString(account) {
			return imageBucket{}, errors.New("enter the 32-character Cloudflare Account ID")
		}
		bucket.region = "auto"
		bucket.endpoint = "https://" + account + ".r2.cloudflarestorage.com/" + bucket.bucket
	case "oss":
		bucket.region = strings.TrimSpace(options["region"])
		if !bucketNamePattern.MatchString(bucket.region) {
			return imageBucket{}, errors.New("enter a valid OSS region")
		}
		bucket.endpoint = "https://" + bucket.bucket + ".oss-" + bucket.region + ".aliyuncs.com"
	default:
		return imageBucket{}, fmt.Errorf("unknown image provider %q", provider)
	}
	return bucket, nil
}

func (b imageBucket) sign(req *http.Request, data []byte, contentType string, now time.Time) {
	timestamp := now.UTC().Format("20060102T150405Z")
	date := timestamp[:8]
	algorithm, prefix, service, terminator := "AWS4-HMAC-SHA256", "AWS4", "s3", "aws4_request"
	dateHeader, hashHeader := "x-amz-date", "x-amz-content-sha256"
	headersField, names := "SignedHeaders", "content-type;host;x-amz-content-sha256;x-amz-date"
	path, payloadHash := req.URL.EscapedPath(), fmt.Sprintf("%x", sha256.Sum256(data))
	if b.provider == "oss" {
		algorithm, prefix, service, terminator = "OSS4-HMAC-SHA256", "aliyun_v4", "oss", "aliyun_v4_request"
		dateHeader, hashHeader = "x-oss-date", "x-oss-content-sha256"
		headersField, names = "AdditionalHeaders", "host"
		path, payloadHash = "/"+b.bucket+path, "UNSIGNED-PAYLOAD"
	}
	canonical := fmt.Sprintf("PUT\n%s\n\ncontent-type:%s\nhost:%s\n%s:%s\n%s:%s\n\n%s\n%s",
		path, contentType, req.URL.Hostname(), hashHeader, payloadHash, dateHeader, timestamp, names, payloadHash)
	scope := strings.Join([]string{date, b.region, service, terminator}, "/")
	toSign := fmt.Sprintf("%s\n%s\n%s\n%x", algorithm, timestamp, scope, sha256.Sum256([]byte(canonical)))
	key := []byte(prefix + b.secret)
	for _, part := range []string{date, b.region, service, terminator} {
		key = signUploadPart(key, part)
	}
	req.Header.Set("Authorization", fmt.Sprintf("%s Credential=%s/%s,%s=%s,Signature=%x",
		algorithm, b.accessKey, scope, headersField, names, signUploadPart(key, toSign)))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set(dateHeader, timestamp)
	req.Header.Set(hashHeader, payloadHash)
}

func signUploadPart(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (b imageBucket) upload(ctx context.Context, data []byte, ext, contentType string) (string, error) {
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", errors.New("image is empty or too large")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	object := "pic/" + id.String() + ext
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, b.endpoint+"/"+object, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	b.sign(req, data, contentType, time.Now())
	client := http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("could not upload the image to the configured bucket")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("image upload failed (HTTP %d)", resp.StatusCode)
	}
	return b.publicURL.JoinPath(object).String(), nil
}

package r2

import (
	"crypto/sha256"
	"encoding/hex"
	"iter"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/termermc/go-micro-s3/client"
	"github.com/termermc/go-micro-s3/client/api"
)

// ErrChecksumMismatch reports that a download did not match its expected checksum or size.
var ErrChecksumMismatch = errors.New("remote object checksum verification failed")

// ErrObjectMetadata reports absent or unexpected object integrity metadata.
var ErrObjectMetadata = errors.New("remote object integrity metadata is invalid")

// ErrObjectChanged reports that the object changed after its metadata was read.
var ErrObjectChanged = errors.New("remote object changed during verification")

// ObjectVersion identifies the bytes associated with an object's checksum.
type ObjectVersion struct {
	// Checksum is the SHA-256 digest recorded in object metadata.
	Checksum string
	// ETag is the object store's validator for conditional reads.
	ETag string
	// Size is the object's size in bytes.
	Size int64
}

// NewStore creates a store using the supplied HTTP client for signed requests.
func NewStore(settings *BucketSettings, httpClient *http.Client) (*Store, error) {
	transport := httpClient.Transport
	httpClient.Transport = http.ClosingRoundTripper(func(req *http.Request) (*http.Response, error, bool) {
		// The client adds the conditional header to every multipart operation.
		// R2 documents it on initiation and completion, and SigV4 leaves it unsigned.
		if req.Method != http.MethodPost && req.URL.Query().Has("uploadId") {
			req = req.Clone(req.Context())
			req.Header.Del("If-None-Match")
		}

		res, err := transport.RoundTrip(req)
		return res, err, false
	})

	httpClient.CheckRedirect = http.IgnoreRedirect
	connection, err := client.New(client.Config{
		Endpoint:        settings.Endpoint.String(),
		Region:          settings.Region,
		AccessKeyId:     settings.AccessKeyID,
		SecretAccessKey: settings.SecretAccessKey,
		HttpClient:      httpClient,
	})
	if err != nil {
		return nil, err
	}

	return &Store{client: connection, bucket: settings.Bucket}, nil
}

// Store transfers and verifies objects in the configured R2 bucket.
type Store struct {
	client *client.Client
	bucket string
}

// Keys yields the object keys under prefix.
func (s *Store) Keys(ctx context.Context, prefix string) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		for entry, err := range s.client.List(ctx, s.bucket, &client.ListOptions{Prefix: prefix}) {
			if err != nil {
				yield(strings.Empty, err)
				return
			}
			if err := ctx.Err(); err != nil {
				yield(strings.Empty, err)
				return
			}
			if !yield(entry.Key, nil) {
				return
			}
		}
	}
}

// Create streams an object and its checksum with a condition that the key is absent.
func (s *Store) Create(ctx context.Context, key, checksum string, file io.Reader, size int64) error {
	_, err := s.client.Upload(ctx, s.bucket, key, file, size, &client.UploadOptions{
		Metadata:     api.ObjectCustomMetadata{"sha256": checksum},
		ExtraHeaders: http.Header{"If-None-Match": {"*"}},
	})
	return err
}

// Stat reads the object's version without downloading its bytes.
// It returns a zero version when the object is absent.
func (s *Store) Stat(ctx context.Context, key string) (ObjectVersion, error) {
	meta, err := s.client.Stat(ctx, s.bucket, key, nil)
	if api.IsNotFound(err) {
		return ObjectVersion{}, nil
	}
	if err != nil {
		return ObjectVersion{}, err
	}
	checksum := meta.Metadata["sha256"]
	if strings.IsEmpty(checksum) || strings.IsEmpty(meta.ETag) {
		return ObjectVersion{}, errors.Prefix("remote object is missing checksum metadata or ETag", ErrObjectMetadata)
	}
	return ObjectVersion{Checksum: checksum, ETag: meta.ETag, Size: meta.Size}, nil
}

// Verify checks the expected SHA-256 against the metadata and downloaded bytes.
// It returns a zero version when the object is absent.
func (s *Store) Verify(ctx context.Context, key, checksum string) (ObjectVersion, error) {
	version, err := s.Stat(ctx, key)
	if err != nil || strings.IsEmpty(version.Checksum) {
		return ObjectVersion{}, err
	}
	if version.Checksum != checksum {
		return ObjectVersion{}, errors.Prefix("object checksum differs from expected: "+key, ErrObjectMetadata)
	}
	return s.transfer(ctx, key, version, io.Discard)
}

// Download streams a verified object version into dst. Discard dst on error.
func (s *Store) Download(ctx context.Context, key string, version ObjectVersion, dst io.Writer) error {
	downloaded, err := s.transfer(ctx, key, version, dst)
	if err == nil && strings.IsEmpty(downloaded.Checksum) {
		return ErrObjectChanged
	}
	return err
}

func (s *Store) transfer(ctx context.Context, key string, version ObjectVersion, dst io.Writer) (ObjectVersion, error) {
	object, err := s.client.Api().GetObject(ctx, &api.GetObjectInput{
		Bucket:       s.bucket,
		Key:          key,
		ExtraHeaders: http.Header{"If-Match": {version.ETag}},
	})
	if err != nil {
		response, ok := errors.AsType[*api.Error](err)
		if ok {
			switch {
			case response.Code == "NoSuchKey":
				return ObjectVersion{}, nil
			case response.StatusCode == http.StatusPreconditionFailed:
				return ObjectVersion{}, ErrObjectChanged
			}
		}
		return ObjectVersion{}, err
	}
	defer object.Body.Close()
	if object.ETag != version.ETag {
		return ObjectVersion{}, ErrObjectChanged
	}

	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(dst, hash), object.Body)
	if err != nil {
		return ObjectVersion{}, err
	}
	if size != version.Size || hex.EncodeToString(hash.Sum(nil)) != version.Checksum {
		return ObjectVersion{}, ErrChecksumMismatch
	}
	return version, nil
}

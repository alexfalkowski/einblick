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
	connection, err := newClient(settings, httpClient)
	if err != nil {
		return nil, err
	}

	return &Store{client: connection, bucket: settings.Bucket}, nil
}

func newClient(settings *BucketSettings, httpClient *http.Client) (*client.Client, error) {
	httpClient.CheckRedirect = http.IgnoreRedirect
	return client.New(client.Config{
		Endpoint:        settings.Endpoint.String(),
		Region:          settings.Region,
		AccessKeyId:     settings.AccessKeyID,
		SecretAccessKey: settings.SecretAccessKey,
		HttpClient:      httpClient,
	})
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
	meta, err := s.stat(ctx, key)
	if err != nil || meta == nil {
		return ObjectVersion{}, err
	}
	return ObjectVersion{Checksum: meta.Metadata["sha256"], ETag: meta.ETag}, nil
}

// Verify checks the expected SHA-256 against the metadata and downloaded bytes.
// It returns a zero version when the object is absent.
func (s *Store) Verify(ctx context.Context, key, checksum string) (ObjectVersion, error) {
	meta, err := s.stat(ctx, key)
	if err != nil || meta == nil {
		return ObjectVersion{}, err
	}
	if meta.Metadata["sha256"] != checksum {
		return ObjectVersion{}, errors.Prefix("object checksum differs from expected: "+key, ErrObjectMetadata)
	}
	return s.verifyChecksum(ctx, key, meta)
}

func (s *Store) stat(ctx context.Context, key string) (*client.ObjectInfo, error) {
	meta, err := s.client.Stat(ctx, s.bucket, key, nil)
	if api.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.IsEmpty(meta.Metadata["sha256"]) || strings.IsEmpty(meta.ETag) {
		return nil, errors.Prefix("remote object is missing checksum metadata or ETag", ErrObjectMetadata)
	}
	return &meta, nil
}

func (s *Store) verifyChecksum(ctx context.Context, key string, meta *client.ObjectInfo) (ObjectVersion, error) {
	object, err := s.client.Api().GetObject(ctx, &api.GetObjectInput{
		Bucket:       s.bucket,
		Key:          key,
		ExtraHeaders: http.Header{"If-Match": {meta.ETag}},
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

	hash := sha256.New()
	size, err := io.Copy(hash, object.Body)
	if err != nil {
		return ObjectVersion{}, err
	}
	checksum := meta.Metadata["sha256"]
	if size != meta.Size || hex.EncodeToString(hash.Sum(nil)) != checksum {
		return ObjectVersion{}, ErrChecksumMismatch
	}
	return ObjectVersion{Checksum: checksum, ETag: meta.ETag}, nil
}

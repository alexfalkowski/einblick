package query

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"math"
	"strconv"

	"github.com/alexfalkowski/go-service/v4/encoding/json"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Cursor identifies the last returned row when a numeric ID breaks timestamp ties.
type Cursor = KeysetCursor[int64]

// KeysetCursor records the last returned row so a query can resume after it.
type KeysetCursor[K any] struct {
	// TimestampNS is the decimal timestamp used for the keyset comparison.
	TimestampNS string `json:"before_ns"`
	// QueryHash binds the token to the original normalized request.
	QueryHash string `json:"query_hash"`
	// ID breaks timestamp ties. Its zero value marks the initial position.
	ID K `json:"before_id"`
}

var maxPageTokenLength = cursorTokenLimit()

// NewCursor validates a numeric-ID continuation token against the original filters.
func NewCursor(filters any, token string, initialTime time.Time) (*Cursor, error) {
	if len(token) > maxPageTokenLength {
		return nil, ErrInvalidQuery
	}

	position, err := NewKeysetCursor[int64](filters, token, initialTime)
	if err != nil {
		return nil, err
	}
	if !strings.IsEmpty(token) && position.ID <= 0 {
		return nil, ErrInvalidQuery
	}
	return position, nil
}

// NewKeysetCursor validates a token's timestamp and binds it to the original filters.
// An empty token starts at initialTime. Filters must exclude the token and match
// across requests. The caller validates the decoded ID for its key type.
func NewKeysetCursor[K any](filters any, token string, initialTime time.Time) (*KeysetCursor[K], error) {
	content, err := json.Marshal(filters)
	if err != nil {
		return nil, err
	}

	// Bind normalized filters without repeating large text in every token.
	sum := sha256.Sum256(content)
	fingerprint := hex.EncodeToString(sum[:])

	if !strings.IsEmpty(token) {
		content, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil {
			return nil, ErrInvalidQuery
		}

		var position KeysetCursor[K]
		if err := json.Unmarshal(content, &position); err != nil {
			return nil, ErrInvalidQuery
		}

		_, err = strconv.ParseUint(position.TimestampNS, 10, 64)
		if err != nil || position.QueryHash != fingerprint {
			return nil, ErrInvalidQuery
		}

		return &position, nil
	}

	return &KeysetCursor[K]{QueryHash: fingerprint, TimestampNS: UnixNanoseconds(initialTime).String()}, nil
}

func cursorTokenLimit() int {
	// Bound the token by the largest values that can appear in an emitted cursor.
	longest := Cursor{
		TimestampNS: strconv.FormatUint(math.MaxUint64, 10),
		QueryHash:   hex.EncodeToString(make([]byte, sha256.Size)),
		ID:          math.MaxInt64,
	}

	content, _ := json.Marshal(longest) // The cursor only contains strings and an integer.
	return base64.RawURLEncoding.EncodedLen(len(content))
}

// Token creates the continuation token after the last row at timestamp and id.
func (c KeysetCursor[K]) Token(timestamp time.Time, id K) (string, error) {
	c.TimestampNS, c.ID = UnixNanoseconds(timestamp).String(), id

	content, err := json.Marshal(c)
	if err != nil {
		return strings.Empty, err
	}

	return base64.RawURLEncoding.EncodeToString(content), nil
}

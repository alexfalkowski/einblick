package request

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// Status holds the outcome attributes reported for a request or operation stream.
type Status struct {
	// RPCCode is the canonical gRPC response status when reported.
	RPCCode string
	// RedisStatus is the client outcome, including ordinary missing keys.
	RedisStatus string
	// ErrorType identifies a reported operation or transport failure.
	ErrorType string
	// HTTPCode is the HTTP response status, or zero when absent.
	HTTPCode int64
	// Overflow indicates that the SDK aggregated away the SQL outcome.
	Overflow bool
}

// Outcome classifies one stream using its instrument and recorded status attributes.
func (o Status) Outcome(name string) Outcome {
	switch name {
	case storage.DBClientOperationDurationName:
		return o.sqlStatus()
	case storage.RedisConnectionsUseTimeName:
		return redisResponseStatus(o.RedisStatus)
	case storage.RPCServerCallDurationName, storage.RPCClientCallDurationName:
		return grpcResponseStatus(o.RPCCode)
	case storage.HTTPServerRequestDurationName:
		return httpResponseStatus(o.HTTPCode)
	case storage.HTTPClientRequestDurationName:
		status := httpResponseStatus(o.HTTPCode)
		transportFailure := status == Unknown && !strings.IsEmpty(o.ErrorType)
		if status == ClientError || transportFailure {
			return Failure
		}
		return status
	}
	return Unknown
}

func (o Status) sqlStatus() Outcome {
	if o.Overflow {
		return Unknown
	}
	if !strings.IsEmpty(o.ErrorType) {
		return Failure
	}
	return Success
}

func grpcResponseStatus(code string) Outcome {
	switch {
	case code == "OK":
		return Success
	case !strings.IsEmpty(code):
		return Failure
	default:
		return Unknown
	}
}

func redisResponseStatus(status string) Outcome {
	switch status {
	case "ok", "nil":
		return Success
	case "error":
		return Failure
	default:
		return Unknown
	}
}

func httpResponseStatus(code int64) Outcome {
	const lastServerError = 599
	switch {
	case code >= http.StatusContinue && code < http.StatusBadRequest:
		return Success
	case code >= http.StatusBadRequest && code < http.StatusInternalServerError:
		return ClientError
	case code >= http.StatusInternalServerError && code <= lastServerError:
		return Failure
	default:
		return Unknown
	}
}

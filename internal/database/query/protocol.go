package query

import "github.com/alexfalkowski/go-service/v3/strings"

// IsProtocolValid reports whether a search selects HTTP, gRPC, or all protocols.
func IsProtocolValid(protocol string) bool {
	return strings.IsEmpty(protocol) || protocol == "http" || protocol == "grpc"
}

package sql

import (
	"fmt"
	"syscall"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/duckdb/duckdb-go/v2"
)

var duckDBErrors = map[duckdb.ErrorType]string{
	duckdb.ErrorTypeConnection:    "connection error",
	duckdb.ErrorTypeConstraint:    "constraint violation",
	duckdb.ErrorTypeConversion:    "conversion error",
	duckdb.ErrorTypeFatal:         "fatal error",
	duckdb.ErrorTypeInternal:      "internal error",
	duckdb.ErrorTypeInterrupt:     "interrupted",
	duckdb.ErrorTypeInvalidInput:  "invalid input",
	duckdb.ErrorTypeIO:            "I/O error",
	duckdb.ErrorTypeOutOfMemory:   "out of memory",
	duckdb.ErrorTypePermission:    "permission error",
	duckdb.ErrorTypeSerialization: "serialization error",
	duckdb.ErrorTypeTransaction:   "transaction error",
}

// SafeError describes a storage failure for diagnostic logs. DuckDB can include
// bound telemetry values in the driver message.
func SafeError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	}

	driverError, ok := errors.AsType[*duckdb.Error](err)
	if !ok {
		return fmt.Errorf("storage error (%T)", err)
	}
	name, ok := duckDBErrors[driverError.Type]
	if !ok {
		return fmt.Errorf("DuckDB error (type %d)", driverError.Type)
	}
	if cause := fileError(driverError); cause != nil {
		return fmt.Errorf("DuckDB %s: %w", name, cause)
	}
	return errors.New("DuckDB " + name)
}

func fileError(err *duckdb.Error) error {
	message := strings.ToLower(strings.TrimSpace(err.Msg))
	// COMMIT can return a transaction error with the underlying filesystem message.
	const commitFailure = "transactioncontext error: failed to commit: "
	if err.Type != duckdb.ErrorTypeIO && (err.Type != duckdb.ErrorTypeTransaction || !strings.HasPrefix(message, commitFailure)) {
		return nil
	}
	for _, cause := range []error{syscall.EACCES, syscall.ENOSPC, syscall.EROFS, syscall.EPERM} {
		if strings.HasSuffix(message, ": "+cause.Error()) {
			return cause
		}
	}
	return nil
}

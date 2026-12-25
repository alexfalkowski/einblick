package config

import (
	"reflect"

	"github.com/alexfalkowski/go-service/v4/config"
	"github.com/alexfalkowski/go-service/v4/config/validate"
)

func newQueryTokenValidation() validate.ValidationResult {
	return validate.ValidationResult{
		Validation: validate.Validation{
			Tag:  "opaque_query_tokens",
			Func: validateQueryTokens,
		},
	}
}

func validateQueryTokens(field validate.FieldLevel) bool {
	cfg, ok := reflect.TypeAssert[config.Config](field.Field())
	if !ok || !cfg.Transport.IsEnabled() {
		return false
	}

	http := cfg.Transport.HTTP
	if !http.IsEnabled() {
		return true
	}

	return http.Token.IsEnabled() && http.Token.Opaque.IsEnabled()
}

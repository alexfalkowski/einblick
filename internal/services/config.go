// Package services defines the services offered in the browser.
package services

import (
	"fmt"

	"github.com/alexfalkowski/go-service/v3/strings"
)

// Config lists the services available in Metrics, Logs and Traces.
type Config []*Service

// Service selects telemetry by its OpenTelemetry service.name.
type Service struct {
	// ResourceAttributes narrows Metrics to resources matching these exact values.
	ResourceAttributes map[string]string `yaml:"resource_attributes" json:"resource_attributes" toml:"resource_attributes"`

	// ID is the exact service.name used in queries and links.
	ID string `yaml:"id" json:"id" toml:"id" validate:"required"`

	// DisplayName optionally replaces ID as the label in the Metrics dropdown.
	DisplayName string `yaml:"display_name,omitempty" json:"display_name,omitempty" toml:"display_name,omitempty"`

	// Transports selects the HTTP and gRPC server panels. Use an empty list for a worker.
	Transports []string `yaml:"transports" json:"transports" toml:"transports" validate:"required,unique,dive,oneof=http grpc"`
}

// IDs returns the exact service names in the same order as the entries.
func (c Config) IDs() []string {
	ids := make([]string, len(c))
	for i, service := range c {
		ids[i] = service.ID
	}
	return ids
}

// Service returns the entry with the given ID, or nil when it is unconfigured.
func (c Config) Service(id string) *Service {
	for _, service := range c {
		if service.ID == id {
			return service
		}
	}
	return nil
}

func validateConfig(cfg Config) error {
	for i, service := range cfg {
		if strings.IsEmpty(strings.TrimSpace(service.ID)) {
			return fmt.Errorf("services[%d]: id must contain a service.name", i)
		}
		for key := range service.ResourceAttributes {
			if strings.IsEmpty(strings.TrimSpace(key)) {
				return fmt.Errorf("service %q has an empty resource attribute name", service.ID)
			}
		}
		name, ok := service.ResourceAttributes["service.name"]
		if ok && name != service.ID {
			return fmt.Errorf("service %q conflicts with resource_attributes service.name %q", service.ID, name)
		}
	}
	return nil
}

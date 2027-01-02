# frozen_string_literal: true

require 'base64'
require 'digest/sha2'
require 'fileutils'
require 'json'
require 'net/http'
require 'openssl'
require 'open3'
require 'securerandom'
require 'shellwords'
require 'tempfile'
require 'yaml'
require 'uri'
require 'time'

require 'nokogiri'
require 'opentelemetry/proto/collector/logs/v1/logs_service_pb'
require 'opentelemetry/proto/collector/metrics/v1/metrics_service_pb'
require 'opentelemetry/proto/collector/trace/v1/trace_service_pb'
require 'einblick/v1/service_services_pb'

module Einblick
  # The development registry uses a deterministic, all-zero test secret.
  QUERY_AUTH = Nonnative::Header.auth_bearer("einblick_test_#{'A' * 43}").freeze

  # Calls the versioned query methods with protobuf JSON.
  class QueryClient < Nonnative::HTTPClient
    def query(method, filters, headers = QUERY_AUTH)
      Startup.ensure_running
      post("einblick.v1.Service/#{method}", JSON.generate(filters),
           headers: headers.merge(accept: 'application/pbjson', content_type: 'application/pbjson'),
           read_timeout: 10, open_timeout: 10)
    end
  end

  class << self
    def config
      @config ||= Nonnative::ConfigurationFile.load(Startup.config_path)
    end

    def load_duckdb_dependencies
      require 'duckdb'
      require 'zstd-ruby'
    end

    def health_http
      Startup.ensure_running
      Nonnative.observability
    end

    def health_grpc
      Startup.ensure_running
      @health_grpc ||= Nonnative.grpc_health(host: 'localhost', port: 12_000, service: 'einblick')
    end

    def query_grpc
      Startup.ensure_running
      V1::Service::Stub.new('localhost:12000', :this_channel_is_insecure, channel_args: user_agent)
    end

    def user_agent
      @user_agent ||= Nonnative::Header.grpc_user_agent('Einblick-ruby-client/1.0 gRPC/1.0')
    end
  end
end

require 'einblick/otlp'
require 'einblick/otlp/world'
require 'einblick/metrics/world'
require 'einblick/metrics/queries'
require 'einblick/metrics/query_cases'
require 'einblick/metrics/calculations'
require 'einblick/metrics/requests'
require 'einblick/metrics/exports'
require 'einblick/metrics/pools'
require 'einblick/metrics/replays'
require 'einblick/metrics/filesystems'
require 'einblick/metrics/restore'
require 'einblick/traces/world'
require 'einblick/traces/replays'
require 'einblick/traces/restore'
require 'einblick/traces/queries'
require 'einblick/traces/lookup'
require 'einblick/traces/shared_sources'
require 'einblick/traces/health'
require 'einblick/startup/world'
require 'einblick/events/world'
require 'einblick/events/storage'
require 'einblick/storage/duckdb'
require 'einblick/logs/world'
require 'einblick/logs/exports'
require 'einblick/logs/diagnostics'
require 'einblick/logs/http'
require 'einblick/logs/grpc'
require 'einblick/logs/queries'
require 'einblick/logs/query_times'
require 'einblick/logs/query_recovery'
require 'einblick/logs/query_load'
require 'einblick/migrate/world'
require 'einblick/backup/floci'
require 'einblick/backup/floci_faults'
require 'einblick/backup/world'
require 'einblick/backup/diagnostics'
require 'einblick/backup/recovery'
require 'einblick/backup/multipart'
require 'einblick/backup/scheduling'
require 'einblick/backup/committed_upload'
require 'einblick/backup/verification'
require 'einblick/backup/staged_identity'
require 'einblick/backup/workspace'
require 'einblick/backup/restore'
require 'einblick/backup/compression'
require 'einblick/backup/restore_failures'
require 'einblick/backup/retention'
require 'einblick/backup/deployment_events'
require 'einblick/site/http'
require 'einblick/site/world'
require 'einblick/site/session'
require 'einblick/site/fixtures'
require 'einblick/site/refresh'
require 'einblick/site/services'
require 'einblick/site/pickers'
require 'einblick/site/events'
require 'einblick/site/metric_deployments'
require 'einblick/site/metrics'
require 'einblick/site/traces'
require 'einblick/site/investigation'
require 'einblick/site/timeouts'

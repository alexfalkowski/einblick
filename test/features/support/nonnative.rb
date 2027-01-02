# frozen_string_literal: true

Nonnative.configure do |config|
  config.load_file(ENV.fetch('EINBLICK_TEST_PROFILE', 'nonnative.yml'))
  Einblick::Startup.configure(config.process_by_name('server'))
end

InstallPlugin do |configuration|
  configuration.on_event :test_run_started do |event|
    Einblick.load_duckdb_dependencies if event.test_cases.any? { |scenario| scenario.match_tags?('@duckdb') }
    Einblick::Startup.configure_run(Einblick::Site.catalog_services(event.test_cases))
    require 'nonnative/startup'
  end
end

Before(Einblick::Site::CATALOG_SERVICES.keys.join(' or ')) do |scenario|
  @catalog_service = scenario.id
end

Around('@self_telemetry') do |_scenario, run|
  with_server_config(Einblick::Startup.config_path) { run.call }
end

Around('@prometheus_metrics') do |_scenario, run|
  with_prometheus_metrics { run.call }
end

After('@native_query_work') do
  restore_native_query_work
end

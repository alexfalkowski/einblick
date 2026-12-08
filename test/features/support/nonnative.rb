# frozen_string_literal: true

Nonnative.configure do |config|
  config.load_file('nonnative.yml')
end

InstallPlugin do |configuration|
  configuration.on_event :test_run_started do |event|
    Einblick::Site.configure_catalog(event.test_cases)
    require 'nonnative/startup'
  end
end

Before(Einblick::Site::CATALOG_SERVICES.keys.join(' or ')) do |scenario|
  @catalog_service = scenario.id
end

Around('@prometheus_metrics') do |_scenario, run|
  with_prometheus_metrics { run.call }
end

After('@native_query_work') do
  restore_native_query_work
end

# frozen_string_literal: true

Nonnative.configure do |config|
  config.load_file('nonnative.yml')
end

require 'nonnative/startup'

Around('@site_catalog_search') do |_scenario, run|
  with_catalog_search { run.call }
end

After('@native_query_work') do
  restore_native_query_work
end

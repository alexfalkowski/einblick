# frozen_string_literal: true

module Einblick
  module Startup
    def self.server_command(path)
      Nonnative.go_argv(['cover'], 'reports', '../einblick', 'server', "-config file:#{path}")
    end

    # Runs the failing startup independently of the suite's healthy server.
    module World
      def with_server_profile(profile, &)
        with_server_config(".config/#{profile}.yaml", &)
      end

      def with_prometheus_metrics(&)
        config = YAML.safe_load_file('.config/server.yaml')
        config.fetch('telemetry')['metrics'] = { 'kind' => 'prometheus' }
        Tempfile.create(['prometheus-metrics-', '.yaml'], 'reports') do |file|
          File.write(file.path, YAML.dump(config))
          with_server_config(file.path, &)
        end
      end

      def with_server_config(path, before_start: nil)
        process = Nonnative.configuration.process_by_name('server')
        original = process.command
        Nonnative.stop
        process.command = -> { Startup.server_command(path) }
        before_start&.call
        yield start_server_and_measure
      ensure
        Nonnative.stop
        process.command = original
        Nonnative.start
      end

      def attempt_database_start(config)
        attempt_server_start(".config/#{config}")
      end

      # Captures the CLI failure, bounding the attempt with the harness timeout.
      def attempt_server_start(path)
        timeout = Nonnative.configuration.process_by_name('server').timeout
        with_starting_server(path) do |output, process|
          @startup_status = Nonnative::Timeout.new(timeout).perform do
            @startup_output = output.read
            process.value
          end
        end
      end

      def with_starting_server(path)
        config = Nonnative.configuration.process_by_name('server')
        environment = config.environment.to_h.transform_keys(&:to_s).transform_values(&:to_s)
        command = Startup.server_command(path)
        Open3.popen2e(environment, *command) do |input, output, process|
          input.close
          yield output, process
        ensure
          Process.kill('INT', process.pid) if process.alive?
        end
      end

      def with_stopped_server
        Nonnative.stop
        yield
      ensure
        Nonnative.start
      end

      private

      def start_server_and_measure
        started = Process.clock_gettime(Process::CLOCK_MONOTONIC)
        Nonnative.start
        Process.clock_gettime(Process::CLOCK_MONOTONIC) - started
      end
    end
  end
end

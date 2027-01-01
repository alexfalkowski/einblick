# frozen_string_literal: true

module Einblick
  module Startup
    class << self
      # The Nonnative profile supplies the executable and base service config.
      attr_reader :config_path

      def configure(server)
        @command = server.command
        args = command_arguments
        @config_index = args.index('-config')
        source = args[@config_index + 1] if @config_index
        raise ArgumentError, 'The Nonnative server command must include -config file:<path>' unless source&.start_with?('file:')

        @config_path = source.delete_prefix('file:')
      end

      def profile_config(profile)
        File.join(File.dirname(config_path), "#{profile}.yaml")
      end

      def server_command(path)
        command_arguments.tap { |args| args[@config_index + 1] = "file:#{path}" }
      end

      private

      def command_arguments
        command = @command.call
        command.is_a?(Array) ? command.dup : Shellwords.split(command)
      end
    end

    # Runs the failing startup independently of the suite's healthy server.
    module World
      def restart_server(mode)
        Process.kill('KILL', Nonnative.pool.process_by_name('server').memory.pid) if mode == 'interrupted'
        Nonnative.stop
        Nonnative.start
      end

      def with_server_profile(profile, &)
        with_server_config(Startup.profile_config(profile), &)
      end

      def with_prometheus_metrics(&)
        config = YAML.safe_load_file(Startup.config_path)
        config.fetch('telemetry')['metrics'] = { 'kind' => 'prometheus' }
        with_config_file(config) { |path| with_server_config(path, &) }
      end

      # Keep derived service settings outside the reports collected by CI.
      def with_config_file(config)
        Tempfile.create(['einblick-', '.yaml']) do |file|
          YAML.dump(config, file)
          file.flush
          yield file.path
        end
      end

      def with_server_config(path, before_start: nil)
        process = Nonnative.configuration.process_by_name('server')
        original = process.command
        with_stopped_server do
          process.command = -> { Startup.server_command(path) }
          before_start&.call
          yield start_server_and_measure
        ensure
          process.command = original
          Nonnative.stop
        end
      end

      def attempt_database_start(config)
        attempt_server_start(".config/#{config}")
      end

      def query_with_revoked_token
        query_with_token_registry('empty_tokens.csv')
      end

      def query_with_unlisted_subject
        query_with_token_registry('guest_tokens.csv')
      end

      def request_query(method, headers)
        @response = QueryClient.new('http://localhost:11000').query(method, {}, headers)
      end

      def start_without_query_token
        config = YAML.safe_load_file(Startup.config_path)
        config.fetch('transport').fetch('http').delete('token')
        with_config_file(config) { |path| attempt_server_start(path) }
      end

      def start_with_query_concurrency(limit)
        config = YAML.safe_load_file(Startup.config_path)
        queries = config.fetch('queries')
        if limit.nil?
          queries.delete('concurrency')
        else
          queries['concurrency'] = limit
        end
        with_config_file(config) { |path| attempt_server_start(path) }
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

      # A normal stop clears the process memory handle. A failed start can clear
      # the whole pool, in which case fixture cleanup must restart the server.
      def with_stopped_server
        pool = Nonnative.pool
        already_stopped = pool && pool.process_by_name('server').memory.nil?
        Nonnative.stop unless already_stopped
        yield
      ensure
        Nonnative.start unless already_stopped
      end

      private

      def query_with_token_registry(filename)
        config = YAML.safe_load_file(Startup.config_path)
        config.dig('transport', 'http', 'token', 'opaque', 'registry')['source'] = "file:fixtures/#{filename}"
        with_config_file(config) do |path|
          with_server_config(path) { request_query('ListMetrics', QUERY_AUTH) }
        end
      end

      def start_server_and_measure
        started = Process.clock_gettime(Process::CLOCK_MONOTONIC)
        Nonnative.start
        Process.clock_gettime(Process::CLOCK_MONOTONIC) - started
      end
    end
  end
end

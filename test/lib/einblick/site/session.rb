# frozen_string_literal: true

module Einblick
  module Site
    # Keeps the session cookie and CSRF proof for requests to the running test server.
    class HTTP
      # Ordinary investigations share a viewer until Nonnative replaces the server.
      def self.viewer
        pid = Nonnative.pool.process_by_name('server').memory.pid
        return @viewer if @viewer_pid == pid

        browser = new('http://localhost:11000')
        status = browser.sign_in.code
        raise "Viewer sign-in returned HTTP #{status}" unless status == 303

        # Fetch the rotated proof without running a Logs query.
        browser.open_session_page('/sign-in')
        @viewer_pid = pid
        @viewer = browser
      end

      def sign_in(name: 'viewer', password: 'test-only', proof: true)
        form = open_session_page('/sign-in')
        @cookie = session_cookie(form)
        response = submit_session('/sign-in', { name:, password: }, proof:)
        @cookie = session_cookie(response) if response.code == 303
        response
      end

      def open_session_page(path)
        page = self.open(path, 'en', max_redirects: 0)
        @proof = Nokogiri::HTML5(page.body).at_css('meta[name="csrf-token"]')['content']
        page
      end

      def sign_out(proof: true)
        submit_session('/sign-out', {}, proof:)
      end

      private

      def submit_session(path, fields, proof:)
        opts = options('en')
        opts[:headers][:content_type] = 'application/x-www-form-urlencoded'
        opts[:headers][:x_csrf_token] = @proof if proof && @proof
        post(path, URI.encode_www_form(fields), opts.merge(max_redirects: 0))
      end

      def session_cookie(response)
        response.headers.fetch(:set_cookie).first.split(';').first
      end
    end

    # Exercises the browser session through the same server and access policy as site queries.
    module World
      def open_sign_in_page(language)
        browser = anonymous_browser
        @sign_in_page = browser.open('/sign-in', language)
        @site_assets = browser.load_site_assets(@sign_in_page)
        @favicon = browser.load_favicon(@sign_in_page)
      end

      def request_anonymous_views
        browser = anonymous_browser
        pages = %w[/logs /metrics /traces /events]
        activity = %w[/logs/activity /traces/activity]
        @anonymous_pages = (['/'] + pages + activity).to_h do |path|
          [path, browser.open(path, 'en', max_redirects: 0)]
        end
        @anonymous_fragments = pages.to_h { |path| [path, browser.submit(path, {}, 'en')] }
        activity.each do |path|
          @anonymous_fragments[path] = browser.open(path, 'en', headers: { hx_request: 'true' }, max_redirects: 0)
        end
      end

      def sign_in_to_logs
        @browser = anonymous_browser
        @sign_in = @browser.sign_in
        @logs_page = @browser.open_session_page(@sign_in.headers.fetch(:location))
      end

      def sign_out_and_reuse_session
        @sign_out = @browser.sign_out
        @after_sign_out = @browser.open('/logs', 'en', max_redirects: 0)
        @after_sign_out_search = @browser.submit('/logs', {}, 'en')
      end

      def attempt_invalid_sign_ins
        @rejections = [{ name: 'unknown' }, { password: 'wrong' }].map do |credentials|
          browser = anonymous_browser
          [browser.sign_in(**credentials), browser.open('/logs', 'en', max_redirects: 0)]
        end
      end

      def submit_without_proof
        @unverified_sign_in = anonymous_browser.sign_in(proof: false)
        sign_in_to_logs
        @unverified_search = @browser.submit('/logs', {}, 'en', proof: false)
        @unverified_sign_out = @browser.sign_out(proof: false)
        @verified_search = @browser.submit('/logs', {}, 'en')
      end

      def open_logs_without_sessions
        config = YAML.safe_load_file(Startup.config_path)
        config.dig('transport', 'http', 'session').delete('store')
        with_config_file(config) do |path|
          with_server_config(path) do
            browser = anonymous_browser
            @logs_page = browser.open('/logs', 'en', max_redirects: 0)
            @sign_in_page = browser.open('/sign-in', 'en')
          end
        end
      end

      def open_logs_without_grant
        config = YAML.safe_load_file(Startup.config_path)
        config.dig('transport', 'http', 'session', 'users')['source'] = 'file:fixtures/unlisted.htpasswd'
        with_config_file(config) do |path|
          with_server_config(path) do
            browser = anonymous_browser
            expect(browser.sign_in(name: 'unlisted').code).to eq(303)
            @logs_page = browser.open('/logs', 'en', max_redirects: 0)
          end
        end
      end

      private

      def anonymous_browser
        HTTP.new('http://localhost:11000')
      end

      def site_client
        HTTP.viewer
      end
    end
  end
end

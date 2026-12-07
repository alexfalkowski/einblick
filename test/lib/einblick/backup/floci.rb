# frozen_string_literal: true

module Einblick
  module Backup
    # Relays signed requests to a disposable Floci bucket for snapshot scenarios.
    class Floci
      BUCKET = '/einblick-backup-feature'

      attr_reader :rejected_key, :completion_method

      # Receives the arrival time of service listings, including after an outage ends.
      attr_writer :listing_observer

      def start
        @server = Nonnative::HTTPServer.new(method(:forward), server_config)
        @server.start
        request('DELETE', BUCKET)
        response = request('PUT', BUCKET)
        raise "Could not create Floci bucket: #{response.code}" unless response.is_a?(Net::HTTPSuccess)

        @bucket_created = true
      end

      def stop
        restore
        @server&.stop
        return unless @bucket_created

        multipart_uploads.each { |key, id| request('DELETE', "#{BUCKET}/#{key}?#{URI.encode_www_form(uploadId: id)}") }
        keys.each { |key| request('DELETE', "#{BUCKET}/#{key}") }
        request('DELETE', BUCKET)
      end

      def keys
        response = request('GET', "#{BUCKET}?list-type=2")
        raise "Could not list Floci bucket: #{response.code}" unless response.is_a?(Net::HTTPSuccess)

        Nokogiri::XML(response.body).xpath('//*[local-name()="Key"]').map(&:text)
      end

      def multipart_uploads
        response = request('GET', "#{BUCKET}?uploads")
        raise "Could not list multipart uploads: #{response.code}" unless response.is_a?(Net::HTTPSuccess)

        Nokogiri::XML(response.body).remove_namespaces!.css('Upload').map do |upload|
          [upload.at_css('Key').text, upload.at_css('UploadId').text]
        end
      end

      def download(key)
        response = request('GET', "#{BUCKET}/#{key}")
        raise "Could not read Floci object: #{response.code}" unless response.is_a?(Net::HTTPSuccess)

        response.body
      end

      def marker_for(key, bytes)
        response = request('HEAD', "#{BUCKET}/#{key}")
        raise "Could not stat Floci object: #{response.code}" unless response.is_a?(Net::HTTPSuccess)

        "#{Digest::SHA256.hexdigest(bytes)}\n#{response.fetch('etag')}"
      end

      def delete(key)
        response = request('DELETE', "#{BUCKET}/#{key}")
        raise "Could not delete Floci object: #{response.code}" unless response.is_a?(Net::HTTPSuccess)
      end

      def seed(key, bytes, checksum: Digest::SHA256.hexdigest(bytes))
        response = request('PUT', "#{BUCKET}/#{key}", bytes, 'x-amz-meta-sha256' => checksum)
        raise "Could not seed Floci object: #{response.code}" unless response.is_a?(Net::HTTPSuccess)
      end

      def seed_marker(key, bytes = download(key))
        seed("#{key}.sha256", marker_for(key, bytes))
      end

      private

      def server_config
        config = Nonnative::ConfigurationServer.new
        config.name = 'backup-floci'
        config.ports = [4567]
        config.log = 'reports/backup-floci.log'
        config
      end

      def request(method, path, body = nil, headers = {})
        http = Net::HTTP.new('127.0.0.1', Integer(ENV.fetch('EINBLICK_FLOCI_PORT', '4566')), nil)
        http.open_timeout = http.read_timeout = 2
        http.send_request(method, path, body, { 'Accept-Encoding' => 'identity' }.merge(headers))
      end

      def forward(env)
        return [503, {}, []] if @unavailable

        incoming = Rack::Request.new(env)
        rejection = request_fault(incoming, Time.now)
        return rejection if rejection

        apply_download_fault(incoming)
        body = incoming.body.read if incoming.put? || incoming.post?
        response = request(incoming.request_method, incoming.fullpath, body, forward_headers(env))
        hold_marker_response(incoming, response)
        withheld_acknowledgement(incoming, response) || rack_response(incoming, response)
      end

      def rack_response(incoming, response)
        headers = response.to_hash.slice('content-type', 'content-length', 'last-modified', 'etag', 'x-amz-meta-sha256')
        body = response.body.to_s
        body.setbyte(-1, body.getbyte(-1) ^ 1) if corrupt_download?(incoming, response)
        transfer = paused_download(incoming, body) || [body]
        [response.code.to_i, headers.transform_values(&:first), transfer]
      end

      def paused_download(incoming, body)
        gate = @download
        return unless gate && incoming.get? && incoming.path_info == "#{BUCKET}/#{@held_download_key}"

        split = 1024 * 1024
        Enumerator.new do |chunks|
          chunks << body.byteslice(0, split)
          gate.pop
          chunks << body.byteslice(split..).to_s
        end
      end

      def forward_headers(env)
        names = %w[HOST AUTHORIZATION IF_NONE_MATCH IF_MATCH X_AMZ_CONTENT_SHA256
                   X_AMZ_DATE X_AMZ_META_SHA256 X_AMZ_SECURITY_TOKEN]
        names.to_h { |name| [name.tr('_', '-'), env["HTTP_#{name}"]] }
             .merge('Content-Type' => env['CONTENT_TYPE']).compact
      end
    end
  end
end

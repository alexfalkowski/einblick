# frozen_string_literal: true

module Einblick
  module Backup
    # Controls faults at the disposable object-store boundary.
    class Floci
      def reject_upload
        @reject_upload = true
      end

      def corrupt_verification(suffix: '.duckdb.zstd')
        @corrupt_verification = suffix
      end

      def before_download(key, &action)
        @download_fault = [key, action]
      end

      def reject_request(key, method: 'GET', once: false)
        @rejected_request = [key, method, once]
      end

      def lose_acknowledgement
        @acknowledgement = Queue.new
      end

      def acknowledgement_waiting?
        @acknowledgement&.num_waiting == 1
      end

      def restore
        [@acknowledgement, @listing, @part, @marker, @download].compact.each(&:close)
        @acknowledgement = @listing = @part = @marker = @download = @held_download_key = nil
        @download_fault = @rejected_request = @corrupt_verification = nil
        @reject_upload = @reject_listing = @unavailable = false
      end

      def hold_listing
        @listing = Queue.new
      end

      def listing_waiting?
        @listing&.num_waiting == 1
      end

      def reject_listing
        @reject_listing = true
      end

      def reject_requests
        @unavailable = true
      end

      def hold_parts
        @part = Queue.new
      end

      def part_waiting?
        @part&.num_waiting.to_i.positive?
      end

      def hold_marker
        @marker = Queue.new
      end

      def marker_waiting?
        @marker&.num_waiting == 1
      end

      def hold_download(key)
        @held_download_key = key
        @download = Queue.new
      end

      private

      def corrupt_download?(incoming, response)
        @corrupt_verification && incoming.get? &&
          incoming.path_info.end_with?(@corrupt_verification) && response.is_a?(Net::HTTPSuccess)
      end

      def apply_download_fault(incoming)
        key, action = @download_fault
        return unless key && incoming.get? && incoming.path_info == "#{BUCKET}/#{key}"

        @download_fault = nil
        action.call
      end

      def rejected_transfer(incoming)
        key, method, once = @rejected_request
        if key && incoming.request_method == method && incoming.path_info == "#{BUCKET}/#{key}"
          @rejected_key = key
          @rejected_request = nil if once
          return [503, {}, []]
        end

        return unless @reject_upload && snapshot_commit?(incoming)

        @rejected_key = incoming.path_info.delete_prefix("#{BUCKET}/")
        [503, {}, []]
      end

      def withheld_acknowledgement(incoming, response)
        gate = @acknowledgement
        return unless gate && snapshot_commit?(incoming) && response.is_a?(Net::HTTPSuccess)

        @completion_method = incoming.request_method
        gate.pop
        [502, {}, []]
      end

      def snapshot_commit?(incoming)
        return false unless incoming.path_info.end_with?('.duckdb.zstd')

        incoming.GET.key?('uploadId') ? incoming.post? : incoming.put?
      end

      def request_fault(incoming, requested_at)
        return listing_fault(requested_at) if incoming.get? && incoming.GET['list-type'] == '2'
        return rejected_transfer(incoming) unless @part && incoming.put? && incoming.GET.key?('partNumber')

        @part.pop
        [503, {}, []]
      end

      def listing_fault(requested_at)
        @listing_observer&.call(requested_at)
        @listing&.pop
        [503, {}, []] if @reject_listing
      end

      def hold_marker_response(incoming, response)
        return unless @marker && incoming.put? && incoming.path_info.end_with?('.sha256') && response.is_a?(Net::HTTPSuccess)

        @marker.pop
      end
    end
  end
end

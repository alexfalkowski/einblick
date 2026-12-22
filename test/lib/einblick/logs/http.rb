# frozen_string_literal: true

module Einblick
  module Logs
    # Sends protobuf JSON to the same versioned method as the generated gRPC client.
    class HTTP < QueryClient
      def list(filters)
        query('ListLogs', filters, QUERY_AUTH.merge(user_agent: 'Einblick-ruby-client/1.0 HTTP/1.0'))
      end
    end
  end
end

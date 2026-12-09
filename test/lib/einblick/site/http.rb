# frozen_string_literal: true

module Einblick
  module Site
    # Opens the same full pages and submits the same partial queries as the Logs page.
    class HTTP < Nonnative::HTTPClient
      def open(path, languages, **request_options)
        get(path, options(languages).merge(request_options))
      end

      def open_query(path, languages)
        page = self.open(path, languages)
        return page unless URI(path).path == '/metrics'

        link = Nokogiri::HTML5(page.body).at_css('#results [data-load-charts]')
        link ? self.open(link['href'], languages) : page
      end

      def request_initial_metrics(page, languages)
        link = Nokogiri::HTML5(page.body).at_css('#results [data-load-charts]')['href']
        [submit(link, {}, languages), self.open(link, languages)]
      end

      def load_site_assets(page)
        document = Nokogiri::HTML5(page.body)
        stylesheet = document.at_css('link[href^="/assets/site.css"]')['href']
        script = document.at_css('script[src^="/assets/site.js"]')['src']
        [stylesheet, script].to_h { |url| [url, get(url)] }
      end

      def load_favicon(page)
        icon = Nokogiri::HTML5(page.body).at_css('head link[rel="icon"][type="image/png"]')
        get(icon['href'])
      end

      def submit(path, form, languages)
        opts = options(languages)
        opts[:headers].merge!(content_type: 'application/x-www-form-urlencoded', hx_request: 'true')
        put(path, URI.encode_www_form(form), opts)
      end

      def open_related_logs(page, languages)
        link = Nokogiri::HTML5.fragment(page.body).at_css('.log-timing a.related-logs')
        get(link['href'], options(languages))
      end

      def submit_query_form(page, languages, submitter: nil, layout: 'partial', edits: {})
        document = Nokogiri::HTML5(page.body)
        form = document.at_css('form[hx-target="#results"]')
        yield form if block_given?
        filters = form_filters(document, form).merge(edits)
        button = form_button(document, form, submitter) if submitter
        filters[button['name']] = button['value'] if button&.[]('name')
        return submit_get_form(form, button, filters, languages) if layout == 'full'

        submit(form['hx-put'], filters, languages)
      end

      def open_metric_bucket(page, languages, selector = '.metrics-runtime .metrics-bucket[data-coverage=""]')
        document = Nokogiri::HTML5(page.body)
        control = document.at_css(selector)
        return self.open(control['href'], languages) if control.name == 'a'

        form = document.at_css("form##{control['form']}")
        filters = form_filters(document, form).merge(control['name'] => control['value'])
        submit_get_form(form, control, filters, languages)
      end

      def open_next_page(page, languages)
        link = Nokogiri::HTML5(page.body).at_css('a.next[href]')
        get(link['href'], options(languages))
      end

      def open_log_query(page, languages)
        results = Nokogiri::HTML5(page.body).at_css('#results')
        get(results['data-query-url'], options(languages))
      end

      def open_log_activity(page, languages)
        results = Nokogiri::HTML5(page.body).at_css('#results')
        get(results['data-activity-url'], options(languages))
      end

      private

      def form_button(document, form, label)
        buttons = form.css('button[type=submit]:not([disabled]):not([form])') +
                  document.css("button[type=submit][name][form='#{form['id']}']:not([disabled])")
        buttons.find { |button| (button['aria-label'] || button.text) == label } ||
          raise("no enabled query submit button labelled #{label.inspect}")
      end

      def submit_get_form(form, button, filters, languages)
        method = button&.[]('formmethod') || form['method'] || 'get'
        raise "expected a GET form, got #{method}" unless method.casecmp?('get')

        url = URI.parse(button&.[]('formaction') || form['action'])
        url.query = URI.encode_www_form(filters)
        self.open(url.to_s, languages)
      end

      def form_filters(document, form)
        inputs = form.css('input[name]:not([type=submit]):not([disabled]):not([form])') +
                 document.css("input[name][form='#{form['id']}']:not([type=submit]):not([disabled])")
        filters = inputs.to_h { |input| [input['name'], input['value'].to_s] }
        form.css('select[name]:not([disabled])').each_with_object(filters) do |select, values|
          option = select.at_css('option[selected]') || select.at_css('option')
          values[select['name']] = option['value']
        end
      end

      def options(languages)
        { headers: { accept: 'text/html', accept_language: languages }, read_timeout: 10, open_timeout: 10 }
      end
    end
  end
end

package com.skillradar.core.trends;

import java.net.URI;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.cache.annotation.Cacheable;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;
import org.springframework.web.client.RestClientResponseException;

/**
 * GET requests to the analytics service. Raw JSON bodies are cached in the
 * {@value #CACHE} cache (Redis), keyed by path and query; errors are never
 * cached. Trend tables change every few hours, so a short TTL is enough.
 * Timeouts: spring.http.clients.* in application.yml.
 */
@Component
public class AnalyticsHttp {

    public static final String CACHE = "trends";

    /** The analytics API answered 404 (unknown skill, company or week). */
    public static class NotFound extends RuntimeException {
        public NotFound(String message) {
            super(message);
        }
    }

    /** The analytics API is unreachable or failed. */
    public static class Unavailable extends RuntimeException {
        public Unavailable(String message, Throwable cause) {
            super(message, cause);
        }
    }

    private final RestClient client;
    private final String baseUrl;

    public AnalyticsHttp(
            RestClient.Builder builder,
            @Value("${skillradar.analytics.url:http://localhost:8001}") String baseUrl) {
        this.client = builder.build();
        this.baseUrl = baseUrl.replaceAll("/+$", "");
    }

    /**
     * @param pathAndQuery an already-encoded path and query, e.g.
     *     {@code /v1/trends/companies?q=AT%26T}; used as-is (no re-encoding)
     */
    @Cacheable(cacheNames = CACHE, key = "#pathAndQuery")
    public String get(String pathAndQuery) {
        try {
            return client.get().uri(URI.create(baseUrl + pathAndQuery)).retrieve().body(String.class);
        } catch (RestClientResponseException e) {
            if (e.getStatusCode().value() == HttpStatus.NOT_FOUND.value()) {
                throw new NotFound(detail(e));
            }
            throw new Unavailable("analytics returned " + e.getStatusCode().value(), e);
        } catch (RestClientException e) {
            throw new Unavailable("analytics unreachable", e);
        }
    }

    /** Uncached POST of a JSON body (per-user computations such as priorities). */
    public String post(String path, Object body) {
        try {
            return client.post()
                    .uri(URI.create(baseUrl + path))
                    .contentType(org.springframework.http.MediaType.APPLICATION_JSON)
                    .body(body)
                    .retrieve()
                    .body(String.class);
        } catch (RestClientResponseException e) {
            if (e.getStatusCode().value() == HttpStatus.NOT_FOUND.value()) {
                throw new NotFound(detail(e));
            }
            throw new Unavailable("analytics returned " + e.getStatusCode().value(), e);
        } catch (RestClientException e) {
            throw new Unavailable("analytics unreachable", e);
        }
    }

    private static String detail(RestClientResponseException e) {
        String body = e.getResponseBodyAsString();
        int i = body.indexOf("\"detail\":\"");
        if (i < 0) {
            return "not found";
        }
        int start = i + 10;
        int end = body.indexOf('"', start);
        return end > start ? body.substring(start, end) : "not found";
    }
}

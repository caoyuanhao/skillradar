package com.skillradar.core.resume;

import java.net.URI;
import java.util.List;
import java.util.Map;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;

import com.fasterxml.jackson.annotation.JsonProperty;

/**
 * Skill detection in free text by the same dictionary engine that processes
 * job postings (skill-extractor's POST /v1/extract), so a résumé and the
 * market are described with one taxonomy.
 */
@Component
public class SkillDetector {

    public record Detected(String id, String name, String category, int mentions, List<String> terms) {}

    public record Result(@JsonProperty("taxonomy_version") String taxonomyVersion, List<Detected> skills) {}

    /** The extractor service is unreachable or failed. */
    public static class Unavailable extends RuntimeException {
        public Unavailable(Throwable cause) {
            super("skill detection is temporarily unavailable", cause);
        }
    }

    private final RestClient client;
    private final URI endpoint;

    public SkillDetector(
            RestClient.Builder builder,
            @Value("${skillradar.extractor.url:http://localhost:8083}") String baseUrl) {
        this.client = builder.build();
        this.endpoint = URI.create(baseUrl.replaceAll("/+$", "") + "/v1/extract");
    }

    public Result detect(String text) {
        try {
            Result r = client.post()
                    .uri(endpoint)
                    .contentType(MediaType.APPLICATION_JSON)
                    .body(Map.of("text", text))
                    .retrieve()
                    .body(Result.class);
            if (r == null || r.skills() == null) {
                throw new Unavailable(null);
            }
            return r;
        } catch (RestClientException e) {
            throw new Unavailable(e);
        }
    }
}

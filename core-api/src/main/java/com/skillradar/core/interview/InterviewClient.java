package com.skillradar.core.interview;

import java.net.http.HttpClient;
import java.time.Duration;
import java.util.List;

import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.http.MediaType;
import org.springframework.http.client.JdkClientHttpRequestFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;
import org.springframework.web.client.RestClientResponseException;

import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonRawValue;

import tools.jackson.databind.JsonNode;

/**
 * The internal interview service. It keeps nothing: every turn sends the plan,
 * the state and the whole conversation, and gets back the next state and the
 * messages to append.
 */
@Component
@EnableConfigurationProperties(InterviewProperties.class)
public class InterviewClient {

    /**
     * How long a turn may take. The service gives up on the model after 45 s,
     * and nginx on this request after 60 s.
     */
    static final Duration TIMEOUT = Duration.ofSeconds(50);

    /** The same for a report: the service gives up after 160 s. */
    static final Duration SCORING_TIMEOUT = Duration.ofSeconds(170);

    public record Theme(String id, String name) {}

    public record Status(boolean enabled, List<Integer> minutes, List<Theme> themes) {}

    /** One model call: numbers only. */
    public record Call(
            String model, String outcome,
            @JsonProperty("input_tokens") int inputTokens,
            @JsonProperty("cache_read_tokens") int cacheReadTokens,
            @JsonProperty("cache_write_tokens") int cacheWriteTokens,
            @JsonProperty("output_tokens") int outputTokens,
            @JsonProperty("cost_usd") double costUsd,
            @JsonProperty("latency_ms") int latencyMs) {}

    public record Turn(
            JsonNode state, String action, String reason, String say, JsonNode messages, boolean scripted,
            List<Call> calls) {}

    public record Started(JsonNode plan, Turn turn) {}

    /** report: null when the model gave nothing usable; the calls cost money all the same. */
    public record Evaluated(JsonNode report, List<Call> calls) {}

    record EvaluateRequest(
            @JsonRawValue String plan, @JsonRawValue String history, @JsonProperty("budget_usd") double budgetUsd) {}

    record StartRequest(int minutes, String level, List<String> themes, List<String> recent) {}

    record TurnRequest(
            @JsonRawValue String plan, @JsonRawValue String state, @JsonRawValue String history, String answer,
            @JsonProperty("seconds_left") double secondsLeft, @JsonProperty("budget_usd") double budgetUsd) {}

    /** No answer this time; the same request can succeed later. */
    public static class Unavailable extends RuntimeException {
        public Unavailable(Throwable cause) {
            super("the interviewer isn't answering right now; try again in a moment", cause);
        }
    }

    /** The model's API refuses this conversation, and would again. */
    public static class Rejected extends RuntimeException {
        public Rejected(Throwable cause) {
            super("the interviewer can't continue this interview; end it and start a new one", cause);
        }
    }

    private final RestClient client;
    private final RestClient scoring;

    public InterviewClient(RestClient.Builder builder, InterviewProperties props) {
        // HTTP/1.1: the default would ask for an upgrade to HTTP/2, which uvicorn doesn't speak.
        HttpClient http = HttpClient.newBuilder()
                .version(HttpClient.Version.HTTP_1_1)
                .connectTimeout(Duration.ofSeconds(2))
                .build();
        builder.baseUrl(props.url().replaceAll("/+$", ""));
        this.client = builder.clone().requestFactory(factory(http, TIMEOUT)).build();
        this.scoring = builder.clone().requestFactory(factory(http, SCORING_TIMEOUT)).build();
    }

    private static JdkClientHttpRequestFactory factory(HttpClient http, Duration timeout) {
        var factory = new JdkClientHttpRequestFactory(http);
        factory.setReadTimeout(timeout);
        return factory;
    }

    public Status status() {
        return call(() -> client.get().uri("/v1/status").retrieve().body(Status.class));
    }

    public Started start(int minutes, String level, List<String> themes, List<String> recent) {
        return post(client, "/v1/start", new StartRequest(minutes, level, themes, recent), Started.class);
    }

    /** plan, state and history: JSON, as stored. */
    public Turn turn(String plan, String state, String history, String answer, double secondsLeft, double budgetUsd) {
        return post(client, "/v1/turn",
                new TurnRequest(plan, state, history, answer, secondsLeft, budgetUsd), Turn.class);
    }

    /** The report on a finished interview; takes a minute or so. */
    public Evaluated evaluate(String plan, String history, double budgetUsd) {
        return post(scoring, "/v1/evaluate", new EvaluateRequest(plan, history, budgetUsd), Evaluated.class);
    }

    private static <T> T post(RestClient client, String path, Object body, Class<T> type) {
        return call(() -> client.post().uri(path).contentType(MediaType.APPLICATION_JSON).body(body)
                .retrieve().body(type));
    }

    private static <T> T call(java.util.function.Supplier<T> request) {
        T result;
        try {
            result = request.get();
        } catch (RestClientResponseException e) {
            throw switch (e.getStatusCode().value()) {
                case 422 -> new IllegalArgumentException("these interview settings aren't available", e);
                case 502 -> new Rejected(e);
                default -> new Unavailable(e);
            };
        } catch (RestClientException e) {
            throw new Unavailable(e);
        }
        if (result == null) {
            throw new Unavailable(null);
        }
        return result;
    }
}

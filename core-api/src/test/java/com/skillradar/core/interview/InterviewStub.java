package com.skillradar.core.interview;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.Executors;
import java.util.function.UnaryOperator;

import com.sun.net.httpserver.HttpServer;

/**
 * Plays the interview service in tests: records what it is sent and answers
 * with what the test chose. One server for the whole run, so every test class
 * shares the Spring context.
 */
public final class InterviewStub {

    /** body: null for a GET. */
    public record Request(String path, String body) {}

    public record Reply(int status, String body) {}

    static final List<Request> requests = new CopyOnWriteArrayList<>();
    static volatile Reply status;
    /** Given the request body of a turn, the reply. May block. */
    static volatile UnaryOperator<Reply> onTurn;

    /** Given the default report, the reply to a request for one. May block. */
    static volatile UnaryOperator<Reply> onEvaluate;

    private static final HttpServer SERVER = start();

    private InterviewStub() {}

    public static String url() {
        return "http://127.0.0.1:" + SERVER.getAddress().getPort();
    }

    static void reset() {
        requests.clear();
        status = new Reply(200, """
                {"enabled": true, "model": "test", "minutes": [15, 30, 45],
                 "themes": [{"id": "conflict", "name": "Disagreements"}]}""");
        onTurn = r -> r;
        onEvaluate = r -> r;
    }

    static List<String> bodies(String path) {
        return requests.stream().filter(r -> r.path().equals(path)).map(Request::body).toList();
    }

    static final String STARTED = """
            {"plan": {"kind": "behavioral", "system": ["rules", "plan"],
                      "questions": [{"id": "conflict-1"}, {"id": "failure-2"}, {"id": "users-3"}]},
             "turn": {"state": {"phase": "questions", "question": 0, "follow_ups": 0},
                      "action": "next_question", "reason": "Opening.", "say": "Hi. Tell me about a conflict.",
                      "messages": [{"role": "user", "content": "(joined)"}, {"role": "assistant", "content": "Hi."}],
                      "scripted": true, "calls": []}}""";

    /** A turn that costs 3 cents. messages: JSON array. */
    static Reply turn(String phase, int question, String say, String messages) {
        return new Reply(200, """
                {"state": {"phase": "%s", "question": %d, "follow_ups": 1}, "action": "follow_up",
                 "reason": "SECRET note", "say": "%s", "messages": %s, "scripted": false,
                 "calls": [{"model": "test", "outcome": "ok", "input_tokens": 1, "cache_read_tokens": 2,
                            "cache_write_tokens": 3, "output_tokens": 4, "cost_usd": 0.03, "latency_ms": 5}]}"""
                .formatted(phase, question, say, messages));
    }

    /** An evaluation that costs 10 cents. report: JSON. */
    static Reply evaluation(String report, String outcome) {
        return new Reply(200, """
                {"report": %s, "calls": [{"model": "test", "outcome": "%s", "input_tokens": 1, "cache_read_tokens": 0,
                 "cache_write_tokens": 0, "output_tokens": 4, "cost_usd": 0.10, "latency_ms": 5}]}"""
                .formatted(report, outcome));
    }

    private static final Reply REPORT = evaluation("""
            {"version": "test-rubric", "summary": "Clear.", "dimensions": [{"id": "story", "score": 3}]}""", "ok");

    private static final Reply FOLLOW_UP = turn("questions", 0, "What was your part?",
            "[{\"role\": \"user\", \"content\": \"a\"}, {\"role\": \"assistant\", \"content\": \"f\"}]");

    private static HttpServer start() {
        try {
            HttpServer s = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
            s.setExecutor(Executors.newCachedThreadPool(r -> {
                Thread t = new Thread(r, "interview-stub");
                t.setDaemon(true);
                return t;
            }));
            s.createContext("/", exchange -> {
                String path = exchange.getRequestURI().getPath();
                String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
                requests.add(new Request(path, body.isEmpty() ? null : body));
                Reply r = switch (path) {
                    case "/v1/status" -> status;
                    case "/v1/start" -> new Reply(200, STARTED);
                    case "/v1/turn" -> onTurn.apply(FOLLOW_UP);
                    case "/v1/evaluate" -> onEvaluate.apply(REPORT);
                    default -> new Reply(404, "{}");
                };
                byte[] out = r.body().getBytes(StandardCharsets.UTF_8);
                exchange.getResponseHeaders().set("Content-Type", "application/json");
                exchange.sendResponseHeaders(r.status(), out.length);
                exchange.getResponseBody().write(out);
                exchange.close();
            });
            s.start();
            return s;
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }
}

package com.skillradar.core.interview;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.within;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.put;

import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;
import com.skillradar.core.interview.InterviewStub.Reply;
import com.zaxxer.hikari.HikariDataSource;

/** Mock interviews end to end, with a stand-in for the interview service. */
class MockInterviewFlowTest extends IntegrationTest {

    private static final String BASE = "/api/v1/mock-interviews";

    @Autowired
    JdbcClient jdbc;

    @Autowired
    HikariDataSource pool;

    String token;

    @BeforeEach
    void agree() throws Exception {
        InterviewStub.reset();
        token = signUp();
        assertThat(status(consent(token, MockInterviewService.CONSENT_VERSION))).isEqualTo(204);
    }

    @AfterEach
    void clean() { // the monthly limit counts everyone's calls
        jdbc.sql("DELETE FROM interview.model_calls").update();
    }

    private MvcResult call(String tok, MockHttpServletRequestBuilder req) throws Exception {
        return mvc.perform(req.header("Authorization", "Bearer " + tok)).andReturn();
    }

    private MvcResult call(String tok, MockHttpServletRequestBuilder req, String json) throws Exception {
        return call(tok, req.contentType(MediaType.APPLICATION_JSON).content(json));
    }

    private MvcResult consent(String tok, int version) throws Exception {
        return call(tok, put(BASE + "/consent"), "{\"version\": " + version + "}");
    }

    private int start(String tok) throws Exception {
        MvcResult r = call(tok, post(BASE), "{\"minutes\": 30}");
        assertThat(status(r)).as(r.getResponse().getContentAsString()).isEqualTo(201);
        return read(r, "$.id");
    }

    private MvcResult answer(String tok, int id, int turns, String text) throws Exception {
        return call(tok, post(BASE + "/" + id + "/answers"),
                "{\"turns\": " + turns + ", \"text\": \"" + text + "\"}");
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(java.nio.charset.StandardCharsets.UTF_8), path);
    }

    private static int status(MvcResult r) {
        return r.getResponse().getStatus();
    }

    private String availability(String tok) throws Exception {
        return read(call(tok, get(BASE + "/status")), "$.availability");
    }

    private void spend(String tok, double usd) {
        jdbc.sql("""
                        INSERT INTO interview.model_calls (user_id, purpose, model, outcome, input_tokens, cache_read_tokens,
                            cache_write_tokens, output_tokens, cost_usd, latency_ms)
                        VALUES (?, 'interview', 'test', 'ok', 0, 0, 0, 0, ?, 0)""")
                .params(userId(tok), usd).update();
    }

    private static long userId(String token) {
        String payload = new String(java.util.Base64.getUrlDecoder().decode(token.split("\\.")[1]));
        return Long.parseLong(JsonPath.read(payload, "$.sub"));
    }

    @Test
    void anInterviewFromStartToEnd() throws Exception {
        MvcResult r = call(token, post(BASE),
                "{\"minutes\": 30, \"level\": \"new_grad\", \"themes\": [\"conflict\"]}");
        assertThat(status(r)).isEqualTo(201);
        int id = read(r, "$.id");
        assertThat((String) read(r, "$.status")).isEqualTo("active");
        assertThat((Integer) read(r, "$.question")).isEqualTo(1);
        assertThat((Integer) read(r, "$.questions")).isEqualTo(3);
        assertThat((Integer) read(r, "$.remainingSeconds")).isBetween(1790, 1800);
        assertThat((List<?>) read(r, "$.messages")).hasSize(1);
        Map<String, Object> asked = JsonPath.read(InterviewStub.bodies("/v1/start").getFirst(), "$");
        assertThat(asked).containsEntry("minutes", 30).containsEntry("level", "new_grad")
                .containsEntry("themes", List.of("conflict")).containsEntry("recent", List.of());

        r = answer(token, id, 0, "  We argued.  ");
        assertThat(status(r)).isEqualTo(200);
        assertThat((Integer) read(r, "$.turns")).isEqualTo(1);
        assertThat((List<String>) read(r, "$.messages[*].from")).containsExactly("interviewer", "candidate", "interviewer");
        assertThat((String) read(r, "$.messages[1].text")).isEqualTo("We argued.");
        assertThat((String) read(r, "$.messages[2].text")).isEqualTo("What was your part?");

        InterviewStub.onTurn = x -> InterviewStub.turn("candidate_questions", 2, "Any questions?", "[]");
        r = answer(token, id, 1, "I listened.");
        assertThat((String) read(r, "$.phase")).isEqualTo("candidate_questions");
        assertThat((Integer) read(r, "$.question")).isEqualTo(3);
        assertThat((String) read(call(token, get(BASE + "/active")), "$.status")).isEqualTo("active");

        InterviewStub.onTurn = x -> InterviewStub.turn("ended", 2, "Goodbye.", "[]");
        r = answer(token, id, 2, "No.");
        assertThat((String) read(r, "$.status")).isEqualTo("finished");
        assertThat((String) read(r, "$.finishedAt")).isNotNull();
        assertThat(status(call(token, get(BASE + "/active")))).isEqualTo(204);
        assertThat(status(answer(token, id, 3, "Wait"))).isEqualTo(409);
        assertThat((List<Integer>) read(call(token, get(BASE)), "$[*].turns")).containsExactly(3);

        // The interviewer's notes stay out of what the candidate sees.
        assertThat(call(token, get(BASE + "/" + id)).getResponse().getContentAsString()).doesNotContain("SECRET");
        // The next interview avoids these questions.
        start(token);
        assertThat((List<String>) JsonPath.read(InterviewStub.bodies("/v1/start").getLast(), "$.recent"))
                .containsExactlyInAnyOrder("conflict-1", "failure-2", "users-3");
    }

    @Test
    void theConversationGoesBackExactlyAsItCame() throws Exception {
        int id = start(token);
        // Odd spacing and key order, escapes, an empty thinking text: as a model reply might have them.
        String odd = "{\"role\":\"assistant\",\"content\":[{\"type\":\"thinking\",\"thinking\":\"\",\"signature\":\"a/b+c==\"},"
                + "{\"text\":\"{\\\"say\\\": \\\"né \\u4f60 \\n\\\"}\",\"type\":\"text\",\"citations\":null}]}";
        InterviewStub.onTurn = x -> InterviewStub.turn("questions", 0, "And?", "[" + odd + "]");
        answer(token, id, 0, "one");
        InterviewStub.onTurn = x -> InterviewStub.turn("questions", 1, "And?", "[{\"role\":\"user\",\"content\":\"2\"}]");
        answer(token, id, 1, "two");
        answer(token, id, 2, "three");

        List<String> sent = InterviewStub.bodies("/v1/turn");
        var json = new tools.jackson.databind.json.JsonMapper();
        var last = json.readTree(sent.getLast());
        assertThat(last.path("answer").asString()).isEqualTo("three");
        assertThat(last.path("plan")).isEqualTo(json.readTree(InterviewStub.STARTED).path("plan"));
        assertThat(last.path("state").path("follow_ups").asInt()).isEqualTo(1);
        // Opening, then what each turn added, in order; nothing reordered or lost.
        assertThat(last.path("history")).hasSize(4);
        assertThat(last.path("history").get(0).path("content").asString()).isEqualTo("(joined)");
        assertThat(last.path("history").get(2)).isEqualTo(json.readTree(odd));
        assertThat(last.path("history").get(2).toString()).startsWith("{\"role\":\"assistant\",\"content\":[{\"type\"");
        assertThat(last.path("history").get(3).path("content").asString()).isEqualTo("2");
        assertThat(json.readTree(sent.get(1)).path("history")).hasSize(3);
    }

    @Test
    void anAnswerIsTakenOnceAndHoldsNoConnection() throws Exception {
        int id = start(token);
        CountDownLatch thinking = new CountDownLatch(1);
        CountDownLatch go = new CountDownLatch(1);
        InterviewStub.onTurn = r -> {
            thinking.countDown();
            await(go);
            return r;
        };
        CompletableFuture<MvcResult> first = inBackground(() -> answer(token, id, 0, "first"));
        assertThat(thinking.await(10, TimeUnit.SECONDS)).isTrue();
        try {
            assertThat(pool.getHikariPoolMXBean().getActiveConnections()).isZero();
            MvcResult second = answer(token, id, 0, "second");
            assertThat(status(second)).isEqualTo(409);
            assertThat((String) read(second, "$.detail")).contains("still replying");
            assertThat((Boolean) read(call(token, get(BASE + "/active")), "$.busy")).isTrue();
        } finally {
            go.countDown();
        }
        assertThat(status(first.get(10, TimeUnit.SECONDS))).isEqualTo(200);
        MvcResult late = answer(token, id, 0, "second");
        assertThat(status(late)).isEqualTo(409);
        assertThat((String) read(late, "$.detail")).contains("already got a reply");
        MvcResult now = call(token, get(BASE + "/active"));
        assertThat((Boolean) read(now, "$.busy")).isFalse();
        assertThat((List<String>) read(now, "$.messages[?(@.from == 'candidate')].text")).containsExactly("first");
    }

    @Test
    void anInterviewCanEndWhileTheInterviewerThinks() throws Exception {
        for (boolean deleted : new boolean[] {false, true}) {
            int id = start(token);
            CountDownLatch thinking = new CountDownLatch(1);
            CountDownLatch go = new CountDownLatch(1);
            InterviewStub.onTurn = r -> {
                thinking.countDown();
                await(go);
                return r;
            };
            CompletableFuture<MvcResult> answer = inBackground(() -> answer(token, id, 0, "too late"));
            assertThat(thinking.await(10, TimeUnit.SECONDS)).isTrue();
            int ended = status(deleted ? call(token, delete(BASE + "/" + id)) : call(token, post(BASE + "/" + id + "/finish")));
            go.countDown();
            assertThat(ended).isEqualTo(deleted ? 204 : 200);
            assertThat(status(answer.get(10, TimeUnit.SECONDS))).isEqualTo(409);
            if (!deleted) {
                assertThat((List<?>) read(call(token, get(BASE + "/" + id)), "$.messages")).hasSize(1);
            }
        }
        // Both calls were made and paid for.
        assertThat(jdbc.sql("SELECT sum(cost_usd)::float8 FROM interview.model_calls WHERE user_id = ?")
                .param(userId(token)).query(Double.class).single()).isEqualTo(0.06, within(1e-9));
        InterviewStub.onTurn = r -> r;
    }

    @Test
    void aFailingInterviewerLeavesTheAnswerToSendAgain() throws Exception {
        int id = start(token);
        InterviewStub.onTurn = r -> new Reply(503, "{\"detail\": \"no answer\"}");
        assertThat(status(answer(token, id, 0, "Hello"))).isEqualTo(503);
        InterviewStub.onTurn = r -> new Reply(502, "{\"detail\": \"request rejected\"}");
        MvcResult rejected = answer(token, id, 0, "Hello");
        assertThat(status(rejected)).isEqualTo(502);
        assertThat((String) read(rejected, "$.detail")).contains("start a new one");
        InterviewStub.onTurn = r -> r;
        MvcResult r = answer(token, id, 0, "Hello");
        assertThat(status(r)).isEqualTo(200);
        assertThat((List<?>) read(r, "$.messages")).hasSize(3);

        for (String bad : new String[] {"", "   ", "x".repeat(MockInterviewService.MAX_ANSWER + 1)}) {
            assertThat(status(answer(token, id, 1, bad))).isEqualTo(400);
        }
    }

    @Test
    void consentComesFirstAndCanBeTakenBack() throws Exception {
        String fresh = signUp();
        MvcResult s = call(fresh, get(BASE + "/status"));
        assertThat((Boolean) read(s, "$.consented")).isFalse();
        assertThat((String) read(s, "$.availability")).isEqualTo("ready");
        assertThat((List<Integer>) read(s, "$.minutes")).containsExactly(15, 30, 45);
        assertThat((String) read(s, "$.themes[0].name")).isEqualTo("Disagreements");
        assertThat(status(call(fresh, post(BASE), "{}"))).isEqualTo(403);
        assertThat(status(consent(fresh, MockInterviewService.CONSENT_VERSION + 1))).isEqualTo(409);
        assertThat(status(consent(fresh, MockInterviewService.CONSENT_VERSION))).isEqualTo(204);
        assertThat(InterviewStub.bodies("/v1/start")).isEmpty();
        int id = start(fresh);

        assertThat(status(call(fresh, delete(BASE + "/consent")))).isEqualTo(204);
        assertThat((String) read(call(fresh, get(BASE + "/" + id)), "$.status")).isEqualTo("finished");
        assertThat(status(answer(fresh, id, 0, "Hello"))).isEqualTo(403);
        assertThat(InterviewStub.bodies("/v1/turn")).isEmpty();
        assertThat(mvc.perform(get(BASE + "/status")).andReturn().getResponse().getStatus()).isEqualTo(401);
    }

    @Test
    void spendingIsLimited() throws Exception {
        int id = start(token);
        answer(token, id, 0, "a");
        answer(token, id, 1, "b");
        List<Double> budgets = InterviewStub.bodies("/v1/turn").stream()
                .map(b -> JsonPath.<Number>read(b, "$.budget_usd").doubleValue()).toList();
        // $1.50 an interview, of which 25 cents are kept for scoring; the first turn cost 3 cents.
        assertThat(budgets.get(0)).isEqualTo(1.25, within(1e-6));
        assertThat(budgets.get(1)).isEqualTo(1.22, within(1e-6));

        spend(token, 2.60); // of $3 a day: less left than the interview's own limit
        answer(token, id, 2, "c");
        assertThat(JsonPath.<Number>read(InterviewStub.bodies("/v1/turn").getLast(), "$.budget_usd").doubleValue())
                .isEqualTo(3 - 2.66 - 0.25, within(1e-6));
        call(token, post(BASE + "/" + id + "/finish"));
        assertThat(availability(token)).isEqualTo("daily_limit");
        assertThat(status(call(token, post(BASE), "{}"))).isEqualTo(429);

        // Deleting the interview doesn't give the money back.
        assertThat(status(call(token, delete(BASE + "/" + id)))).isEqualTo(204);
        assertThat(availability(token)).isEqualTo("daily_limit");
        // It does come back after a day.
        jdbc.sql("UPDATE interview.model_calls SET at = now() - interval '25 hours'").update();
        assertThat(availability(token)).isEqualTo("ready");

        String other = signUp();
        assertThat(availability(other)).isEqualTo("ready");
        spend(token, 17);
        assertThat(availability(other)).isEqualTo("monthly_limit"); // the site's $20
    }

    @Test
    void theInterviewServiceCanBeOffOrDown() throws Exception {
        InterviewStub.status = new Reply(200, "{\"enabled\": false, \"model\": null, \"minutes\": [30], \"themes\": []}");
        assertThat(availability(token)).isEqualTo("disabled");
        InterviewStub.status = new Reply(500, "{}");
        assertThat(availability(token)).isEqualTo("unavailable");
    }

    @Test
    void timeRunsOut() throws Exception {
        int id = start(token);
        // Just over: the last answer still counts, and the interviewer hears that time is up.
        jdbc.sql("UPDATE interview.mock_sessions SET started_at = now() - interval '31 minutes', ends_at = now() - interval '1 minute' WHERE id = ?")
                .param(id).update();
        MvcResult r = answer(token, id, 0, "Almost done");
        assertThat(status(r)).isEqualTo(200);
        assertThat((Integer) read(r, "$.remainingSeconds")).isZero();
        assertThat(JsonPath.<Number>read(InterviewStub.bodies("/v1/turn").getLast(), "$.seconds_left").doubleValue())
                .isBetween(-70.0, -59.0);

        // Long over: finished, without anything having run at the deadline.
        jdbc.sql("UPDATE interview.mock_sessions SET ends_at = now() - interval '11 minutes' WHERE id = ?").param(id).update();
        assertThat(status(call(token, get(BASE + "/active")))).isEqualTo(204);
        assertThat((String) read(call(token, get(BASE + "/" + id)), "$.status")).isEqualTo("finished");
        assertThat(status(answer(token, id, 1, "Hello?"))).isEqualTo(409);
        int next = start(token);
        assertThat(next).isNotEqualTo(id);
        assertThat(status(call(token, post(BASE), "{}"))).isEqualTo(409); // one at a time
    }

    @Test
    void interviewsArePrivate() throws Exception {
        int id = start(token);
        String other = signUp();
        consent(other, MockInterviewService.CONSENT_VERSION);
        assertThat(status(call(other, get(BASE + "/" + id)))).isEqualTo(404);
        assertThat(status(answer(other, id, 0, "Hi"))).isEqualTo(404);
        assertThat(status(call(other, post(BASE + "/" + id + "/finish")))).isEqualTo(404);
        assertThat(status(call(other, delete(BASE + "/" + id)))).isEqualTo(404);
        assertThat((List<?>) read(call(other, get(BASE)), "$")).isEmpty();
        assertThat((String) read(call(token, get(BASE + "/active")), "$.status")).isEqualTo("active");
    }

    @Test
    void exportAndAccountDeletion() throws Exception {
        int id = start(token);
        answer(token, id, 0, "My story");
        MvcResult export = call(token, get("/api/v1/me/export"));
        assertThat((String) read(export, "$.mockInterviewTurns[1].answer")).isEqualTo("My story");
        assertThat((Object) read(export, "$.mockInterviewTurns[1].reason")).isNull(); // not during the interview
        call(token, post(BASE + "/" + id + "/finish"));
        export = call(token, get("/api/v1/me/export"));
        assertThat((String) read(export, "$.mockInterviewTurns[1].reason")).isEqualTo("SECRET note");
        assertThat((List<String>) read(export, "$.mockInterviews[0].questions")).hasSize(3);
        assertThat((Integer) read(export, "$.interviewConsent[0].version"))
                .isEqualTo(MockInterviewService.CONSENT_VERSION);
        assertThat((List<?>) read(export, "$.interviewModelCalls")).hasSize(1);

        assertThat(status(call(token, delete("/api/v1/me"), "{\"password\": \"correct horse battery\"}"))).isEqualTo(204);
        assertThat(jdbc.sql("SELECT count(*) FROM interview.mock_sessions WHERE id = ?").param(id)
                .query(Integer.class).single()).isZero();
        assertThat(jdbc.sql("SELECT count(*) FROM interview.mock_turns WHERE session_id = ?").param(id)
                .query(Integer.class).single()).isZero();
        assertThat(jdbc.sql("SELECT count(*) FROM interview.model_calls WHERE user_id IS NULL AND session_id IS NULL")
                .query(Integer.class).single()).isEqualTo(1);
    }

    private MvcResult evaluate(String tok, int id) throws Exception {
        return call(tok, post(BASE + "/" + id + "/evaluation"));
    }

    private MvcResult evaluation(String tok, int id) throws Exception {
        return call(tok, get(BASE + "/" + id + "/evaluation"));
    }

    /** Waits until scoring is over, one way or the other. */
    private MvcResult scored(int id) throws Exception {
        for (int i = 0; i < 100; i++) {
            MvcResult r = evaluation(token, id);
            if (!"running".equals(read(r, "$.status"))) {
                return r;
            }
            Thread.sleep(50);
        }
        throw new AssertionError("still running");
    }

    private int finished() throws Exception {
        int id = start(token);
        answer(token, id, 0, "My story");
        call(token, post(BASE + "/" + id + "/finish"));
        return id;
    }

    @Test
    void aFinishedInterviewIsScoredOnce() throws Exception {
        int id = start(token);
        assertThat((String) read(evaluation(token, id), "$.status")).isEqualTo("none");
        answer(token, id, 0, "My story");
        assertThat(status(evaluate(token, id))).isEqualTo(409); // not finished
        call(token, post(BASE + "/" + id + "/finish"));

        CountDownLatch scoring = new CountDownLatch(1);
        CountDownLatch go = new CountDownLatch(1);
        InterviewStub.onEvaluate = r -> {
            scoring.countDown();
            await(go);
            return r;
        };
        MvcResult r = evaluate(token, id);
        assertThat(status(r)).isEqualTo(202);
        assertThat((String) read(r, "$.status")).isEqualTo("running");
        assertThat(scoring.await(10, TimeUnit.SECONDS)).isTrue();
        assertThat(pool.getHikariPoolMXBean().getActiveConnections()).isZero();
        assertThat((String) read(evaluate(token, id), "$.status")).isEqualTo("running"); // pressed twice
        go.countDown();

        r = scored(id);
        assertThat((String) read(r, "$.status")).isEqualTo("done");
        assertThat((Integer) read(r, "$.report.dimensions[0].score")).isEqualTo(3);
        assertThat((String) read(evaluate(token, id), "$.report.summary")).isEqualTo("Clear.");
        assertThat(InterviewStub.bodies("/v1/evaluate")).hasSize(1);
        String sent = InterviewStub.bodies("/v1/evaluate").getFirst();
        assertThat((List<?>) JsonPath.read(sent, "$.history")).hasSize(4);
        assertThat((List<?>) JsonPath.read(sent, "$.plan.questions")).hasSize(3);
        // The reserve is there to be spent now.
        assertThat(JsonPath.<Number>read(sent, "$.budget_usd").doubleValue()).isEqualTo(1.47, within(1e-6));
        assertThat((List<Boolean>) read(call(token, get(BASE)), "$[*].scored")).containsExactly(true);

        MvcResult export = call(token, get("/api/v1/me/export"));
        assertThat((String) read(export, "$.mockEvaluations[0].rubric_version")).isEqualTo("test-rubric");
        assertThat((List<String>) read(export, "$.interviewModelCalls[*].purpose")).containsExactly("interview", "scoring");
        String other = signUp();
        assertThat(status(evaluation(other, id))).isEqualTo(404);
        assertThat(status(evaluate(other, id))).isEqualTo(404);
    }

    @Test
    void scoringCanFailAndBeTriedAgain() throws Exception {
        int id = finished();
        InterviewStub.onEvaluate = r -> new Reply(503, "{}");
        evaluate(token, id);
        assertThat((String) read(scored(id), "$.status")).isEqualTo("failed");
        InterviewStub.onEvaluate = r -> InterviewStub.evaluation("null", "refusal"); // paid, but useless
        evaluate(token, id);
        assertThat((String) read(scored(id), "$.status")).isEqualTo("failed");
        assertThat(jdbc.sql("SELECT sum(cost_usd)::float8 FROM interview.model_calls WHERE purpose = 'scoring'")
                .query(Double.class).single()).isEqualTo(0.10, within(1e-9));

        // Left behind by a process that died.
        jdbc.sql("UPDATE interview.mock_evaluations SET status = 'running', finished_at = NULL WHERE session_id = ?")
                .param(id).update();
        assertThat((String) read(evaluate(token, id), "$.status")).isEqualTo("running");
        assertThat(InterviewStub.bodies("/v1/evaluate")).hasSize(2);
        jdbc.sql("UPDATE interview.mock_evaluations SET started_at = now() - interval '5 minutes' WHERE session_id = ?")
                .param(id).update();
        assertThat((String) read(evaluation(token, id), "$.status")).isEqualTo("failed");
        InterviewStub.onEvaluate = r -> r;
        evaluate(token, id);
        assertThat((String) read(scored(id), "$.status")).isEqualTo("done");
    }

    @Test
    void scoringNeedsAnAnswerConsentAndMoney() throws Exception {
        int empty = start(token);
        call(token, post(BASE + "/" + empty + "/finish"));
        MvcResult r = evaluate(token, empty);
        assertThat(status(r)).isEqualTo(409);
        assertThat((String) read(r, "$.detail")).contains("nothing to score");

        int id = finished();
        call(token, delete(BASE + "/consent"));
        assertThat(status(evaluate(token, id))).isEqualTo(403);
        consent(token, MockInterviewService.CONSENT_VERSION);
        spend(token, 2.80); // of $3 a day
        assertThat(status(evaluate(token, id))).isEqualTo(429);
        assertThat(InterviewStub.bodies("/v1/evaluate")).isEmpty();
        assertThat((String) read(evaluation(token, id), "$.status")).isEqualTo("none");
    }

    @Test
    void interviewsAreScoredOneAtATime() throws Exception {
        int first = finished();
        int second = finished();
        CountDownLatch scoring = new CountDownLatch(1);
        CountDownLatch go = new CountDownLatch(1);
        InterviewStub.onEvaluate = r -> {
            scoring.countDown();
            await(go);
            return r;
        };
        evaluate(token, first);
        assertThat(scoring.await(10, TimeUnit.SECONDS)).isTrue();
        MvcResult r = evaluate(token, second);
        assertThat(status(r)).isEqualTo(409);
        assertThat((String) read(r, "$.detail")).contains("another of your interviews");
        assertThat((String) read(evaluation(token, second), "$.status")).isEqualTo("none");
        go.countDown();
        assertThat((String) read(scored(first), "$.status")).isEqualTo("done");
        assertThat(status(evaluate(token, second))).isEqualTo(202);
        assertThat((String) read(scored(second), "$.status")).isEqualTo("done");
    }

    /** Each request alone would find enough money left. */
    @Test
    void askingForManyReportsAtOnceStartsOne() throws Exception {
        List<Integer> ids = List.of(finished(), finished(), finished(), finished());
        CountDownLatch go = new CountDownLatch(1);
        InterviewStub.onEvaluate = r -> {
            await(go);
            return r;
        };
        List<CompletableFuture<MvcResult>> asked =
                ids.stream().map(id -> inBackground(() -> evaluate(token, id))).toList();
        List<Integer> statuses = asked.stream().map(f -> status(f.join())).sorted().toList();
        go.countDown();
        assertThat(statuses).containsExactly(202, 409, 409, 409);
        for (int id : ids) {
            scored(id);
        }
        assertThat(InterviewStub.bodies("/v1/evaluate")).hasSize(1);
    }

    @Test
    void anInterviewCanBeDeletedWhileItIsScored() throws Exception {
        int id = finished();
        CountDownLatch scoring = new CountDownLatch(1);
        CountDownLatch go = new CountDownLatch(1);
        InterviewStub.onEvaluate = r -> {
            scoring.countDown();
            await(go);
            return r;
        };
        evaluate(token, id);
        assertThat(scoring.await(10, TimeUnit.SECONDS)).isTrue();
        assertThat(status(call(token, delete(BASE + "/" + id)))).isEqualTo(204);
        go.countDown();
        for (int i = 0; i < 100 && scoringCalls() == 0; i++) {
            Thread.sleep(50);
        }
        assertThat(scoringCalls()).isEqualTo(1); // paid for
        assertThat(status(evaluation(token, id))).isEqualTo(404);
    }

    private int scoringCalls() {
        return jdbc.sql("SELECT count(*) FROM interview.model_calls WHERE purpose = 'scoring' AND session_id IS NULL")
                .query(Integer.class).single();
    }

    private interface Request {
        MvcResult send() throws Exception;
    }

    private static CompletableFuture<MvcResult> inBackground(Request r) {
        return CompletableFuture.supplyAsync(() -> {
            try {
                return r.send();
            } catch (Exception e) {
                throw new IllegalStateException(e);
            }
        });
    }

    private static void await(CountDownLatch latch) {
        try {
            latch.await(10, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }
}

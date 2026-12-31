package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.request;

import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.awaitility.Awaitility;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Submissions API; the judge is played by SQL updates. */
class SubmissionFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    @Autowired
    JudgeResultsListener results;

    String token;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
    }

    private MvcResult as(String tok, MockHttpServletRequestBuilder b) throws Exception {
        return mvc.perform(b.header("Authorization", "Bearer " + tok)).andReturn();
    }

    private MvcResult submit(long problem, String language, String source) throws Exception {
        String body = """
                {"problemId": %d, "language": "%s", "source": %s}""".formatted(problem, language, quote(source));
        return as(token, post("/api/v1/submissions").contentType(MediaType.APPLICATION_JSON).content(body));
    }

    private static String quote(String s) {
        return s == null ? "null" : "\"" + s.replace("\\", "\\\\").replace("\"", "\\\"").replace("\n", "\\n") + "\"";
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    private long problem(String origin, String status, int tests) {
        String slug = "p-" + UUID.randomUUID().toString().substring(0, 8);
        long id = jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, difficulty, origin, external_url, status)
                        VALUES (?, 'Sum of two', 'easy', ?, ?, ?) RETURNING id""")
                .params(slug, origin, "external".equals(origin) ? "https://example.com/p" : null, status)
                .query(Long.class).single();
        for (int i = 1; i <= tests; i++) {
            jdbc.sql("INSERT INTO practice.test_cases (problem_id, ordinal, input, expected, is_sample) VALUES (?, ?, '1 2', '3', ?)")
                    .params(id, i, i == 1).update();
        }
        return id;
    }

    private void finish(long submission, String verdict) {
        jdbc.sql("""
                        UPDATE practice.submissions SET status = 'done', verdict = ?, passed = 1, total = 2, time_ms = 5,
                          memory_kb = 3000, finished_at = now(),
                          results = '[{"id":1,"verdict":"AC","sample":true,"output":"3"},{"id":2,"verdict":"WA","sample":false}]'
                        WHERE id = ?""")
                .params(verdict, submission).update();
    }

    @Test
    void submitAndReadBack() throws Exception {
        long p = problem("manual", "published", 2);
        MvcResult r = submit(p, "python", "a, b = map(int, input().split())\nprint(a + b)\n");
        assertThat(r.getResponse().getStatus()).isEqualTo(202);
        int id = read(r, "$.id");
        assertThat(r.getResponse().getHeader("Location")).isEqualTo("/api/v1/submissions/" + id);
        assertThat((String) read(r, "$.status")).isEqualTo("queued");
        assertThat((String) read(r, "$.verdict")).isNull();

        finish(id, "WA");
        MvcResult d = as(token, get("/api/v1/submissions/" + id));
        assertThat(d.getResponse().getStatus()).isEqualTo(200);
        assertThat((String) read(d, "$.verdict")).isEqualTo("WA");
        assertThat((String) read(d, "$.source")).contains("print(a + b)");
        // results are embedded as JSON, not as a string
        assertThat((String) read(d, "$.results[0].output")).isEqualTo("3");
        assertThat((String) read(d, "$.problemTitle")).isEqualTo("Sum of two");

        List<Map<String, Object>> list = read(as(token, get("/api/v1/submissions?problemId=" + p)), "$");
        assertThat(list).hasSize(1);
        assertThat(list.getFirst().get("id")).isEqualTo(id);
        assertThat(list.getFirst()).doesNotContainKey("source");

        // export includes submissions
        MvcResult ex = as(token, get("/api/v1/me/export"));
        assertThat((List<?>) read(ex, "$.submissions")).hasSize(1);
    }

    @Test
    void otherUsersCannotSeeIt() throws Exception {
        long p = problem("manual", "published", 1);
        int id = read(submit(p, "cpp", "int main(){}"), "$.id");
        String other = signUp();
        assertThat(as(other, get("/api/v1/submissions/" + id)).getResponse().getStatus()).isEqualTo(404);
        assertThat((List<?>) read(as(other, get("/api/v1/submissions")), "$")).isEmpty();
    }

    @Test
    void rejectsWhatCannotBeJudged() throws Exception {
        assertThat(submit(problem("manual", "draft", 1), "cpp", "x").getResponse().getStatus()).isEqualTo(404);
        assertThat(submit(999_999_999L, "cpp", "x").getResponse().getStatus()).isEqualTo(404);
        assertThat(submit(problem("external", "published", 0), "cpp", "x").getResponse().getStatus()).isEqualTo(422);
        assertThat(submit(problem("manual", "published", 0), "cpp", "x").getResponse().getStatus()).isEqualTo(422);
        long p = problem("manual", "published", 1);
        assertThat(submit(p, "rust", "fn main(){}").getResponse().getStatus()).isEqualTo(400);
        assertThat(submit(p, "cpp", "   ").getResponse().getStatus()).isEqualTo(400);
        assertThat(submit(p, "cpp", null).getResponse().getStatus()).isEqualTo(400);
        assertThat(submit(p, "cpp", "x".repeat(64 * 1024 + 1)).getResponse().getStatus()).isEqualTo(400);
        assertThat(jdbc.sql("SELECT count(*) FROM practice.submissions WHERE problem_id = ?").param(p)
                .query(Integer.class).single()).isZero();
    }

    @Test
    void unitTestedProblemsTakeOnlyTheirLanguage() throws Exception {
        long p = problem("manual", "published", 1);
        jdbc.sql("INSERT INTO practice.unit_tests (problem_id, language, starter, tests) VALUES (?, 'python', 'x', 'y')")
                .param(p).update();
        MvcResult cpp = submit(p, "cpp", "int main(){}");
        assertThat(cpp.getResponse().getStatus()).isEqualTo(400);
        assertThat((String) read(cpp, "$.detail")).isEqualTo("this problem is solved in python");
        assertThat(submit(p, "python", "def f(): pass").getResponse().getStatus()).isEqualTo(202);
    }

    @Test
    void limitsPendingSubmissions() throws Exception {
        long p = problem("manual", "published", 1);
        for (int i = 0; i < 3; i++) {
            assertThat(submit(p, "python", "print(3)").getResponse().getStatus()).isEqualTo(202);
        }
        MvcResult r = submit(p, "python", "print(3)");
        assertThat(r.getResponse().getStatus()).isEqualTo(429);
        assertThat(r.getResponse().getHeader("Retry-After")).isNotNull();
    }

    @Test
    void limitsSubmissionsPerMinute() throws Exception {
        long p = problem("manual", "published", 1);
        for (int i = 0; i < 10; i++) {
            MvcResult r = submit(p, "python", "print(3)");
            assertThat(r.getResponse().getStatus()).isEqualTo(202);
            finish(((Number) read(r, "$.id")).longValue(), "AC");
        }
        assertThat(submit(p, "python", "print(3)").getResponse().getStatus()).isEqualTo(429);
    }

    @Test
    void requiresSignIn() throws Exception {
        assertThat(mvc.perform(get("/api/v1/submissions")).andReturn().getResponse().getStatus()).isEqualTo(401);
    }

    private static String completed(long submission, long user) {
        return """
                {"event_id":"%s","type":"judge.completed","version":1,"occurred_at":"2026-12-12T00:00:00Z",
                 "payload":{"submission_id":%d,"user_id":%d,"problem_id":1,"verdict":"AC","passed":2,"total":2}}"""
                .formatted(UUID.randomUUID(), submission, user);
    }

    @Test
    void finishedSubmissionIsPushedToItsOwnerOnly() throws Exception {
        long p = problem("manual", "published", 2);
        long id = ((Number) read(submit(p, "python", "print(3)"), "$.id")).longValue();
        long owner = jdbc.sql("SELECT user_id FROM practice.submissions WHERE id = ?").param(id).query(Long.class).single();
        String other = signUp();
        long otherId = jdbc.sql("SELECT max(id) FROM core.users").query(Long.class).single();

        MvcResult mine = mvc.perform(get("/api/v1/notifications/stream").header("Authorization", "Bearer " + token))
                .andExpect(request().asyncStarted()).andReturn();
        MvcResult theirs = mvc.perform(get("/api/v1/notifications/stream").header("Authorization", "Bearer " + other))
                .andExpect(request().asyncStarted()).andReturn();

        finish(id, "AC");
        // an event naming the wrong user loads nothing: the row is read scoped to that user
        assertThat(results.handleRaw(completed(id, otherId))).isTrue();
        assertThat(results.handleRaw(completed(id, owner))).isTrue();

        Awaitility.await().atMost(Duration.ofSeconds(10)).untilAsserted(() ->
                assertThat(mine.getResponse().getContentAsString())
                        .contains("event:submission")
                        .contains("\"id\":" + id)
                        .contains("\"verdict\":\"AC\"")
                        .doesNotContain("\"source\""));
        Thread.sleep(300);
        assertThat(theirs.getResponse().getContentAsString()).doesNotContain("event:submission");

        // The judge's actual message shape (docs/events) is accepted.
        String contract = java.nio.file.Files.readString(java.nio.file.Path.of("..", "docs", "events", "judge.completed.v1.json"));
        assertThat(results.handleRaw(contract)).isTrue();
        assertThat(results.handleRaw("{not json")).isFalse();
        assertThat(results.handleRaw("{\"type\":\"judge.requested\",\"payload\":{\"submission_id\":1}}")).isFalse();
        assertThat(results.handleRaw("{\"type\":\"judge.completed\",\"payload\":{}}")).isFalse();
    }

    @Test
    void concurrentSubmitsCannotExceedThePendingLimit() throws Exception {
        long p = problem("manual", "published", 1);
        int threads = 8;
        var pool = java.util.concurrent.Executors.newFixedThreadPool(threads);
        var start = new java.util.concurrent.CountDownLatch(1);
        List<java.util.concurrent.Future<Integer>> codes = new java.util.ArrayList<>();
        for (int i = 0; i < threads; i++) {
            codes.add(pool.submit(() -> {
                start.await();
                return submit(p, "python", "print(3)").getResponse().getStatus();
            }));
        }
        start.countDown();
        List<Integer> got = new java.util.ArrayList<>();
        for (var f : codes) {
            got.add(f.get(30, java.util.concurrent.TimeUnit.SECONDS));
        }
        pool.shutdown();
        assertThat(got).filteredOn(c -> c == 202).hasSize(3);
        assertThat(got).filteredOn(c -> c == 429).hasSize(threads - 3);
        assertThat(jdbc.sql("SELECT count(*) FROM practice.submissions WHERE problem_id = ?").param(p)
                .query(Integer.class).single()).isEqualTo(3);
    }

    @Test
    void sourceLimitCountsBytesNotCharacters() throws Exception {
        long p = problem("manual", "published", 1);
        assertThat(submit(p, "cpp", "x".repeat(64 * 1024)).getResponse().getStatus()).isEqualTo(202);
        // 2 bytes each in UTF-8: 32K + 1 characters are over 64 KB
        assertThat(submit(p, "python", "#" + "é".repeat(32 * 1024)).getResponse().getStatus()).isEqualTo(400);
        // Non-ASCII source within the limit round-trips intact.
        MvcResult ok = submit(p, "python", "print('héllo, 世界')");
        assertThat(ok.getResponse().getStatus()).isEqualTo(202);
        int id = read(ok, "$.id");
        assertThat((String) read(as(token, get("/api/v1/submissions/" + id)), "$.source")).isEqualTo("print('héllo, 世界')");
    }

    @Test
    void malformedRequestsAreRejected() throws Exception {
        assertThat(as(token, post("/api/v1/submissions").contentType(MediaType.APPLICATION_JSON).content("{not json"))
                .getResponse().getStatus()).isEqualTo(400);
        assertThat(as(token, post("/api/v1/submissions").contentType(MediaType.APPLICATION_JSON)
                .content("{\"language\":\"cpp\",\"source\":\"x\"}")).getResponse().getStatus()).isEqualTo(400);
        assertThat(as(token, get("/api/v1/submissions/abc")).getResponse().getStatus()).isEqualTo(400);
        assertThat(as(token, get("/api/v1/submissions?limit=100000")).getResponse().getStatus()).isEqualTo(200);
    }

    @Test
    void deletingTheAccountDeletesItsSubmissions() throws Exception {
        long p = problem("manual", "published", 1);
        submit(p, "python", "print(3)");
        long user = jdbc.sql("SELECT user_id FROM practice.submissions WHERE problem_id = ?").param(p)
                .query(Long.class).single();
        MvcResult r = as(token, org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete("/api/v1/me")
                .contentType(MediaType.APPLICATION_JSON).content("{\"password\":\"correct horse battery\"}"));
        assertThat(r.getResponse().getStatus()).isEqualTo(204);
        assertThat(jdbc.sql("SELECT count(*) FROM practice.submissions WHERE user_id = ?").param(user)
                .query(Integer.class).single()).isZero();
    }
}

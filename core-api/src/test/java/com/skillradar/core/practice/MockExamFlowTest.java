package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/**
 * Mock exams over real data. Each test uses its own topic (one no other test
 * class uses), so problems made by other tests never end up in its exams.
 */
class MockExamFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    String token;
    long user;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
        user = MasteryFlowTest.subject(token);
    }

    private MvcResult call(String tok, MockHttpServletRequestBuilder req) throws Exception {
        return mvc.perform(req.header("Authorization", "Bearer " + tok)).andReturn();
    }

    private MvcResult call(MockHttpServletRequestBuilder req) throws Exception {
        return call(token, req);
    }

    private MvcResult start(String json) throws Exception {
        return call(post("/api/v1/mock-exams").contentType(MediaType.APPLICATION_JSON).content(json));
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    private long problem(String difficulty, String tag) {
        String slug = "x-" + UUID.randomUUID().toString().substring(0, 8);
        long id = jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, difficulty, tags, origin, status)
                        VALUES (?, 'Exam test', ?, ?, 'manual', 'published') RETURNING id""")
                .params(slug, difficulty, new String[] {tag}).query(Long.class).single();
        for (int i = 1; i <= 2; i++) {
            jdbc.sql("INSERT INTO practice.test_cases (problem_id, ordinal, input, expected, is_sample) VALUES (?, ?, '1', '1', ?)")
                    .params(id, i, i == 1).update();
        }
        return id;
    }

    private long submit(long problem) throws Exception {
        MvcResult r = call(post("/api/v1/submissions").contentType(MediaType.APPLICATION_JSON).content(
                "{\"problemId\":%d,\"language\":\"python\",\"source\":\"print(1)\"}".formatted(problem)));
        assertThat(r.getResponse().getStatus()).isEqualTo(202);
        return ((Number) read(r, "$.id")).longValue();
    }

    private void judged(long submission, String verdict, int passed) {
        jdbc.sql("""
                        UPDATE practice.submissions SET status = 'done', verdict = ?, passed = ?, total = 2,
                            finished_at = now() WHERE id = ?""")
                .params(verdict, passed, submission).update();
    }

    private Long examOf(long submission) {
        return jdbc.sql("SELECT mock_exam_id FROM practice.submissions WHERE id = ?").param(submission)
                .query(Long.class).optional().orElse(null);
    }

    @Test
    void takeAnExamAndReadTheReport() throws Exception {
        long easy = problem("easy", "union-find");
        long medium = problem("medium", "union-find");
        problem("hard", "union-find");
        long elsewhere = problem("easy", "math");

        MvcResult s = start("{\"questions\":2,\"minutes\":30,\"focus\":[\"union-find\"]}");
        assertThat(s.getResponse().getStatus()).isEqualTo(201);
        long exam = ((Number) read(s, "$.id")).longValue();
        assertThat((String) read(s, "$.status")).isEqualTo("active");
        assertThat(((Number) read(s, "$.remainingSeconds")).longValue()).isBetween(1790L, 1800L);
        List<Number> ids = read(s, "$.problems[*].problemId");
        assertThat(ids).extracting(Number::longValue).containsExactly(easy, medium); // new user: easiest first
        assertThat(start("{\"questions\":1}").getResponse().getStatus()).isEqualTo(409); // one at a time

        long wa = submit(easy);
        judged(wa, "WA", 1);
        judged(submit(easy), "AC", 2);
        judged(submit(medium), "WA", 1);
        long outside = submit(elsewhere);
        judged(outside, "WA", 0);
        assertThat(examOf(wa)).isEqualTo(exam);
        assertThat(examOf(outside)).isNull();

        MvcResult r = call(get("/api/v1/mock-exams/active"));
        assertThat(r.getResponse().getStatus()).isEqualTo(200);
        Map<String, Object> first = read(r, "$.problems[0]");
        assertThat(first.get("points")).isEqualTo(100);
        assertThat(first.get("attempts")).isEqualTo(2);
        assertThat(first.get("solved")).isEqualTo(true);
        assertThat(((Number) first.get("solvedAfterSeconds")).longValue()).isBetween(0L, 60L);
        Map<String, Object> second = read(r, "$.problems[1]");
        assertThat(second.get("points")).isEqualTo(50); // partial credit: 1 of 2 tests
        assertThat(second.get("solved")).isEqualTo(false);
        assertThat((Integer) read(r, "$.score")).isEqualTo(150);
        assertThat((Integer) read(r, "$.maxScore")).isEqualTo(200);
        assertThat((List<String>) read(r, "$.topics[*].tag")).containsExactly("union-find");

        MvcResult f = call(post("/api/v1/mock-exams/" + exam + "/finish"));
        assertThat((String) read(f, "$.status")).isEqualTo("finished");
        assertThat(((Number) read(f, "$.remainingSeconds")).longValue()).isZero();
        assertThat(examOf(submit(medium))).isNull(); // after the end: an ordinary submission
        assertThat(call(get("/api/v1/mock-exams/active")).getResponse().getStatus()).isEqualTo(204);

        List<Map<String, Object>> history = read(call(get("/api/v1/mock-exams")), "$");
        assertThat(history).hasSize(1);
        assertThat(history.getFirst()).containsEntry("score", 150).containsEntry("solved", 1)
                .containsEntry("questions", 2).containsEntry("status", "finished");
    }

    @Test
    void anExamEndsWhenItsTimeIsUp() throws Exception {
        long p = problem("easy", "intervals");
        long exam = ((Number) read(start("{\"questions\":1,\"minutes\":15,\"focus\":[\"intervals\"]}"), "$.id"))
                .longValue();
        jdbc.sql("""
                        UPDATE practice.mock_exams SET started_at = now() - interval '20 minutes',
                            ends_at = now() - interval '5 minutes' WHERE id = ?""")
                .param(exam).update();
        assertThat(examOf(submit(p))).isNull(); // time is up, even before anything marked it finished
        assertThat(call(get("/api/v1/mock-exams/active")).getResponse().getStatus()).isEqualTo(204);
        MvcResult r = call(get("/api/v1/mock-exams/" + exam));
        assertThat((String) read(r, "$.status")).isEqualTo("finished");
        assertThat((String) read(r, "$.finishedAt")).isEqualTo(read(r, "$.endsAt"));
        List<Map<String, Object>> history = read(call(get("/api/v1/mock-exams")), "$");
        assertThat(history.getFirst()).containsEntry("status", "finished").containsEntry("questions", 1);
        // reads derive the end; they do not write it
        assertThat(jdbc.sql("SELECT finished_at IS NULL FROM practice.mock_exams WHERE id = ?").param(exam)
                .query(Boolean.class).single()).isTrue();
        // a new one can start
        assertThat(start("{\"questions\":1,\"minutes\":15,\"focus\":[\"intervals\"]}").getResponse().getStatus())
                .isEqualTo(201);
    }

    @Test
    void requestsAreValidated() throws Exception {
        problem("easy", "shortest-path");
        assertThat(start("{\"questions\":2,\"focus\":[\"shortest-path\"]}").getResponse().getStatus())
                .isEqualTo(409); // only one unsolved problem in that topic
        assertThat(start("{\"questions\":5}").getResponse().getStatus()).isEqualTo(400);
        assertThat(start("{\"minutes\":10}").getResponse().getStatus()).isEqualTo(400);
        assertThat(start("{\"focus\":[\"no-such-topic\"]}").getResponse().getStatus()).isEqualTo(400);
        assertThat(call(get("/api/v1/mock-exams/active")).getResponse().getStatus()).isEqualTo(204);
    }

    @Test
    void anExamCanTakeOnlyACompanysProblems() throws Exception {
        String company = "Zeta " + UUID.randomUUID().toString().substring(0, 8);
        long theirs = problem("hard", "tries");
        long alsoTheirs = problem("easy", "design");
        problem("easy", "tries"); // an easier choice, but not reported there
        for (long p : List.of(theirs, alsoTheirs)) {
            jdbc.sql("INSERT INTO practice.problem_companies (problem_id, company) VALUES (?, ?)").params(p, company).update();
        }
        String who = "\"company\":\"%s\",\"onlyCompany\":true".formatted(company.toUpperCase());
        MvcResult tooMany = start("{\"questions\":3," + who + "}");
        assertThat(tooMany.getResponse().getStatus()).isEqualTo(409);
        assertThat((String) read(tooMany, "$.detail")).isEqualTo(
                "only 2 unsolved problems left from %s; ask for fewer questions".formatted(company.toUpperCase()));
        assertThat((String) read(start("{\"questions\":1,\"focus\":[\"math\"]," + who + "}"), "$.detail"))
                .isEqualTo("no unsolved problems left from %s for these topics".formatted(company.toUpperCase()));
        assertThat(start("{\"questions\":1,\"onlyCompany\":true}").getResponse().getStatus()).isEqualTo(400);

        MvcResult s = start("{\"questions\":2," + who + "}");
        assertThat(s.getResponse().getStatus()).isEqualTo(201);
        List<Number> ids = read(s, "$.problems[*].problemId");
        assertThat(ids).extracting(Number::longValue).containsExactly(alsoTheirs, theirs);
        assertThat((String) read(s, "$.company")).isEqualTo(company.toUpperCase());
    }

    @Test
    void solvedProblemsAreLeftOutAndExamsArePrivate() throws Exception {
        long solved = problem("easy", "bit-manipulation");
        long fresh = problem("medium", "bit-manipulation");
        judged(submit(solved), "AC", 2);
        MvcResult s = start("{\"questions\":1,\"focus\":[\"bit-manipulation\"]}");
        assertThat(((Number) read(s, "$.problems[0].problemId")).longValue()).isEqualTo(fresh);
        long exam = ((Number) read(s, "$.id")).longValue();

        String other = signUp();
        assertThat(call(other, get("/api/v1/mock-exams/" + exam)).getResponse().getStatus()).isEqualTo(404);
        assertThat(call(other, post("/api/v1/mock-exams/" + exam + "/finish")).getResponse().getStatus())
                .isEqualTo(404);
        assertThat(mvc.perform(get("/api/v1/mock-exams")).andReturn().getResponse().getStatus()).isEqualTo(401);
        MvcResult ex = call(get("/api/v1/me/export"));
        assertThat((List<?>) read(ex, "$.mockExams")).hasSize(1);
        assertThat((List<?>) read(ex, "$.mockExams[0].problems")).hasSize(1);
    }
}

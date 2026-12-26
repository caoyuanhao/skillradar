package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.within;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;

import java.nio.charset.StandardCharsets;
import java.sql.Timestamp;
import java.time.Instant;
import java.time.LocalDate;
import java.time.ZoneOffset;
import java.time.temporal.ChronoUnit;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Mastery ratings and reviews; the judge is played by inserting finished submissions. */
class MasteryFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    @Autowired
    MasteryService mastery;

    @Autowired
    JudgeResultsListener results;

    String token;
    long user;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
        user = subject(token);
    }

    static long subject(String jwt) {
        String payload = new String(Base64.getUrlDecoder().decode(jwt.split("\\.")[1]), StandardCharsets.UTF_8);
        return Long.parseLong(JsonPath.read(payload, "$.sub"));
    }

    private MvcResult as(String tok, String path) throws Exception {
        return mvc.perform(get(path).header("Authorization", "Bearer " + tok)).andReturn();
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    private long problem(String difficulty, String... tags) {
        String slug = "m-" + UUID.randomUUID().toString().substring(0, 8);
        return jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, difficulty, tags, origin, status)
                        VALUES (?, 'Mastery test', ?, ?, 'manual', 'published') RETURNING id""")
                .params(slug, difficulty, tags).query(Long.class).single();
    }

    private long judged(long u, long problem, String verdict, Instant at) {
        return jdbc.sql("""
                        INSERT INTO practice.submissions (user_id, problem_id, language, source, status, verdict,
                            finished_at, created_at)
                        VALUES (?, ?, 'cpp', 'int main(){}', 'done', ?, ?, ?) RETURNING id""")
                .params(u, problem, verdict, Timestamp.from(at), Timestamp.from(at.minusSeconds(5)))
                .query(Long.class).single();
    }

    private long judged(long problem, String verdict) {
        return judged(user, problem, verdict, Instant.now());
    }

    private double rating(String tag) {
        return jdbc.sql("SELECT rating FROM practice.mastery WHERE user_id = ? AND tag = ?")
                .params(user, tag).query(Double.class).optional().orElse(MasteryMath.START);
    }

    private double offset(long problem) {
        return jdbc.sql("SELECT rating_offset FROM practice.problems WHERE id = ?").param(problem)
                .query(Double.class).single();
    }

    private Map<String, Object> progress(long problem) {
        return jdbc.sql("SELECT * FROM practice.problem_progress WHERE user_id = ? AND problem_id = ?")
                .params(user, problem).query().singleRow();
    }

    private static String event(long submission, long u) {
        return """
                {"type":"judge.completed","payload":{"submission_id":%d,"user_id":%d,"verdict":"AC"}}"""
                .formatted(submission, u);
    }

    private static LocalDate today() {
        return LocalDate.now(ZoneOffset.UTC);
    }

    @Test
    void failThenSolveMovesRatingsAndSchedulesAReview() throws Exception {
        long p = problem("medium", "graphs", "bfs");
        assertThat(mastery.rate(judged(p, "WA"))).contains("attempt");
        double afterFail = rating("graphs");
        // expected 0.24 against a medium at 1200: a loss costs 40 * 0.24
        assertThat(afterFail).isCloseTo(1200 - 40 * MasteryMath.expected(1200, 1400), within(1e-3));
        assertThat(rating("bfs")).isCloseTo(1200 - 20 * MasteryMath.expected(1200, 1400), within(1e-3));
        double problemOffset = offset(p);
        assertThat(problemOffset).isGreaterThan(0); // a failed first attempt makes the problem look harder

        assertThat(mastery.rate(judged(p, "AC"))).contains("attempt");
        // second attempt: K is halved
        assertThat(rating("graphs")).isCloseTo(
                afterFail + 20 * (1 - MasteryMath.expected(afterFail, 1400 + problemOffset)), within(1e-3));
        assertThat(offset(p)).isEqualTo(problemOffset); // only first attempts move the problem

        Map<String, Object> g = progress(p);
        assertThat(g.get("attempts")).isEqualTo(2);
        assertThat(g.get("solved_at")).isNotNull();
        assertThat(g.get("interval_days")).isEqualTo(1);
        assertThat(((java.sql.Date) g.get("due_on")).toLocalDate()).isEqualTo(today().plusDays(1));

        MvcResult r = as(token, "/api/v1/me/mastery");
        assertThat(r.getResponse().getStatus()).isEqualTo(200);
        List<Map<String, Object>> tags = read(r, "$.tags");
        assertThat(tags).hasSize(26); // every topic, tried or not
        Map<String, Object> graphs = tags.stream().filter(t -> "graphs".equals(t.get("tag"))).findFirst().orElseThrow();
        assertThat(graphs.get("name")).isEqualTo("Graphs");
        assertThat(graphs.get("attempts")).isEqualTo(2);
        assertThat(graphs.get("solved")).isEqualTo(1);
        assertThat(((Number) graphs.get("mastery")).doubleValue()).isCloseTo(MasteryMath.mastery(rating("graphs")), within(1e-6));
        Map<String, Object> heap = tags.stream().filter(t -> "heap".equals(t.get("tag"))).findFirst().orElseThrow();
        assertThat(heap.get("attempts")).isEqualTo(0);
        assertThat(((Number) heap.get("rating")).doubleValue()).isEqualTo(MasteryMath.START);
        assertThat((Integer) read(r, "$.solved")).isEqualTo(1);
        assertThat((Integer) read(r, "$.reviewsDue")).isZero();
    }

    @Test
    void firstTrySolveRaisesTheRatingAndLowersTheProblem() {
        long p = problem("hard", "dynamic-programming");
        assertThat(mastery.rate(judged(p, "AC"))).contains("attempt");
        assertThat(rating("dynamic-programming")).isCloseTo(
                1200 + 40 * (1 - MasteryMath.expected(1200, 1700)), within(1e-3));
        assertThat(offset(p)).isLessThan(0);
        assertThat(progress(p).get("repetitions")).isEqualTo(1);
        assertThat((Float) progress(p).get("easiness")).isCloseTo(2.6f, within(1e-5f)); // quality 5
    }

    @Test
    void eachSubmissionIsRatedOnce() {
        long p = problem("easy", "stack");
        long s = judged(p, "WA");
        assertThat(results.handleRaw(event(s, user))).isTrue(); // the listener rates it
        double once = rating("stack");
        assertThat(once).isLessThan(1200);
        assertThat(mastery.rate(s)).isEmpty();
        assertThat(results.handleRaw(event(s, user))).isTrue();
        mastery.catchUp(10_000); // may rate other tests' leftovers, never this one again
        assertThat(jdbc.sql("SELECT count(*) FROM practice.rated_submissions WHERE submission_id = ?").param(s)
                .query(Integer.class).single()).isEqualTo(1);
        assertThat(rating("stack")).isEqualTo(once);
    }

    @Test
    void compileErrorsAndUnfinishedSubmissionsDoNotCount() {
        long p = problem("easy", "stack");
        assertThat(mastery.rate(judged(p, "CE"))).contains("ignored");
        assertThat(mastery.rate(judged(p, "SE"))).contains("ignored");
        assertThat(rating("stack")).isEqualTo(MasteryMath.START);
        long queued = jdbc.sql("""
                        INSERT INTO practice.submissions (user_id, problem_id, language, source)
                        VALUES (?, ?, 'cpp', 'x') RETURNING id""")
                .params(user, p).query(Long.class).single();
        assertThat(mastery.rate(queued)).isEmpty();
        assertThat(mastery.rate(Long.MAX_VALUE)).isEmpty();
    }

    @Test
    void resubmittingASolvedProblemDoesNotRaiseTheRating() {
        long p = problem("easy", "stack");
        mastery.rate(judged(p, "AC"));
        double solved = rating("stack");
        assertThat(mastery.rate(judged(p, "AC"))).contains("ignored");
        assertThat(mastery.rate(judged(p, "WA"))).contains("ignored");
        assertThat(rating("stack")).isEqualTo(solved);
        assertThat(progress(p).get("attempts")).isEqualTo(1);
    }

    @Test
    void dueReviewsFollowSm2() throws Exception {
        long p = problem("medium", "heap");
        mastery.rate(judged(p, "AC"));
        double rated = rating("heap");
        jdbc.sql("UPDATE practice.problem_progress SET due_on = ? WHERE user_id = ? AND problem_id = ?")
                .params(today().minusDays(1), user, p).update();

        List<Map<String, Object>> due = read(as(token, "/api/v1/me/reviews"), "$");
        assertThat(due).hasSize(1);
        assertThat(due.getFirst().get("slug")).asString().startsWith("m-");
        assertThat((Integer) read(as(token, "/api/v1/me/mastery"), "$.reviewsDue")).isEqualTo(1);

        assertThat(mastery.rate(judged(p, "AC"))).contains("review");
        Map<String, Object> g = progress(p);
        assertThat(g.get("interval_days")).isEqualTo(6);
        assertThat(g.get("repetitions")).isEqualTo(2);
        assertThat(g.get("reviews")).isEqualTo(1);
        assertThat(rating("heap")).isEqualTo(rated); // reviews do not move ratings
        assertThat((List<?>) read(as(token, "/api/v1/me/reviews"), "$")).isEmpty();
        assertThat((List<?>) read(as(token, "/api/v1/me/reviews?days=6"), "$")).hasSize(1);

        jdbc.sql("UPDATE practice.problem_progress SET due_on = ? WHERE user_id = ? AND problem_id = ?")
                .params(today(), user, p).update();
        assertThat(mastery.rate(judged(p, "WA"))).contains("review");
        g = progress(p);
        assertThat(g.get("interval_days")).isEqualTo(1);
        assertThat(g.get("repetitions")).isEqualTo(0);
        assertThat(((java.sql.Date) g.get("due_on")).toLocalDate()).isEqualTo(today().plusDays(1));
    }

    @Test
    void catchUpRatesMissedSubmissionsOldestFirst() {
        long p = problem("medium", "greedy");
        Instant t = Instant.now().truncatedTo(ChronoUnit.SECONDS);
        // inserted out of order: the AC is newer, so the WA must count first
        long ac = judged(user, p, "AC", t);
        long wa = judged(user, p, "WA", t.minusSeconds(60));
        assertThat(mastery.catchUp(10_000)).isGreaterThanOrEqualTo(2);
        assertThat(jdbc.sql("SELECT count(*) FROM practice.rated_submissions WHERE submission_id IN (?, ?)")
                .params(ac, wa).query(Integer.class).single()).isEqualTo(2);
        assertThat(progress(p).get("attempts")).isEqualTo(2); // WA, then the solving AC
        assertThat(progress(p).get("solved_at")).isNotNull();
    }

    @Test
    void masteryIsPrivateAndExported() throws Exception {
        long p = problem("easy", "tries");
        mastery.rate(judged(p, "AC"));
        String other = signUp();
        List<Map<String, Object>> tags = read(as(other, "/api/v1/me/mastery"), "$.tags");
        assertThat(tags).allSatisfy(t -> assertThat(t.get("attempts")).isEqualTo(0));
        assertThat(as(other, "/api/v1/me/reviews?days=30").getResponse().getContentAsString()).isEqualTo("[]");
        assertThat(mvc.perform(get("/api/v1/me/mastery")).andReturn().getResponse().getStatus()).isEqualTo(401);

        MvcResult ex = as(token, "/api/v1/me/export");
        assertThat((List<?>) read(ex, "$.mastery")).hasSize(1);
        assertThat((String) read(ex, "$.problemProgress[0].problem")).startsWith("m-");
    }
}

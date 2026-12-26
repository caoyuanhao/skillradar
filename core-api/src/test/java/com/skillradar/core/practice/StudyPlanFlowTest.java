package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.put;

import java.sql.Timestamp;
import java.time.LocalDate;
import java.time.ZoneOffset;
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

/** Study plans over real data: board deadlines, ratings, unsolved problems, reviews, done marks. */
class StudyPlanFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    @Autowired
    MasteryService mastery;

    String token;
    long user;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
        user = MasteryFlowTest.subject(token);
    }

    private MvcResult call(MockHttpServletRequestBuilder req) throws Exception {
        return mvc.perform(req.header("Authorization", "Bearer " + token)).andReturn();
    }

    private MvcResult as(String path) throws Exception {
        return call(get(path));
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    private static LocalDate today() {
        return LocalDate.now(ZoneOffset.UTC);
    }

    private String problem(String origin, String difficulty, String... tags) {
        String slug = "s-" + UUID.randomUUID().toString().substring(0, 8);
        jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, difficulty, tags, origin, status, external_url)
                        VALUES (?, 'Plan test', ?, ?, ?, 'published', ?)""")
                .params(slug, difficulty, tags, origin,
                        origin.equals("external") ? "https://leetcode.com/problems/" + slug + "/" : null)
                .update();
        return slug;
    }

    private long id(String slug) {
        return jdbc.sql("SELECT id FROM practice.problems WHERE slug = ?").param(slug).query(Long.class).single();
    }

    private void application(String company, String status, LocalDate deadline) {
        jdbc.sql("""
                        INSERT INTO core.applications (user_id, company, title, status, oa_deadline)
                        VALUES (?, ?, 'SWE', ?, ?)""")
                .params(user, company, status, Timestamp.from(deadline.atTime(18, 0).toInstant(ZoneOffset.UTC))).update();
    }

    private List<String> plannedSlugs(MvcResult r) throws Exception {
        return read(r, "$.days[*].items[*].slug");
    }

    @Test
    void settingsDefaultToAnHourAndAreValidated() throws Exception {
        assertThat((Integer) read(as("/api/v1/me/study-settings"), "$.dailyMinutes")).isEqualTo(60);
        MvcResult ok = call(put("/api/v1/me/study-settings").contentType(MediaType.APPLICATION_JSON)
                .content("{\"dailyMinutes\":90}"));
        assertThat(ok.getResponse().getStatus()).isEqualTo(200);
        assertThat((Integer) read(as("/api/v1/me/study-settings"), "$.dailyMinutes")).isEqualTo(90);
        assertThat(call(put("/api/v1/me/study-settings").contentType(MediaType.APPLICATION_JSON)
                .content("{\"dailyMinutes\":5}")).getResponse().getStatus()).isEqualTo(400);
        assertThat((Integer) read(as("/api/v1/me/study-plan"), "$.dailyMinutes")).isEqualTo(90);
    }

    @Test
    void openOaDeadlinesSetTheHorizon() throws Exception {
        application("Acme", "oa", today().plusDays(3));
        application("Initech", "rejected", today().plusDays(10)); // closed: ignored
        application("Hooli", "applied", today().minusDays(1)); // past: ignored
        MvcResult r = as("/api/v1/me/study-plan");
        assertThat(r.getResponse().getStatus()).isEqualTo(200);
        assertThat((String) read(r, "$.until")).isEqualTo(today().plusDays(2).toString());
        assertThat((List<String>) read(r, "$.deadlines[*].company")).containsExactly("Acme");
        assertThat((List<?>) read(r, "$.days")).hasSize(3);
        List<Integer> minutes = read(r, "$.days[*].minutes");
        assertThat(minutes).allSatisfy(m -> assertThat(m).isBetween(0, 60)); // 0 once the test bank runs out
        assertThat(minutes.getFirst()).isPositive();
        assertThat((List<String>) read(r, "$.days[0].items[?(@.kind == 'new')].forCompanies[0]"))
                .isNotEmpty().allSatisfy(c -> assertThat(c).isEqualTo("Acme"));
        assertThat((Boolean) read(r, "$.uniformTopics")).isTrue();
    }

    @Test
    void solvedProblemsLeaveThePlanAndDueReviewsComeFirst() throws Exception {
        String slug = problem("manual", "easy", "tries");
        long sub = jdbc.sql("""
                        INSERT INTO practice.submissions (user_id, problem_id, language, source, status, verdict,
                            finished_at, created_at)
                        VALUES (?, ?, 'cpp', 'x', 'done', 'AC', now(), now()) RETURNING id""")
                .params(user, id(slug)).query(Long.class).single();
        assertThat(plannedSlugs(as("/api/v1/me/study-plan?days=28")).stream().filter(slug::equals)).isEmpty();

        mastery.rate(sub);
        jdbc.sql("UPDATE practice.problem_progress SET due_on = ? WHERE user_id = ?")
                .params(today().minusDays(2), user).update();
        MvcResult r = as("/api/v1/me/study-plan");
        Map<String, Object> first = read(r, "$.days[0].items[0]");
        assertThat(first.get("kind")).isEqualTo("review");
        assertThat(first.get("slug")).isEqualTo(slug);
        assertThat(first.get("dueOn")).isEqualTo(today().minusDays(2).toString());
        assertThat((Integer) read(r, "$.reviews")).isGreaterThanOrEqualTo(1);
    }

    @Test
    void externalProblemsAreMarkedDoneByHand() throws Exception {
        String ext = problem("external", "easy", "math");
        String judged = problem("manual", "easy", "math");
        assertThat(call(put("/api/v1/me/problems/" + ext + "/done")).getResponse().getStatus()).isEqualTo(204);
        assertThat(call(put("/api/v1/me/problems/" + ext + "/done")).getResponse().getStatus()).isEqualTo(204);
        assertThat(call(put("/api/v1/me/problems/" + judged + "/done")).getResponse().getStatus()).isEqualTo(400);
        assertThat(call(put("/api/v1/me/problems/nope-" + ext + "/done")).getResponse().getStatus()).isEqualTo(404);

        assertThat((String) read(as("/api/v1/problems/" + ext), "$.status")).isEqualTo("solved");
        assertThat(plannedSlugs(as("/api/v1/me/study-plan?days=28"))).doesNotContain(ext);
        Map<String, Object> g = jdbc.sql("SELECT * FROM practice.problem_progress WHERE user_id = ?")
                .param(user).query().singleRow();
        assertThat(g.get("self_reported")).isEqualTo(true);
        assertThat(g.get("due_on")).isNull(); // no reviews for self-reported problems
        assertThat(jdbc.sql("SELECT count(*) FROM practice.mastery WHERE user_id = ?").param(user)
                .query(Integer.class).single()).isZero(); // and no rating

        assertThat(call(delete("/api/v1/me/problems/" + ext + "/done")).getResponse().getStatus()).isEqualTo(204);
        assertThat((Object) read(as("/api/v1/problems/" + ext), "$.status")).isNull();
    }

    @Test
    void plansArePrivateAndSettingsExported() throws Exception {
        assertThat(mvc.perform(get("/api/v1/me/study-plan")).andReturn().getResponse().getStatus()).isEqualTo(401);
        call(put("/api/v1/me/study-settings").contentType(MediaType.APPLICATION_JSON).content("{\"dailyMinutes\":45}"));
        application("Acme", "oa", today().plusDays(5));
        String other = signUp();
        MvcResult theirs = mvc.perform(get("/api/v1/me/study-plan").header("Authorization", "Bearer " + other))
                .andReturn();
        assertThat((List<?>) read(theirs, "$.deadlines")).isEmpty();
        assertThat((Integer) read(theirs, "$.dailyMinutes")).isEqualTo(60);
        assertThat((Integer) read(as("/api/v1/me/export"), "$.studySettings[0].daily_minutes")).isEqualTo(45);
    }
}

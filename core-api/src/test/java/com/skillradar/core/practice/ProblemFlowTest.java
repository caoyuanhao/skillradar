package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;

import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Public problem bank with per-user progress. */
class ProblemFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    String marker; // unique title prefix, so other test classes' problems do not interfere
    long easy;
    long hard;
    long external;

    @BeforeEach
    void bank() {
        marker = "zq" + UUID.randomUUID().toString().substring(0, 6);
        easy = problem(marker + " Alpha", "easy", "{stack,strings}", "manual", "published");
        hard = problem(marker + " Beta", "hard", "{heap}", "manual", "published");
        external = problem(marker + " Gamma", "medium", "{graphs,bfs}", "external", "published");
        problem(marker + " Draft", "easy", "{stack}", "manual", "draft");
        for (int i = 1; i <= 3; i++) {
            jdbc.sql("INSERT INTO practice.test_cases (problem_id, ordinal, input, expected, is_sample) VALUES (?, ?, ?, ?, ?)")
                    .params(easy, i, "in" + i, "out" + i, i == 1).update();
        }
    }

    private long problem(String title, String difficulty, String tags, String origin, String status) {
        String slug = title.toLowerCase().replace(' ', '-');
        return jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, statement, difficulty, tags, origin, external_url,
                            source_label, status, checker)
                        VALUES (?, ?, 'Do the thing.', ?, ?::text[], ?, ?, ?, ?, '{"mode":"lines"}') RETURNING id""")
                .params(slug, title, difficulty, tags, origin,
                        "external".equals(origin) ? "https://example.com/" + slug : null,
                        "external".equals(origin) ? "Site 7" : null, status)
                .query(Long.class).single();
    }

    private MvcResult call(MockHttpServletRequestBuilder b, String token) throws Exception {
        if (token != null) {
            b = b.header("Authorization", "Bearer " + token);
        }
        return mvc.perform(b).andReturn();
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    private List<Map<String, Object>> items(String query, String token) throws Exception {
        MvcResult r = call(get("/api/v1/problems?q=" + marker + query), token);
        assertThat(r.getResponse().getStatus()).isEqualTo(200);
        return read(r, "$.items");
    }

    @Test
    void anonymousListingAndFilters() throws Exception {
        List<Map<String, Object>> all = items("", null);
        // Published only; judged problems first, then by difficulty.
        assertThat(all).extracting(m -> m.get("title"))
                .containsExactly(marker + " Alpha", marker + " Beta", marker + " Gamma");
        assertThat(all.getFirst().get("tags")).isEqualTo(List.of("stack", "strings"));
        assertThat(all.getFirst().get("status")).isNull();
        assertThat(all.get(2)).containsEntry("judgeable", false).containsEntry("sourceLabel", "Site 7");

        assertThat(items("&difficulty=hard", null)).extracting(m -> m.get("id")).containsExactly((int) hard);
        assertThat(items("&tag=bfs", null)).extracting(m -> m.get("id")).containsExactly((int) external);
        assertThat(items("&kind=practice", null)).hasSize(2);
        assertThat(items("&kind=external", null)).hasSize(1);

        MvcResult page = call(get("/api/v1/problems?q=" + marker + "&size=2&page=1"), null);
        assertThat((Integer) read(page, "$.total")).isEqualTo(3);
        assertThat((List<?>) read(page, "$.items")).hasSize(1);

        assertThat(call(get("/api/v1/problems?difficulty=impossible"), null).getResponse().getStatus()).isEqualTo(400);
        assertThat(call(get("/api/v1/problems?q=%25"), null).getResponse().getStatus()).isEqualTo(200);
    }

    @Test
    void detailShowsSamplesButNotHiddenTests() throws Exception {
        MvcResult r = call(get("/api/v1/problems/" + marker + "-alpha"), null);
        assertThat(r.getResponse().getStatus()).isEqualTo(200);
        assertThat((String) read(r, "$.statement")).isEqualTo("Do the thing.");
        assertThat((List<?>) read(r, "$.samples")).hasSize(1);
        assertThat((String) read(r, "$.samples[0].output")).isEqualTo("out1");
        assertThat((Integer) read(r, "$.hiddenTests")).isEqualTo(2);
        assertThat((String) read(r, "$.checker")).isEqualTo("lines");
        assertThat((List<?>) read(r, "$.languages")).hasSize(3);
        assertThat(r.getResponse().getContentAsString()).doesNotContain("out2", "in3");

        MvcResult ext = call(get("/api/v1/problems/" + marker + "-gamma"), null);
        assertThat((Boolean) read(ext, "$.judgeable")).isFalse();
        assertThat((String) read(ext, "$.statement")).isNull();
        assertThat((String) read(ext, "$.externalUrl")).startsWith("https://example.com/");

        assertThat(call(get("/api/v1/problems/" + marker + "-draft"), null).getResponse().getStatus()).isEqualTo(404);
        assertThat(call(get("/api/v1/problems/no-such-problem"), null).getResponse().getStatus()).isEqualTo(404);
    }

    @Test
    void signedInUsersSeeTheirProgress() throws Exception {
        String token = signUp();
        long user = jdbc.sql("SELECT max(id) FROM core.users").query(Long.class).single();
        jdbc.sql("INSERT INTO practice.submissions (user_id, problem_id, language, source, status, verdict) VALUES (?, ?, 'cpp', 'x', 'done', 'WA'), (?, ?, 'cpp', 'y', 'done', 'AC')")
                .params(user, easy, user, easy).update();
        jdbc.sql("INSERT INTO practice.submissions (user_id, problem_id, language, source, status, verdict) VALUES (?, ?, 'cpp', 'z', 'done', 'TLE')")
                .params(user, hard).update();

        List<Map<String, Object>> all = items("", token);
        assertThat(all).extracting(m -> m.get("status")).containsExactly("solved", "attempted", null);
        assertThat(items("&status=todo", token)).extracting(m -> m.get("id")).containsExactly((int) external);
        assertThat(items("&status=solved", token)).extracting(m -> m.get("id")).containsExactly((int) easy);

        MvcResult d = call(get("/api/v1/problems/" + marker + "-alpha"), token);
        assertThat((String) read(d, "$.status")).isEqualTo("solved");
        assertThat((List<?>) read(d, "$.recentSubmissions")).hasSize(2);

        // Someone else's progress is not mixed in.
        assertThat(items("", signUp())).extracting(m -> m.get("status")).containsOnlyNulls();
        // A bad token is rejected even on public endpoints.
        assertThat(call(get("/api/v1/problems"), "not-a-jwt").getResponse().getStatus()).isEqualTo(401);
    }

    @Test
    void tagsCountPublishedProblems() throws Exception {
        List<Map<String, Object>> tags = read(call(get("/api/v1/problem-tags"), null), "$");
        assertThat(tags).hasSizeGreaterThanOrEqualTo(26);
        assertThat(tags.getFirst()).containsEntry("slug", "arrays-hashing");
        Map<String, Object> heap = tags.stream().filter(t -> "heap".equals(t.get("slug"))).findFirst().orElseThrow();
        assertThat((Integer) heap.get("problems")).isGreaterThanOrEqualTo(1);
    }
}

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

    private void unitTested(long problem) {
        jdbc.sql("INSERT INTO practice.unit_tests (problem_id, language, starter, tests) VALUES (?, 'python', ?, ?)")
                .params(problem, "def f(x):\n    raise NotImplementedError\n", "import unittest  # the answer is 42")
                .update();
        jdbc.sql("UPDATE practice.test_cases SET input = 'Test.test_' || input, expected = '' WHERE problem_id = ?")
                .param(problem).update();
    }

    @Test
    void unitTestedProblemsComeWithStarterCode() throws Exception {
        unitTested(easy);
        MvcResult r = call(get("/api/v1/problems/" + marker + "-alpha"), null);
        assertThat((String) read(r, "$.starter")).startsWith("def f(x):");
        assertThat((List<?>) read(r, "$.samples")).isEmpty();
        assertThat((List<String>) read(r, "$.visibleTests")).containsExactly("Test.test_in1");
        assertThat((Integer) read(r, "$.hiddenTests")).isEqualTo(2);
        assertThat((List<String>) read(r, "$.languages[*].id")).containsExactly("python");
        // Neither the test file nor the names of the hidden tests.
        assertThat(r.getResponse().getContentAsString()).doesNotContain("42", "test_in2");

        MvcResult ordinary = call(get("/api/v1/problems/" + marker + "-beta"), null);
        assertThat((String) read(ordinary, "$.starter")).isNull();
        assertThat((List<?>) read(ordinary, "$.visibleTests")).isEmpty();
    }

    @Test
    void companiesLabelAndFilterProblems() throws Exception {
        String acme = marker + " Acme";
        jdbc.sql("INSERT INTO practice.problem_companies (problem_id, company) VALUES (?, ?), (?, ?), (?, ?)")
                .params(easy, acme, easy, "Beta Bank", hard, acme + ", Inc.").update();
        assertThat(items("", null)).extracting(m -> m.get("companies"))
                .containsExactly(List.of("Beta Bank", acme), List.of(acme + ", Inc."), List.of());

        // One company however it is spelled; the draft and unlabelled problems are not counted.
        List<Map<String, Object>> all = read(call(get("/api/v1/problem-companies"), null), "$");
        assertThat(all).filteredOn(c -> ((String) c.get("name")).startsWith(marker))
                .extracting(c -> c.get("problems")).containsExactly(2);
        MvcResult r = call(get("/api/v1/problems").param("company", acme.toUpperCase()), null);
        assertThat((List<?>) read(r, "$.items[*].id")).hasSize(2);
        assertThat(items("&company=Beta Bank", null)).extracting(m -> m.get("id")).containsExactly((int) easy);
        assertThat(items("&company=Nobody", null)).isEmpty();
        assertThat(items("&company= ", null)).hasSize(3);

        MvcResult d = call(get("/api/v1/problems/" + marker + "-alpha"), null);
        assertThat((List<String>) read(d, "$.companies")).containsExactly("Beta Bank", acme);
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

    private int status(String url, String token) throws Exception {
        return call(get(url), token).getResponse().getStatus();
    }

    @Test
    void rejectsBadFiltersAndClampsPaging() throws Exception {
        assertThat(status("/api/v1/problems?kind=forum", null)).isEqualTo(400);
        String token = signUp();
        assertThat(status("/api/v1/problems?status=mastered", token)).isEqualTo(400);
        // Without a user there is no progress to filter on: ignored, not an error.
        assertThat(status("/api/v1/problems?status=mastered", null)).isEqualTo(200);

        // Absurd page numbers must not overflow the offset into an SQL error.
        MvcResult far = call(get("/api/v1/problems?page=2147483647&size=100"), null);
        assertThat(far.getResponse().getStatus()).isEqualTo(200);
        assertThat((List<?>) read(far, "$.items")).isEmpty();

        MvcResult neg = call(get("/api/v1/problems?q=" + marker + "&page=-5&size=0"), null);
        assertThat((Integer) read(neg, "$.page")).isZero();
        assertThat((Integer) read(neg, "$.size")).isEqualTo(1);
        assertThat((List<?>) read(neg, "$.items")).hasSize(1);
        assertThat((Integer) read(call(get("/api/v1/problems?size=100000"), null), "$.size")).isEqualTo(100);
        assertThat(status("/api/v1/problems?page=abc", null)).isEqualTo(400);
    }

    @Test
    void pagesDoNotOverlapOrSkip() throws Exception {
        // Same difficulty and title prefix: the order must still be total.
        for (int i = 0; i < 5; i++) {
            problemSlug(marker + "-same-" + i, marker + " Same");
        }
        java.util.Set<Object> seen = new java.util.HashSet<>();
        int total = 0;
        for (int page = 0; page < 8; page++) {
            List<Map<String, Object>> items = read(
                    call(get("/api/v1/problems?q=" + marker + "&size=1&page=" + page), null), "$.items");
            total += items.size();
            items.forEach(m -> seen.add(m.get("id")));
        }
        assertThat(total).isEqualTo(8);
        assertThat(seen).hasSize(8);
    }

    private long problemSlug(String slug, String title) {
        return jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, statement, difficulty, tags, origin, status, checker)
                        VALUES (?, ?, 'x', 'easy', '{}', 'manual', 'published', '{}') RETURNING id""")
                .params(slug, title).query(Long.class).single();
    }

    private List<Object> search(String q) throws Exception {
        MvcResult r = call(get("/api/v1/problems").param("q", q), null);
        assertThat(r.getResponse().getStatus()).isEqualTo(200);
        List<Map<String, Object>> items = read(r, "$.items");
        return items.stream().map(m -> m.get("title")).toList();
    }

    @Test
    void searchTreatsWildcardsLiterallyAndIgnoresCase() throws Exception {
        problemSlug(marker + "-pct", marker + " 50% off");
        problemSlug(marker + "-us", marker + " snake_case");
        // '%' and '_' are literal characters, not patterns
        assertThat(search(marker + " 50% off")).containsExactly(marker + " 50% off");
        assertThat(search(marker + "%")).isEmpty();
        assertThat(search(marker + " snake_c")).containsExactly(marker + " snake_case");
        assertThat(search(marker + " snake_")).hasSize(1);
        assertThat(search(marker + "_")).isEmpty();
        assertThat(search(marker + "\\")).isEmpty();
        // case-insensitive, also on the slug; surrounding spaces ignored
        assertThat(search("  " + marker.toUpperCase() + " ALPHA ")).containsExactly(marker + " Alpha");
        assertThat(search(marker + "-us")).hasSize(1);
    }

    @Test
    void detailShowsOnlyMyOwnSubmissions() throws Exception {
        String me = signUp();
        long other = jdbc.sql("SELECT max(id) FROM core.users").query(Long.class).single();
        String mine = signUp();
        long myId = jdbc.sql("SELECT max(id) FROM core.users").query(Long.class).single();
        jdbc.sql("INSERT INTO practice.submissions (user_id, problem_id, language, source, status, verdict) VALUES (?, ?, 'cpp', 'theirs', 'done', 'AC')")
                .params(other, easy).update();
        jdbc.sql("INSERT INTO practice.submissions (user_id, problem_id, language, source, status, verdict) VALUES (?, ?, 'cpp', 'mine', 'done', 'WA')")
                .params(myId, easy).update();
        MvcResult d = call(get("/api/v1/problems/" + marker + "-alpha"), mine);
        assertThat((List<?>) read(d, "$.recentSubmissions")).hasSize(1);
        assertThat((String) read(d, "$.status")).isEqualTo("attempted");
        assertThat(d.getResponse().getContentAsString()).doesNotContain("theirs", "\"source\"");
        assertThat((String) read(call(get("/api/v1/problems/" + marker + "-alpha"), me), "$.status")).isEqualTo("solved");
        assertThat((List<?>) read(call(get("/api/v1/problems/" + marker + "-alpha"), null), "$.recentSubmissions")).isEmpty();
    }
}

package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

import java.util.List;
import java.util.UUID;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Users' history outlives the problems it points at: problems are retired, not deleted. */
class ProblemRetentionTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    private String slug;

    /** Without a topic: it stays published, and must never be picked for another test's exam or plan. */
    private long problem() {
        slug = "keep-" + UUID.randomUUID().toString().substring(0, 8);
        long id = jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, difficulty, tags, origin, status)
                        VALUES (?, 'Retention test', 'easy', '{}', 'manual', 'published') RETURNING id""")
                .param(slug).query(Long.class).single();
        jdbc.sql("INSERT INTO practice.test_cases (problem_id, ordinal, input, expected, is_sample) VALUES (?, 1, '1', '1', true)")
                .param(id).update();
        return id;
    }

    private MvcResult call(String token, MockHttpServletRequestBuilder req) throws Exception {
        return mvc.perform(req.header("Authorization", "Bearer " + token)).andReturn();
    }

    private MvcResult submit(String token, long problem) throws Exception {
        return call(token, post("/api/v1/submissions").contentType(MediaType.APPLICATION_JSON).content(
                "{\"problemId\":%d,\"language\":\"python\",\"source\":\"print(1)\"}".formatted(problem)));
    }

    private void delete(long problem) {
        jdbc.sql("DELETE FROM practice.problems WHERE id = ?").param(problem).update();
    }

    @Test
    void aProblemSomeoneSubmittedToCannotBeDeleted() throws Exception {
        long p = problem();
        assertThat(submit(signUp(), p).getResponse().getStatus()).isEqualTo(202);
        assertThatThrownBy(() -> delete(p)).isInstanceOf(DataIntegrityViolationException.class);
        assertThat(jdbc.sql("SELECT count(*) FROM practice.submissions WHERE problem_id = ?").param(p)
                .query(Integer.class).single()).isEqualTo(1);
    }

    @Test
    void anUnusedProblemIsDeletedWithItsTests() {
        long p = problem();
        delete(p);
        assertThat(jdbc.sql("SELECT count(*) FROM practice.test_cases WHERE problem_id = ?").param(p)
                .query(Integer.class).single()).isZero();
    }

    @Test
    void aRetiredProblemLeavesTheBankButStaysReadable() throws Exception {
        String token = signUp();
        long p = problem();
        submit(token, p);
        jdbc.sql("UPDATE practice.problems SET status = 'retired' WHERE id = ?").param(p).update();

        List<String> bank = JsonPath.read(call(token, get("/api/v1/problems").param("q", "Retention test")
                .param("size", "100")).getResponse().getContentAsString(), "$.items[*].slug");
        assertThat(bank).doesNotContain(slug);

        MvcResult page = call(token, get("/api/v1/problems/" + slug));
        assertThat(page.getResponse().getStatus()).isEqualTo(200);
        String body = page.getResponse().getContentAsString();
        assertThat((Boolean) JsonPath.read(body, "$.retired")).isTrue();
        assertThat((List<?>) JsonPath.read(body, "$.recentSubmissions")).hasSize(1);

        assertThat(submit(token, p).getResponse().getStatus()).isBetween(400, 499);
    }
}

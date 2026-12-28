package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.within;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

import java.sql.Timestamp;
import java.time.LocalDate;
import java.time.YearMonth;
import java.time.ZoneOffset;
import java.util.List;
import java.util.UUID;

import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Company OA profiles: the index, user reports, and their effect on plans and mock exams. */
class OaProfileFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    String token;

    @BeforeEach
    void index() throws Exception {
        token = signUp();
        jdbc.sql("""
                        INSERT INTO practice.oa_index (source, source_url, license, as_of, prior_strength,
                            design_share, prior, children)
                        VALUES ('Test index', 'https://example.com', 'CC BY 4.0', '2026-12-28', 10, 0.05,
                            '{"strings": 0.4, "graphs": 0.1, "union-find": 0.01, "tries": 0.01}',
                            '{"bfs": {"parent": "graphs", "share": 0.5}}')""").update();
        jdbc.sql("""
                        INSERT INTO practice.oa_index_companies VALUES
                            (practice.company_key('Graph Co'), 'Graph Co', 32, 30, 30, 0, '{"graphs": 30}',
                             '{"medium": 30}', '{"algorithm": 30, "sql": 2}', '2026-11'),
                            (practice.company_key('Quiet Co'), 'Quiet Co', 1, 0, 0, 0, '{}', '{}', '{"sql": 1}', NULL)
                        """).update();
    }

    @AfterEach
    void clean() { // the database is shared, and other tests expect no index
        jdbc.sql("DELETE FROM practice.oa_index").update();
        jdbc.sql("DELETE FROM practice.oa_index_companies").update();
        jdbc.sql("DELETE FROM practice.oa_reports").update();
    }

    private MvcResult call(String tok, MockHttpServletRequestBuilder req) throws Exception {
        return mvc.perform(req.header("Authorization", "Bearer " + tok)).andReturn();
    }

    private MvcResult report(String tok, String json) throws Exception {
        return call(tok, post("/api/v1/me/oa-reports").contentType(MediaType.APPLICATION_JSON).content(json));
    }

    private MvcResult profile(String company) throws Exception {
        return call(token, get("/api/v1/oa/profile").param("company", company));
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    private static double share(MvcResult r, String tag) throws Exception {
        return ((List<Number>) read(r, "$.topics[?(@.tag == '" + tag + "')].share")).getFirst().doubleValue();
    }

    private static int status(MvcResult r) {
        return r.getResponse().getStatus();
    }

    @ParameterizedTest
    @CsvSource(delimiter = '|', value = {"Graph Co|graphco", "'  GRAPH-CO, Inc. '|graphco", "Scale AI|scaleai",
        "C3.ai|c3ai", "Incorta|incorta", "字节跳动|字节跳动"})
    void companyKeys(String name, String key) {
        assertThat(jdbc.sql("SELECT practice.company_key(?)").param(name).query(String.class).single()).isEqualTo(key);
    }

    @Test
    void profileMixesTheIndexWithAllOas() throws Exception {
        MvcResult r = profile("graph co, inc.");
        assertThat(status(r)).isEqualTo(200);
        assertThat((String) read(r, "$.company")).isEqualTo("Graph Co");
        assertThat((Integer) read(r, "$.labelled")).isEqualTo(30);
        assertThat((String) read(r, "$.topics[0].tag")).isEqualTo("graphs");
        // (30 + 10·0.1) / 40, times 1 − 10·0.05 / 40
        assertThat(share(r, "graphs")).isEqualTo(31.0 / 40 * (1 - 0.5 / 40), within(1e-9));
        assertThat((List<?>) read(r, "$.topics")).hasSize(26);
        assertThat((String) read(r, "$.source.license")).isEqualTo("CC BY 4.0");
        assertThat(r.getResponse().getContentAsString()).doesNotContain("weights");

        MvcResult unknown = profile("Nobody Ever Heard Of");
        assertThat((Boolean) read(unknown, "$.known")).isFalse();
        assertThat((String) read(unknown, "$.topics[0].tag")).isEqualTo("strings");
    }

    @Test
    void companiesAreSearchable() throws Exception {
        MvcResult r = call(token, get("/api/v1/oa/companies").param("q", "co"));
        assertThat((List<String>) read(r, "$[*].name")).containsExactly("Graph Co", "Quiet Co");
        assertThat((List<?>) read(call(token, get("/api/v1/oa/companies").param("q", "%")), "$")).isEmpty();
        assertThat(mvc.perform(get("/api/v1/oa/companies")).andReturn().getResponse().getStatus()).isEqualTo(401);
    }

    @Test
    void reportsFeedTheProfileAndStayPrivate() throws Exception {
        String month = YearMonth.now(ZoneOffset.UTC).toString();
        MvcResult mine = report(token, """
                {"company": "Quiet Co", "takenOn": "%s", "platform": "codesignal", "minutes": 70,
                 "questions": [{"topics": ["bfs"], "difficulty": "medium"}, {"topics": [], "difficulty": null}]}"""
                .formatted(month));
        assertThat(status(mine)).isEqualTo(201);
        assertThat((String) read(mine, "$.takenOn")).isEqualTo(month);

        String other = signUp();
        MvcResult r = call(other, get("/api/v1/oa/profile").param("company", "quiet co"));
        assertThat((Integer) read(r, "$.reports")).isEqualTo(1);
        assertThat((Integer) read(r, "$.labelled")).isEqualTo(1);
        assertThat((Integer) read(r, "$.minutes")).isEqualTo(70);
        assertThat((Integer) read(r, "$.questions")).isEqualTo(2);
        assertThat((Integer) read(r, "$.platforms.codesignal")).isEqualTo(1);
        assertThat(share(r, "graphs")).isGreaterThan(share(profile("Nobody"), "graphs"));

        // one report per company and month, and only the author sees or deletes it
        assertThat(status(report(token, """
                {"company": "QUIET CO", "takenOn": "%s", "questions": [{"topics": []}]}""".formatted(month))))
                .isEqualTo(409);
        assertThat((List<?>) read(call(other, get("/api/v1/me/oa-reports")), "$")).isEmpty();
        int id = read(mine, "$.id");
        assertThat(status(call(other, delete("/api/v1/me/oa-reports/" + id)))).isEqualTo(404);
        assertThat((String) read(call(token, get("/api/v1/me/export")), "$.oaReports[0].company")).isEqualTo("Quiet Co");
        assertThat(status(call(token, delete("/api/v1/me/oa-reports/" + id)))).isEqualTo(204);
        assertThat((Integer) read(profile("Quiet Co"), "$.reports")).isZero();
    }

    @Test
    void aReportersCompanyNameIsNotShownToOthers() throws Exception {
        report(token, """
                {"company": "Zed-Labs", "takenOn": "2026-01", "questions": [{"topics": ["tries"]}]}""");
        String other = signUp();
        MvcResult r = call(other, get("/api/v1/oa/profile").param("company", "zedlabs"));
        assertThat((Integer) read(r, "$.reports")).isEqualTo(1);
        assertThat((String) read(r, "$.company")).isEqualTo("zedlabs"); // what they typed
        assertThat((List<?>) read(call(other, get("/api/v1/oa/companies").param("q", "zed")), "$")).isEmpty();
    }

    @ParameterizedTest
    @ValueSource(strings = {
        "{\"takenOn\": \"2026-01\", \"questions\": [{\"topics\": []}]}",
        "{\"company\": \"A\", \"questions\": [{\"topics\": []}]}",
        "{\"company\": \"A\", \"takenOn\": \"January\", \"questions\": [{\"topics\": []}]}",
        "{\"company\": \"A\", \"takenOn\": \"2999-01\", \"questions\": [{\"topics\": []}]}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"questions\": []}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"questions\": [null]}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"questions\": [{\"topics\": [\"Given an array...\"]}]}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"questions\": [{\"topics\": [null]}]}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"questions\": [{\"topics\": [], \"difficulty\": \"brutal\"}]}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"platform\": \"my notes\", \"questions\": [{\"topics\": []}]}",
        "{\"company\": \"A\", \"takenOn\": \"2026-01\", \"minutes\": 5, \"questions\": [{\"topics\": []}]}",
    })
    void onlyLabelsAreAccepted(String json) throws Exception {
        assertThat(status(report(token, json))).isEqualTo(400);
        assertThat((List<?>) read(call(token, get("/api/v1/me/oa-reports")), "$")).isEmpty();
    }

    private long problem(String difficulty, String tag) {
        String slug = "o-" + UUID.randomUUID().toString().substring(0, 8);
        long id = jdbc.sql("""
                        INSERT INTO practice.problems (slug, title, difficulty, tags, origin, status)
                        VALUES (?, 'OA test', ?, ?, 'manual', 'published') RETURNING id""")
                .params(slug, difficulty, new String[] {tag}).query(Long.class).single();
        jdbc.sql("INSERT INTO practice.test_cases (problem_id, ordinal, input, expected, is_sample) VALUES (?, 1, '1', '1', true)")
                .param(id).update();
        return id;
    }

    @Test
    void plansAndMockExamsFollowTheCompany() throws Exception {
        long user = MasteryFlowTest.subject(token);
        problem("medium", "graphs");
        problem("medium", "strings");
        jdbc.sql("""
                        INSERT INTO core.applications (user_id, company, title, status, oa_deadline)
                        VALUES (?, 'Graph Co', 'SWE', 'oa', ?)""")
                .params(user, Timestamp.from(LocalDate.now(ZoneOffset.UTC).plusDays(2).atTime(12, 0)
                        .toInstant(ZoneOffset.UTC))).update();
        MvcResult plan = call(token, get("/api/v1/me/study-plan"));
        assertThat((Boolean) read(plan, "$.uniformTopics")).isFalse();
        assertThat((String) read(plan, "$.oaBasis[0].company")).isEqualTo("Graph Co");
        assertThat((Integer) read(plan, "$.oaBasis[0].labelled")).isEqualTo(30);
        assertThat((String) read(plan, "$.days[0].items[0].tags[0]")).isEqualTo("graphs");

        MvcResult exam = call(token, post("/api/v1/mock-exams").contentType(MediaType.APPLICATION_JSON)
                .content("{\"questions\": 1, \"minutes\": 30, \"company\": \"Graph Co\"}"));
        assertThat(status(exam)).isEqualTo(201);
        assertThat((String) read(exam, "$.company")).isEqualTo("Graph Co");
        assertThat((String) read(exam, "$.problems[0].tags[0]")).isEqualTo("graphs");
        assertThat((String) read(call(token, get("/api/v1/mock-exams")), "$[0].company")).isEqualTo("Graph Co");
    }

    @Test
    void withoutAnIndexThereIsNoProfile() throws Exception {
        jdbc.sql("DELETE FROM practice.oa_index").update();
        assertThat(status(profile("Graph Co"))).isEqualTo(404);
        MvcResult exam = call(token, post("/api/v1/mock-exams").contentType(MediaType.APPLICATION_JSON)
                .content("{\"questions\": 1, \"minutes\": 30, \"company\": \"Graph Co\"}"));
        assertThat(status(exam)).isIn(201, 409); // composed as without a company (409: bank empty)
    }
}

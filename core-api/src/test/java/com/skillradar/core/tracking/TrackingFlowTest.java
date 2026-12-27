package com.skillradar.core.tracking;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.patch;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.util.List;
import java.util.concurrent.ThreadLocalRandom;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Watchlist and application board against the ingestion stub tables. */
class TrackingFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    String token;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
    }

    private MockHttpServletRequestBuilder auth(MockHttpServletRequestBuilder b) {
        return b.header("Authorization", "Bearer " + token);
    }

    private MvcResult send(MockHttpServletRequestBuilder b, String json) throws Exception {
        return mvc.perform(auth(b).contentType(MediaType.APPLICATION_JSON).content(json)).andReturn();
    }

    private static <T> T read(MvcResult r, String path) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), path);
    }

    /** A fresh posting (unique ids) whose JD can be changed without affecting other tests. */
    private long newJob() {
        long id = ThreadLocalRandom.current().nextLong(1_000, 1_000_000_000);
        jdbc.sql("INSERT INTO ingestion.jobs (id, company_id, title, status, current_version) VALUES (?, 3, 'Backend Engineer', 'OPEN', 1)")
                .param(id).update();
        jdbc.sql("INSERT INTO ingestion.job_versions (id, job_id, version_no, title, description_text) VALUES (?, ?, 1, 'Backend Engineer', 'Original JD: Java and SQL.')")
                .params(id * 10, id).update();
        return id;
    }

    private void editJob(long id) {
        jdbc.sql("INSERT INTO ingestion.job_versions (id, job_id, version_no, title, description_text) VALUES (?, ?, 2, 'Backend Engineer', 'Edited JD: Java, SQL and Kafka.')")
                .params(id * 10 + 1, id).update();
        jdbc.sql("UPDATE ingestion.jobs SET current_version = 2 WHERE id = ?").param(id).update();
    }

    @Test
    void searchesTrackedPostings() throws Exception {
        mvc.perform(auth(get("/api/v1/jobs").param("q", "acme engineer")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value(10))
                .andExpect(jsonPath("$[0].company").value("Acme Robotics"));
        mvc.perform(auth(get("/api/v1/jobs").param("q", "data engineer")))
                .andExpect(jsonPath("$.length()").value(0)); // closed postings hidden by default
        mvc.perform(auth(get("/api/v1/jobs").param("q", "data engineer").param("openOnly", "false")))
                .andExpect(jsonPath("$[0].status").value("CLOSED"));
        mvc.perform(auth(get("/api/v1/companies").param("q", "acme")))
                .andExpect(jsonPath("$[0].openJobs").value(2));
    }

    @Test
    void watchlistIsIdempotentAndPrivate() throws Exception {
        MvcResult first = send(post("/api/v1/watchlist"), "{\"targetType\":\"job\",\"targetId\":10}");
        assertThat(first.getResponse().getStatus()).isEqualTo(201);
        MvcResult again = send(post("/api/v1/watchlist"), "{\"targetType\":\"job\",\"targetId\":10}");
        assertThat(again.getResponse().getStatus()).isEqualTo(200);
        assertThat((Integer) read(again, "$.id")).isEqualTo(read(first, "$.id"));
        assertThat((String) read(first, "$.company")).isEqualTo("Acme Robotics");

        MvcResult company = send(post("/api/v1/watchlist"), "{\"targetType\":\"company\",\"targetId\":1}");
        assertThat((Integer) read(company, "$.openJobs")).isEqualTo(2);
        assertThat(send(post("/api/v1/watchlist"), "{\"targetType\":\"job\",\"targetId\":999999}").getResponse()
                .getStatus()).isEqualTo(404);
        assertThat(send(post("/api/v1/watchlist"), "{\"targetType\":\"team\",\"targetId\":1}").getResponse()
                .getStatus()).isEqualTo(400);

        int id = read(first, "$.id");
        String other = signUp();
        mvc.perform(delete("/api/v1/watchlist/" + id).header("Authorization", "Bearer " + other))
                .andExpect(status().isNotFound());
        mvc.perform(auth(delete("/api/v1/watchlist/" + id))).andExpect(status().isNoContent());
        mvc.perform(auth(get("/api/v1/watchlist"))).andExpect(jsonPath("$.length()").value(1));
    }

    @Test
    void applyingSnapshotsTheJdOnce() throws Exception {
        long job = newJob();
        MvcResult created = send(post("/api/v1/applications"), "{\"jobId\":" + job + "}");
        assertThat(created.getResponse().getStatus()).isEqualTo(201);
        int id = read(created, "$.id");
        assertThat((String) read(created, "$.status")).isEqualTo("wishlist");
        assertThat((Object) read(created, "$.appliedAt")).isNull();
        assertThat((Object) read(created, "$.jdChanged")).isNull(); // no snapshot yet

        MvcResult applied = send(patch("/api/v1/applications/" + id), "{\"status\":\"applied\",\"notes\":\"referral\"}");
        assertThat((String) read(applied, "$.status")).isEqualTo("applied");
        assertThat((Object) read(applied, "$.appliedAt")).isNotNull();
        assertThat((Boolean) read(applied, "$.jdChanged")).isFalse();

        editJob(job); // the company edits the posting after the user applied
        send(patch("/api/v1/applications/" + id), "{\"status\":\"oa\"}");
        MvcResult detail = mvc.perform(auth(get("/api/v1/applications/" + id))).andReturn();
        assertThat((String) read(detail, "$.jdSnapshot")).isEqualTo("Original JD: Java and SQL.");
        assertThat((Boolean) read(detail, "$.application.jdChanged")).isTrue();
        assertThat((String) read(detail, "$.application.notes")).isEqualTo("referral");
        List<String> steps = read(detail, "$.events[*].toStatus");
        assertThat(steps).containsExactly("wishlist", "applied", "oa");
    }

    @Test
    void oneApplicationPerPosting() throws Exception {
        long job = newJob();
        int id = read(send(post("/api/v1/applications"), "{\"jobId\":" + job + "}"), "$.id");
        MvcResult dup = send(post("/api/v1/applications"), "{\"jobId\":" + job + ",\"status\":\"applied\"}");
        assertThat(dup.getResponse().getStatus()).isEqualTo(409);
        assertThat((Integer) read(dup, "$.existingId")).isEqualTo(id);
        assertThat(send(post("/api/v1/applications"), "{\"jobId\":424242424242}").getResponse().getStatus())
                .isEqualTo(404);
    }

    @Test
    void manualEntriesAndValidation() throws Exception {
        MvcResult m = send(post("/api/v1/applications"),
                "{\"company\":\"Initech\",\"title\":\"SWE Intern\",\"url\":\"https://initech.example/jobs/1\",\"status\":\"applied\"}");
        assertThat(m.getResponse().getStatus()).isEqualTo(201);
        assertThat((Object) read(m, "$.jobId")).isNull();
        assertThat((Object) read(m, "$.appliedAt")).isNotNull();
        assertThat((Object) read(m, "$.jdVersionId")).isNull();

        assertThat(send(post("/api/v1/applications"), "{\"company\":\"X\",\"title\":\"Y\",\"url\":\"javascript:alert(1)\"}")
                .getResponse().getStatus()).isEqualTo(400);
        assertThat(send(post("/api/v1/applications"), "{\"company\":\"X\"}").getResponse().getStatus()).isEqualTo(400);
        int id = read(m, "$.id");
        assertThat(send(patch("/api/v1/applications/" + id), "{\"status\":\"hired\"}").getResponse().getStatus())
                .isEqualTo(400);
    }

    @Test
    void datesCanBeSetAndCleared() throws Exception {
        MvcResult m = send(post("/api/v1/applications"), "{\"company\":\"Initech\",\"title\":\"SWE Intern\"}");
        int id = read(m, "$.id");
        MvcResult set = send(patch("/api/v1/applications/" + id),
                "{\"oaDeadline\":\"2027-01-10T23:59:00Z\",\"interviewAt\":\"2027-01-20T15:00:00Z\"}");
        assertThat((String) read(set, "$.oaDeadline")).startsWith("2027-01-10");

        // null means "unchanged"; clear empties a date
        MvcResult cleared = send(patch("/api/v1/applications/" + id), "{\"oaDeadline\":null,\"clear\":[\"oaDeadline\"]}");
        assertThat(cleared.getResponse().getStatus()).isEqualTo(200);
        assertThat((Object) read(cleared, "$.oaDeadline")).isNull();
        assertThat((String) read(cleared, "$.interviewAt")).startsWith("2027-01-20");

        assertThat(send(patch("/api/v1/applications/" + id), "{\"clear\":[\"notes\"]}").getResponse().getStatus())
                .isEqualTo(400);
    }

    @Test
    void applicationsArePrivateAndShowPostingStatus() throws Exception {
        MvcResult closed = send(post("/api/v1/applications"), "{\"jobId\":20}");
        assertThat((String) read(closed, "$.jobStatus")).isEqualTo("CLOSED");
        int id = read(closed, "$.id");
        String other = signUp();
        mvc.perform(get("/api/v1/applications/" + id).header("Authorization", "Bearer " + other))
                .andExpect(status().isNotFound());
        mvc.perform(patch("/api/v1/applications/" + id).header("Authorization", "Bearer " + other)
                        .contentType(MediaType.APPLICATION_JSON).content("{\"status\":\"offer\"}"))
                .andExpect(status().isNotFound());
        mvc.perform(get("/api/v1/applications").header("Authorization", "Bearer " + other))
                .andExpect(jsonPath("$.length()").value(0));
        mvc.perform(auth(delete("/api/v1/applications/" + id))).andExpect(status().isNoContent());
    }
}

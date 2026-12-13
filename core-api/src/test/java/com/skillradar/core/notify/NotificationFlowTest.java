package com.skillradar.core.notify;

import static org.assertj.core.api.Assertions.assertThat;
import static org.awaitility.Awaitility.await;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.request;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.time.Duration;
import java.util.List;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MvcResult;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** Event → notification matching, read state and live delivery over SSE. */
class NotificationFlowTest extends IntegrationTest {

    @Autowired
    NotificationService notifications;

    String watcher;   // watches job 10
    String applicant; // has job 10 on the board and also watches it
    String fan;       // watches company 1

    @BeforeEach
    void users() throws Exception {
        watcher = signUp();
        applicant = signUp();
        fan = signUp();
        post(watcher, "/api/v1/watchlist", "{\"targetType\":\"job\",\"targetId\":10}");
        post(applicant, "/api/v1/watchlist", "{\"targetType\":\"job\",\"targetId\":10}");
        post(applicant, "/api/v1/applications", "{\"jobId\":10}");
        post(fan, "/api/v1/watchlist", "{\"targetType\":\"company\",\"targetId\":1}");
    }

    private MvcResult post(String token, String path, String json) throws Exception {
        return mvc.perform(org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post(path)
                        .header("Authorization", "Bearer " + token)
                        .contentType(MediaType.APPLICATION_JSON).content(json))
                .andReturn();
    }

    static String event(String id, String type, long job, boolean contentChanged) {
        return """
                {"event_id":"%s","type":"%s","version":1,"occurred_at":"2026-12-11T00:00:00Z",
                 "payload":{"job_id":%d,"company_id":1,"company":"Acme Robotics","title":"Software Engineer, New Grad",
                            "status":"OPEN","version":2,"content_changed":%s,"ats":"greenhouse"}}"""
                .formatted(id, type, job, contentChanged);
    }

    private List<Object> mine(String token) throws Exception {
        String body = mvc.perform(get("/api/v1/notifications").header("Authorization", "Bearer " + token))
                .andReturn().getResponse().getContentAsString();
        return JsonPath.read(body, "$[*]");
    }

    private String json(String token, String path) throws Exception {
        return mvc.perform(get(path).header("Authorization", "Bearer " + token)).andReturn().getResponse()
                .getContentAsString();
    }

    @Test
    void jobChangesReachWatchersAndApplicantsOnce() throws Exception {
        String id = UUID.randomUUID().toString();
        notifications.handleRaw(event(id, "job.updated", 10, true));
        notifications.handleRaw(event(id, "job.updated", 10, true)); // redelivery

        assertThat(mine(watcher)).hasSize(1);
        assertThat(mine(applicant)).hasSize(1); // watch + application: one notification
        assertThat(mine(fan)).isEmpty();        // company watchers only hear about new postings
        assertThat((String) JsonPath.read(json(applicant, "/api/v1/notifications"), "$[0].reason"))
                .isEqualTo("applied_job");
        assertThat((String) JsonPath.read(json(watcher, "/api/v1/notifications"), "$[0].type"))
                .isEqualTo("job_updated");
    }

    @Test
    void newPostingsReachCompanyWatchers() throws Exception {
        notifications.handleRaw(event(UUID.randomUUID().toString(), "job.created", 11, true));
        assertThat(mine(fan)).hasSize(1);
        assertThat((String) JsonPath.read(json(fan, "/api/v1/notifications"), "$[0].reason"))
                .isEqualTo("watched_company");
        assertThat(mine(watcher)).isEmpty();
    }

    @Test
    void ignoresNoiseAndBadEvents() throws Exception {
        assertThat(notifications.handleRaw(event(UUID.randomUUID().toString(), "job.updated", 10, false))).isZero();
        assertThat(notifications.handleRaw(event(UUID.randomUUID().toString(), "job.renamed", 10, true))).isZero();
        assertThat(notifications.handleRaw("{not json")).isZero();
        assertThat(notifications.handleRaw("{\"type\":\"job.closed\"}")).isZero();
        assertThat(mine(watcher)).isEmpty();
    }

    @Test
    void readStateIsPerUser() throws Exception {
        notifications.handleRaw(event(UUID.randomUUID().toString(), "job.closed", 10, false));
        notifications.handleRaw(event(UUID.randomUUID().toString(), "job.reopened", 10, false));
        mvc.perform(get("/api/v1/notifications/unread-count").header("Authorization", "Bearer " + watcher))
                .andExpect(jsonPath("$.unread").value(2));
        int first = JsonPath.read(json(watcher, "/api/v1/notifications"), "$[0].id");

        // another user cannot mark it
        post(applicant, "/api/v1/notifications/read", "{\"ids\":[" + first + "]}");
        mvc.perform(get("/api/v1/notifications/unread-count").header("Authorization", "Bearer " + watcher))
                .andExpect(jsonPath("$.unread").value(2));

        MvcResult one = post(watcher, "/api/v1/notifications/read", "{\"ids\":[" + first + "]}");
        assertThat((Integer) JsonPath.read(one.getResponse().getContentAsString(), "$.unread")).isEqualTo(1);
        MvcResult all = post(watcher, "/api/v1/notifications/read", "{}");
        assertThat((Integer) JsonPath.read(all.getResponse().getContentAsString(), "$.unread")).isZero();
        mvc.perform(get("/api/v1/notifications").param("unread", "true").header("Authorization", "Bearer " + watcher))
                .andExpect(jsonPath("$.length()").value(0));
    }

    @Test
    void streamPushesNewNotifications() throws Exception {
        MvcResult stream = mvc.perform(get("/api/v1/notifications/stream").header("Authorization", "Bearer " + watcher))
                .andExpect(request().asyncStarted())
                .andReturn();
        assertThat(stream.getResponse().getContentAsString()).contains("event:ready").contains("\"unread\":0");

        notifications.handleRaw(event(UUID.randomUUID().toString(), "job.closed", 10, false));

        // delivered through the Redis channel after the transaction committed
        await().atMost(Duration.ofSeconds(10)).untilAsserted(() -> assertThat(stream.getResponse().getContentAsString())
                .contains("event:notification")
                .contains("\"type\":\"job_closed\"")
                .contains("\"company\":\"Acme Robotics\""));
        mvc.perform(get("/api/v1/notifications/stream")).andExpect(status().isUnauthorized());
    }

    @Test
    void consumesTheIngestionContract() throws Exception {
        // docs/events/jobs.changed.v1.json is what ingestion publishes (checked by its Go tests).
        String contract = java.nio.file.Files.readString(java.nio.file.Path.of("..", "docs", "events", "jobs.changed.v1.json"))
                .replace("0b8f3c52-7a1e-4d5b-9f61-2c4e8a9d7b10", UUID.randomUUID().toString());
        assertThat(notifications.handleRaw(contract)).isPositive(); // earlier tests' watchers of job 10 count too
        assertThat(mine(watcher)).hasSize(1);
        assertThat(mine(applicant)).hasSize(1); // watches and applied: still one notification
        assertThat(mine(fan)).isEmpty();
        assertThat((String) JsonPath.read(json(watcher, "/api/v1/notifications"), "$[0].type")).isEqualTo("job_updated");
        assertThat((String) JsonPath.read(json(watcher, "/api/v1/notifications"), "$[0].company")).isEqualTo("Acme Robotics");
        // The same event again (Kafka redelivery) changes nothing.
        assertThat(notifications.handleRaw(contract)).isZero();
    }
}

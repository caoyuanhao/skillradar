package com.skillradar.core.notify;

import static org.assertj.core.api.Assertions.assertThat;
import static org.awaitility.Awaitility.await;

import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.Properties;
import java.util.UUID;

import org.apache.kafka.clients.admin.Admin;
import org.apache.kafka.clients.admin.NewTopic;
import org.apache.kafka.clients.producer.KafkaProducer;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.common.serialization.StringSerializer;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.DockerClientFactory;
import org.testcontainers.redpanda.RedpandaContainer;

import com.skillradar.core.IntegrationTest;

/** The real consumer: an event produced to jobs.changed ends up as a notification. */
class KafkaNotificationTest extends IntegrationTest {

    static RedpandaContainer redpanda = new RedpandaContainer("redpandadata/redpanda:v26.2.6");

    static {
        if (DockerClientFactory.instance().isDockerAvailable()) {
            redpanda.start();
            try (Admin admin = Admin.create(Map.of("bootstrap.servers", redpanda.getBootstrapServers()))) {
                admin.createTopics(List.of(new NewTopic("jobs.changed", 1, (short) 1))).all().get();
            } catch (Exception e) {
                throw new IllegalStateException(e);
            }
        }
    }

    @DynamicPropertySource
    static void kafka(DynamicPropertyRegistry r) {
        r.add("spring.kafka.bootstrap-servers", redpanda::getBootstrapServers);
        r.add("skillradar.notifications.kafka-enabled", () -> "true");
        // the test produces right after start-up: read from the beginning
        r.add("spring.kafka.consumer.auto-offset-reset", () -> "earliest");
        r.add("skillradar.notifications.group", () -> "test-" + UUID.randomUUID());
    }

    @Autowired
    JdbcClient jdbc;

    @Test
    void consumesJobsChanged() throws Exception {
        String token = signUp();
        mvc.perform(org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post("/api/v1/watchlist")
                .header("Authorization", "Bearer " + token)
                .contentType("application/json").content("{\"targetType\":\"job\",\"targetId\":11}"));
        long user = jdbc.sql("SELECT max(id) FROM core.users").query(Long.class).single();

        Properties props = new Properties();
        props.put("bootstrap.servers", redpanda.getBootstrapServers());
        props.put("key.serializer", StringSerializer.class.getName());
        props.put("value.serializer", StringSerializer.class.getName());
        String eventId = UUID.randomUUID().toString();
        try (var producer = new KafkaProducer<String, String>(props)) {
            producer.send(new ProducerRecord<>("jobs.changed", "11",
                    NotificationFlowTest.event(eventId, "job.closed", 11, false))).get();
        }

        await().atMost(Duration.ofSeconds(30)).untilAsserted(() -> assertThat(
                jdbc.sql("SELECT count(*) FROM core.notifications WHERE user_id = ? AND event_id = ?")
                        .params(user, eventId).query(Integer.class).single())
                .isEqualTo(1));
    }
}

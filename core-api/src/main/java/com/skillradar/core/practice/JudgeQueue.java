package com.skillradar.core.practice;

import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

import tools.jackson.databind.json.JsonMapper;

/**
 * Announces new submissions on Kafka (judge.requests), after the row is
 * committed. The database is the source of truth: a lost or failed send only
 * delays judging, because the judge's sweeper picks up submissions that stay
 * queued (judge/internal/worker).
 */
@Component
public class JudgeQueue {

    private static final Logger log = LoggerFactory.getLogger(JudgeQueue.class);
    private static final JsonMapper JSON = JsonMapper.builder().build();

    private final ObjectProvider<KafkaTemplate<String, String>> kafka;
    private final String topic;
    private final boolean enabled;

    public JudgeQueue(
            ObjectProvider<KafkaTemplate<String, String>> kafka,
            @Value("${skillradar.judge.topic:judge.requests}") String topic,
            @Value("${skillradar.judge.kafka-enabled:true}") boolean enabled) {
        this.kafka = kafka;
        this.topic = topic;
        this.enabled = enabled;
    }

    public void enqueueAfterCommit(long submissionId) {
        if (TransactionSynchronizationManager.isSynchronizationActive()) {
            TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                @Override
                public void afterCommit() {
                    send(submissionId);
                }
            });
        } else {
            send(submissionId);
        }
    }

    /** The judge.requested message (docs/events/judge.requested.v1.json). */
    static String message(long submissionId) {
        Map<String, Object> envelope = new LinkedHashMap<>();
        envelope.put("event_id", UUID.randomUUID().toString());
        envelope.put("type", "judge.requested");
        envelope.put("version", 1);
        envelope.put("occurred_at", Instant.now().toString());
        envelope.put("payload", Map.of("submission_id", submissionId));
        return JSON.writeValueAsString(envelope);
    }

    private void send(long submissionId) {
        if (!enabled) {
            return;
        }
        try {
            kafka.getObject().send(topic, Long.toString(submissionId), message(submissionId))
                    .whenComplete((r, e) -> {
                        if (e != null) {
                            log.warn("judge request for submission {} not sent ({}); the judge sweeper will pick it up",
                                    submissionId, e.toString());
                        }
                    });
        } catch (RuntimeException e) {
            log.warn("judge request for submission {} not sent ({}); the judge sweeper will pick it up",
                    submissionId, e.toString());
        }
    }
}

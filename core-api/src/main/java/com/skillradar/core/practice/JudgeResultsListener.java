package com.skillradar.core.practice;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.stereotype.Component;

import com.skillradar.core.notify.NotificationHub;

import tools.jackson.core.JacksonException;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/**
 * Consumes the judge's judge.results topic (consumer group
 * core-api-judge-results) and pushes each finished submission to its owner's
 * notification stream as an SSE "submission" event. The verdict is already in
 * the database when the event is published, so a missed push only means the
 * page learns it from its next poll.
 *
 * <p>Before pushing, the submission is rated for mastery tracking, so the
 * page sees the updated ratings when it refreshes. A failed rating is left to
 * {@link MasterySweeper}.
 */
@Component
public class JudgeResultsListener {

    static final String EVENT = "submission";
    private static final Logger log = LoggerFactory.getLogger(JudgeResultsListener.class);
    private static final JsonMapper JSON = JsonMapper.builder().build();

    private final NotificationHub hub;
    private final MasteryService mastery;

    public JudgeResultsListener(NotificationHub hub, SubmissionService submissions, MasteryService mastery) {
        this.hub = hub;
        this.mastery = mastery;
        hub.register(EVENT, submissions::summary);
    }

    @KafkaListener(
            id = "judge-results",
            topics = "${skillradar.judge.results-topic:judge.results}",
            groupId = "${skillradar.judge.results-group:core-api-judge-results}",
            autoStartup = "${skillradar.judge.kafka-enabled:true}")
    public void onEvent(String value) {
        handleRaw(value);
    }

    /** Returns whether the event was pushed; malformed or foreign events are skipped. */
    public boolean handleRaw(String value) {
        try {
            JsonNode e = JSON.readTree(value);
            if (!"judge.completed".equals(e.path("type").asString(""))) {
                return false;
            }
            JsonNode p = e.path("payload");
            long submission = p.path("submission_id").asLong(0);
            long user = p.path("user_id").asLong(0);
            if (submission <= 0 || user <= 0) {
                log.warn("judge.completed without ids: {}", value);
                return false;
            }
            try {
                mastery.rate(submission);
            } catch (RuntimeException ex) {
                log.warn("rating submission {} failed; the sweep will retry: {}", submission, ex.toString());
            }
            // The loader re-reads the row scoped to this user, so a wrong
            // user id in the event cannot leak someone else's submission.
            hub.publishEvent(EVENT, user, submission);
            return true;
        } catch (JacksonException ex) {
            log.warn("unreadable judge.results event: {}", ex.toString());
            return false;
        }
    }
}

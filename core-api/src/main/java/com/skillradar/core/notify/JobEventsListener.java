package com.skillradar.core.notify;

import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.stereotype.Component;

/**
 * Consumes ingestion's jobs.changed topic (consumer group core-api-notifications).
 * A new group starts at the latest offset: notifications are about changes
 * from now on, not a replay of history. Offsets are committed after the
 * handler returns; a redelivered event is deduplicated by event id.
 */
@Component
public class JobEventsListener {

    private final NotificationService notifications;

    public JobEventsListener(NotificationService notifications) {
        this.notifications = notifications;
    }

    @KafkaListener(
            id = "job-events",
            topics = "${skillradar.notifications.topic:jobs.changed}",
            groupId = "${skillradar.notifications.group:core-api-notifications}",
            autoStartup = "${skillradar.notifications.kafka-enabled:true}")
    public void onEvent(String value) {
        notifications.handleRaw(value);
    }
}

package com.skillradar.core.notify;

import java.time.Instant;
import java.util.List;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.fasterxml.jackson.annotation.JsonProperty;

import tools.jackson.core.JacksonException;
import tools.jackson.databind.DeserializationFeature;
import tools.jackson.databind.json.JsonMapper;

/**
 * Turns job lifecycle events into notifications for the users who care:
 * <ul>
 *   <li>job.updated (content changed), job.closed, job.reopened → users who
 *       watch the job or have it on their application board;
 *   <li>job.created → users who watch the company.
 * </ul>
 * Delivery is at least once; (user, event_id) is unique, so redelivered
 * events are ignored. New rows are handed to {@link NotificationHub}.
 */
@Service
public class NotificationService {

    private static final Logger log = LoggerFactory.getLogger(NotificationService.class);

    private static final JsonMapper JSON = JsonMapper.builder()
            .disable(DeserializationFeature.FAIL_ON_UNKNOWN_PROPERTIES)
            .build();

    public record Payload(
            @JsonProperty("job_id") long jobId,
            @JsonProperty("company_id") long companyId,
            String company,
            String title,
            String status,
            int version,
            @JsonProperty("content_changed") boolean contentChanged) {}

    public record Envelope(
            @JsonProperty("event_id") String eventId, String type, int version, Payload payload) {}

    public record Notification(
            long id, String type, String reason, long jobId, long companyId, String company, String title,
            int version, Instant createdAt, Instant readAt) {}

    private static final String COLUMNS =
            "id, type, reason, job_id, company_id, company, title, version, created_at, read_at";

    private final JdbcClient jdbc;
    private final NotificationHub hub;

    public NotificationService(JdbcClient jdbc, NotificationHub hub) {
        this.jdbc = jdbc;
        this.hub = hub;
    }

    /** Parses and handles one raw event; malformed or unknown events are logged and skipped. */
    public int handleRaw(String json) {
        Envelope e;
        try {
            e = JSON.readValue(json, Envelope.class);
        } catch (JacksonException ex) {
            log.warn("skipping malformed jobs.changed event: {}", ex.getOriginalMessage());
            return 0;
        }
        if (e.eventId() == null || e.payload() == null) {
            log.warn("skipping jobs.changed event without id or payload");
            return 0;
        }
        return handle(e);
    }

    /** @return the number of notifications created */
    @Transactional
    public int handle(Envelope e) {
        Payload p = e.payload();
        String type;
        String watchers;
        switch (e.type()) {
            case "job.updated" -> {
                if (!p.contentChanged()) {
                    return 0; // metadata-only change: nothing worth telling
                }
                type = "job_updated";
                watchers = JOB_WATCHERS;
            }
            case "job.closed" -> {
                type = "job_closed";
                watchers = JOB_WATCHERS;
            }
            case "job.reopened" -> {
                type = "job_reopened";
                watchers = JOB_WATCHERS;
            }
            case "job.created" -> {
                type = "job_created";
                watchers = COMPANY_WATCHERS;
            }
            default -> {
                return 0;
            }
        }
        record Created(long userId, long id) {}
        List<Created> created = jdbc.sql(watchers + """
                        INSERT INTO core.notifications
                            (user_id, event_id, type, reason, job_id, company_id, company, title, version)
                        SELECT user_id, :event, :type, reason, :job, :company_id, :company, :title, :version
                        FROM w
                        ON CONFLICT (user_id, event_id) DO NOTHING
                        RETURNING user_id, id""")
                .param("event", e.eventId())
                .param("type", type)
                .param("job", p.jobId())
                .param("company_id", p.companyId())
                .param("company", p.company() == null ? "" : p.company())
                .param("title", p.title() == null ? "" : p.title())
                .param("version", p.version())
                .query((rs, i) -> new Created(rs.getLong("user_id"), rs.getLong("id")))
                .list();
        created.forEach(c -> hub.publishAfterCommit(c.userId(), c.id()));
        return created.size();
    }

    // One row per user, strongest reason first (an application beats a watch).
    private static final String JOB_WATCHERS = """
            WITH w AS (
                SELECT DISTINCT ON (user_id) user_id, reason FROM (
                    SELECT user_id, 'applied_job' AS reason, 1 AS rank FROM core.applications WHERE job_id = :job
                    UNION ALL
                    SELECT user_id, 'watched_job', 2 FROM core.watchlist WHERE target_type = 'job' AND target_id = :job
                ) x ORDER BY user_id, rank)
            """;

    private static final String COMPANY_WATCHERS = """
            WITH w AS (
                SELECT user_id, 'watched_company' AS reason FROM core.watchlist
                WHERE target_type = 'company' AND target_id = :company_id)
            """;

    public List<Notification> list(long user, boolean unreadOnly, int limit) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM core.notifications WHERE user_id = ?"
                        + (unreadOnly ? " AND read_at IS NULL" : "") + " ORDER BY created_at DESC, id DESC LIMIT ?")
                .params(user, limit)
                .query(Notification.class)
                .list();
    }

    public Notification get(long user, long id) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM core.notifications WHERE user_id = ? AND id = ?")
                .params(user, id)
                .query(Notification.class)
                .optional()
                .orElse(null);
    }

    public int unreadCount(long user) {
        return jdbc.sql("SELECT count(*) FROM core.notifications WHERE user_id = ? AND read_at IS NULL")
                .param(user)
                .query(Integer.class)
                .single();
    }

    public int markRead(long user, List<Long> ids) {
        if (ids == null) {
            return jdbc.sql("UPDATE core.notifications SET read_at = now() WHERE user_id = ? AND read_at IS NULL")
                    .param(user)
                    .update();
        }
        if (ids.isEmpty()) {
            return 0;
        }
        return jdbc.sql("UPDATE core.notifications SET read_at = now()"
                        + " WHERE user_id = ? AND id = ANY (?) AND read_at IS NULL")
                .params(user, ids.toArray(Long[]::new))
                .update();
    }
}

package com.skillradar.core.tracking;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.Set;

import org.springframework.dao.DuplicateKeyException;

import com.fasterxml.jackson.annotation.JsonProperty;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/**
 * The user's application board. A posting's own status (open / closed) is
 * independent of the application's status. When an application reaches
 * "applied" (or any later stage) the JD as it was at that moment is copied,
 * so later edits or closure of the posting do not change what was applied to.
 */
@Service
public class ApplicationService {

    public static final List<String> STATUSES =
            List.of("wishlist", "applied", "oa", "interview", "offer", "rejected", "withdrawn");
    // Stages at which the JD snapshot is taken (anything past "wishlist").
    private static final Set<String> SUBMITTED = Set.of("applied", "oa", "interview", "offer", "rejected");

    public record Application(
            long id,
            Long jobId,
            String company,
            String title,
            String url,
            String status,
            String notes,
            Instant appliedAt,
            Instant oaDeadline,
            Instant interviewAt,
            Long jdVersionId,
            String jobStatus,
            Long currentVersionId,
            Instant createdAt,
            Instant updatedAt) {

        /** True when the posting's current JD differs from the one snapshotted at application time. */
        @JsonProperty("jdChanged")
        public Boolean jdChanged() {
            return jdVersionId == null || currentVersionId == null ? null : !jdVersionId.equals(currentVersionId);
        }
    }

    public record Event(String fromStatus, String toStatus, Instant at) {}

    /**
     * A PATCH. Null fields are left alone; {@code clear} names the dates to
     * empty (appliedAt, oaDeadline, interviewAt), since null cannot say that.
     */
    public record Changes(
            String status, String notes, Instant appliedAt, Instant oaDeadline, Instant interviewAt,
            List<String> clear) {
        public Changes {
            clear = clear == null ? List.of() : List.copyOf(clear);
        }
    }

    private static final java.util.Map<String, String> CLEARABLE = java.util.Map.of(
            "appliedAt", "applied_at", "oaDeadline", "oa_deadline", "interviewAt", "interview_at");

    public static class NotFound extends RuntimeException {
        public NotFound(String what) {
            super(what + " not found");
        }
    }

    /** This posting is already on the user's board. */
    public static class AlreadyTracked extends RuntimeException {
        public final long existingId;

        public AlreadyTracked(long existingId) {
            super("this job is already on your board");
            this.existingId = existingId;
        }
    }

    public static class InvalidStatus extends RuntimeException {
        public InvalidStatus(String status) {
            super("unknown status " + status + "; one of " + STATUSES);
        }
    }

    private static final String SELECT = """
            SELECT a.id, a.job_id, a.company, a.title, a.url, a.status, a.notes, a.applied_at, a.oa_deadline,
                   a.interview_at, a.jd_version_id, j.status AS job_status, v.id AS current_version_id,
                   a.created_at, a.updated_at
            FROM core.applications a
            LEFT JOIN ingestion.jobs j ON j.id = a.job_id
            LEFT JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version""";

    private final JdbcClient jdbc;
    private final JobCatalog catalog;

    public ApplicationService(JdbcClient jdbc, JobCatalog catalog) {
        this.jdbc = jdbc;
        this.catalog = catalog;
    }

    public List<Application> list(long user) {
        return jdbc.sql(SELECT + " WHERE a.user_id = ? ORDER BY a.updated_at DESC, a.id DESC")
                .param(user)
                .query(Application.class)
                .list();
    }

    public Application get(long user, long id) {
        return jdbc.sql(SELECT + " WHERE a.user_id = ? AND a.id = ?")
                .params(user, id)
                .query(Application.class)
                .optional()
                .orElseThrow(() -> new NotFound("application"));
    }

    public Optional<String> snapshot(long user, long id) {
        return jdbc.sql("SELECT jd_snapshot FROM core.applications WHERE user_id = ? AND id = ?")
                .params(user, id)
                .query(String.class)
                .optional();
    }

    public List<Event> events(long user, long id) {
        get(user, id);
        return jdbc.sql("SELECT from_status, to_status, at FROM core.application_events"
                        + " WHERE application_id = ? ORDER BY at, id")
                .param(id)
                .query(Event.class)
                .list();
    }

    /** From a tracked posting (company/title/url copied from it). */
    @Transactional
    public Application createFromJob(long user, long jobId, String status, String notes) {
        var job = catalog.job(jobId).orElseThrow(() -> new NotFound("job"));
        return insert(user, jobId, job.company(), job.title(), job.url(), status, notes);
    }

    /** A posting SkillRadar does not track. */
    @Transactional
    public Application createManual(long user, String company, String title, String url, String status, String notes) {
        return insert(user, null, company.strip(), title.strip(), url == null || url.isBlank() ? null : url.strip(),
                status, notes);
    }

    private Application insert(
            long user, Long jobId, String company, String title, String url, String status, String notes) {
        String s = status == null ? "wishlist" : checkStatus(status);
        if (jobId != null) {
            // Checked first: after a failed INSERT, Postgres aborts the transaction,
            // so the existing row could not be looked up then.
            var existing = jdbc.sql("SELECT id FROM core.applications WHERE user_id = ? AND job_id = ?")
                    .params(user, jobId)
                    .query(Long.class)
                    .optional();
            if (existing.isPresent()) {
                throw new AlreadyTracked(existing.get());
            }
        }
        long id;
        try {
            id = jdbc.sql("""
                            INSERT INTO core.applications (user_id, job_id, company, title, url, status, notes)
                            VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id""")
                    .params(user, jobId, company, title, url, s, notes == null ? "" : notes)
                    .query(Long.class)
                    .single();
        } catch (DuplicateKeyException e) {
            throw new AlreadyTracked(-1); // lost a race with a concurrent insert of the same job
        }
        recordEvent(id, null, s);
        if (SUBMITTED.contains(s)) {
            onSubmitted(id, jobId, null);
        }
        return get(user, id);
    }

    @Transactional
    public Application update(long user, long id, Changes c) {
        for (String field : c.clear()) {
            if (!CLEARABLE.containsKey(field)) {
                throw new IllegalArgumentException("cannot clear " + field + "; one of " + CLEARABLE.keySet());
            }
        }
        Application before = get(user, id);
        if (c.status() != null && !c.status().equals(before.status())) {
            String s = checkStatus(c.status());
            jdbc.sql("UPDATE core.applications SET status = ?, updated_at = now() WHERE id = ?").params(s, id).update();
            recordEvent(id, before.status(), s);
            if (SUBMITTED.contains(s)) {
                onSubmitted(id, before.jobId(), before.appliedAt());
            }
        }
        if (c.notes() != null) {
            jdbc.sql("UPDATE core.applications SET notes = ?, updated_at = now() WHERE id = ?")
                    .params(c.notes(), id).update();
        }
        if (c.appliedAt() != null) {
            jdbc.sql("UPDATE core.applications SET applied_at = ?, updated_at = now() WHERE id = ?")
                    .params(java.sql.Timestamp.from(c.appliedAt()), id).update();
        }
        if (c.oaDeadline() != null) {
            jdbc.sql("UPDATE core.applications SET oa_deadline = ?, updated_at = now() WHERE id = ?")
                    .params(java.sql.Timestamp.from(c.oaDeadline()), id).update();
        }
        if (c.interviewAt() != null) {
            jdbc.sql("UPDATE core.applications SET interview_at = ?, updated_at = now() WHERE id = ?")
                    .params(java.sql.Timestamp.from(c.interviewAt()), id).update();
        }
        for (String field : c.clear()) {
            // column names come from the fixed map, never from the request
            jdbc.sql("UPDATE core.applications SET " + CLEARABLE.get(field) + " = NULL, updated_at = now() WHERE id = ?")
                    .param(id).update();
        }
        return get(user, id);
    }

    @Transactional
    public void delete(long user, long id) {
        if (jdbc.sql("DELETE FROM core.applications WHERE user_id = ? AND id = ?").params(user, id).update() == 0) {
            throw new NotFound("application");
        }
    }

    /** First time past "wishlist": stamp applied_at and copy the JD once. */
    private void onSubmitted(long id, Long jobId, Instant appliedAt) {
        if (appliedAt == null) {
            jdbc.sql("UPDATE core.applications SET applied_at = now() WHERE id = ? AND applied_at IS NULL")
                    .param(id).update();
        }
        if (jobId != null) {
            catalog.currentVersion(jobId).ifPresent(v -> jdbc.sql("""
                            UPDATE core.applications SET jd_version_id = ?, jd_snapshot = ?
                            WHERE id = ? AND jd_snapshot IS NULL""")
                    .params(v.versionId(), v.text(), id)
                    .update());
        }
    }

    private void recordEvent(long id, String from, String to) {
        jdbc.sql("INSERT INTO core.application_events (application_id, from_status, to_status) VALUES (?, ?, ?)")
                .params(id, from, to)
                .update();
    }

    private static String checkStatus(String s) {
        if (!STATUSES.contains(s)) {
            throw new InvalidStatus(s);
        }
        return s;
    }
}

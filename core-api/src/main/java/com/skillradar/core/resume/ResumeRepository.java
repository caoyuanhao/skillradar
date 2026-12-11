package com.skillradar.core.resume;

import java.time.Instant;
import java.util.List;
import java.util.Optional;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

/** core.resumes. */
@Repository
public class ResumeRepository {

    public record ResumeRow(
            long id, long userId, String objectKey, String filename, int sizeBytes, Instant createdAt) {}

    private static final String COLUMNS = "id, user_id, object_key, filename, size_bytes, created_at";

    private final JdbcClient jdbc;

    public ResumeRepository(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    public ResumeRow insert(
            long userId,
            String objectKey,
            String filename,
            int sizeBytes,
            byte[] sha256,
            String text,
            String taxonomyVersion,
            String detectedJson) {
        return jdbc.sql("INSERT INTO core.resumes (user_id, object_key, filename, size_bytes, sha256, text,"
                        + " taxonomy_version, detected) VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb) RETURNING " + COLUMNS)
                .params(userId, objectKey, filename, sizeBytes, sha256, text, taxonomyVersion, detectedJson)
                .query(ResumeRow.class)
                .single();
    }

    public List<ResumeRow> list(long userId) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM core.resumes WHERE user_id = ? ORDER BY created_at DESC, id DESC")
                .param(userId)
                .query(ResumeRow.class)
                .list();
    }

    /** Only the owner's résumé: another user's id behaves as not found. */
    public Optional<ResumeRow> find(long userId, long id) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM core.resumes WHERE user_id = ? AND id = ?")
                .params(userId, id)
                .query(ResumeRow.class)
                .optional();
    }

    public void delete(long userId, long id) {
        jdbc.sql("DELETE FROM core.resumes WHERE user_id = ? AND id = ?").params(userId, id).update();
    }
}

package com.skillradar.core.practice;

import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.Set;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.fasterxml.jackson.annotation.JsonRawValue;

/** Creating and reading a user's submissions (practice.submissions). */
@Service
public class SubmissionService {

    private static final Logger log = LoggerFactory.getLogger(SubmissionService.class);

    public static final Set<String> LANGUAGES = Set.of("cpp", "java", "python");
    public static final int MAX_SOURCE_BYTES = 64 * 1024;

    public record Summary(
            long id, long problemId, String problemSlug, String problemTitle, String language, String status,
            String verdict, Integer passed, Integer total, Integer timeMs, Integer memoryKb, Instant createdAt,
            Instant finishedAt) {}

    public record Detail(
            long id, long problemId, String problemSlug, String problemTitle, String language, String status,
            String verdict, Integer passed, Integer total, Integer timeMs, Integer memoryKb, Instant createdAt,
            Instant finishedAt, String source, String compileOutput, @JsonRawValue String results, String message) {}

    public static class NotFound extends RuntimeException {
        public NotFound(String m) {
            super(m);
        }
    }

    public static class NotJudgeable extends RuntimeException {
        public NotJudgeable(String m) {
            super(m);
        }
    }

    public static class TooMany extends RuntimeException {
        public TooMany(String m) {
            super(m);
        }
    }

    private static final String COLUMNS = """
            s.id, s.problem_id, p.slug AS problem_slug, p.title AS problem_title, s.language, s.status,
            s.verdict, s.passed, s.total, s.time_ms, s.memory_kb, s.created_at, s.finished_at""";

    private final JdbcClient db;
    private final JudgeQueue queue;
    private final StringRedisTemplate redis;
    private final int perMinute;
    private final int maxPending;

    public SubmissionService(
            JdbcClient db, JudgeQueue queue, StringRedisTemplate redis,
            @Value("${skillradar.judge.submissions-per-minute:10}") int perMinute,
            @Value("${skillradar.judge.max-pending:3}") int maxPending) {
        this.db = db;
        this.queue = queue;
        this.redis = redis;
        this.perMinute = perMinute;
        this.maxPending = maxPending;
    }

    @Transactional
    public Summary create(long userId, long problemId, String language, String source) {
        if (!LANGUAGES.contains(language)) {
            throw new IllegalArgumentException("language must be one of " + LANGUAGES);
        }
        if (source == null || source.isBlank()) {
            throw new IllegalArgumentException("source is empty");
        }
        if (source.getBytes(StandardCharsets.UTF_8).length > MAX_SOURCE_BYTES) {
            throw new IllegalArgumentException("source is larger than 64 KB");
        }
        record Problem(String origin, String status, int tests, String unitLanguage) {}
        Problem p = db.sql("""
                        SELECT origin, status, (SELECT count(*) FROM practice.test_cases t WHERE t.problem_id = p.id) AS tests,
                               (SELECT u.language FROM practice.unit_tests u WHERE u.problem_id = p.id) AS unit_language
                        FROM practice.problems p WHERE id = ?""")
                .param(problemId).query(Problem.class).optional()
                .orElseThrow(() -> new NotFound("problem not found"));
        if (!"published".equals(p.status())) {
            throw new NotFound("problem not found");
        }
        if ("external".equals(p.origin()) || p.tests() == 0) {
            throw new NotJudgeable("this problem has no tests to judge against");
        }
        if (p.unitLanguage() != null && !p.unitLanguage().equals(language)) {
            throw new IllegalArgumentException("this problem is solved in " + p.unitLanguage());
        }
        // Lock the user's row so concurrent requests cannot both pass the
        // pending check.
        db.sql("SELECT id FROM core.users WHERE id = ? FOR UPDATE").param(userId).query().singleRow();
        int pending = db.sql("SELECT count(*) FROM practice.submissions WHERE user_id = ? AND status <> 'done'")
                .param(userId).query(Integer.class).single();
        if (pending >= maxPending) {
            throw new TooMany("wait for your earlier submissions to finish");
        }
        if (!allow(userId)) {
            throw new TooMany("at most " + perMinute + " submissions a minute");
        }
        long id = db.sql("""
                        INSERT INTO practice.submissions (user_id, problem_id, language, source, mock_exam_id)
                        VALUES (?, ?, ?, ?, (
                            -- part of the user's mock exam if it is one of its problems and time isn't up
                            SELECT e.id FROM practice.mock_exams e
                            JOIN practice.mock_exam_problems ep ON ep.exam_id = e.id AND ep.problem_id = ?
                            WHERE e.user_id = ? AND e.finished_at IS NULL AND now() < e.ends_at))
                        RETURNING id""")
                .params(userId, problemId, language, source, problemId, userId).query(Long.class).single();
        queue.enqueueAfterCommit(id);
        return summary(userId, id).orElseThrow();
    }

    public Optional<Summary> summary(long userId, long id) {
        return db.sql("SELECT " + COLUMNS + """
                         FROM practice.submissions s JOIN practice.problems p ON p.id = s.problem_id
                        WHERE s.id = ? AND s.user_id = ?""")
                .params(id, userId).query(Summary.class).optional();
    }

    public Optional<Detail> get(long userId, long id) {
        return db.sql("SELECT " + COLUMNS + """
                        , s.source, s.compile_output, s.results::text AS results, s.message
                        FROM practice.submissions s JOIN practice.problems p ON p.id = s.problem_id
                        WHERE s.id = ? AND s.user_id = ?""")
                .params(id, userId).query(Detail.class).optional();
    }

    public List<Summary> list(long userId, Long problemId, int limit) {
        String where = problemId == null ? "" : " AND s.problem_id = :problem";
        var q = db.sql("SELECT " + COLUMNS + """
                         FROM practice.submissions s JOIN practice.problems p ON p.id = s.problem_id
                        WHERE s.user_id = :user""" + where + " ORDER BY s.created_at DESC, s.id DESC LIMIT :limit")
                .param("user", userId).param("limit", Math.clamp(limit, 1, 100));
        if (problemId != null) {
            q = q.param("problem", problemId);
        }
        return q.query(Summary.class).list();
    }

    /** Fixed one-minute window in Redis; fails open if Redis is down. */
    private boolean allow(long userId) {
        try {
            String key = "judge:submit:" + userId;
            Long n = redis.opsForValue().increment(key);
            if (n != null && n == 1) {
                redis.expire(key, Duration.ofMinutes(1));
            }
            return n == null || n <= perMinute;
        } catch (RuntimeException e) {
            log.warn("submission rate limiter unavailable: {}", e.toString());
            return true;
        }
    }
}

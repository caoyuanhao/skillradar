package com.skillradar.core.practice;

import java.sql.Array;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.sql.Types;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;

import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

import com.skillradar.core.practice.StudyPlanner.Candidate;

/**
 * Timed mock exams: start one (problems picked by {@link MockExamComposer}),
 * submit to its problems as usual (submissions made before the end are tagged
 * with the exam, see {@link SubmissionService#create}), finish it or let the
 * time run out, then read the report.
 *
 * <p>An exam whose time is up is marked finished on the next read, so nothing
 * has to run at the deadline. The report is always computed from the tagged
 * submissions, so submissions still being judged when the exam ends count
 * once they finish. Each problem scores 100 × the best share of tests passed
 * (partial credit); exam submissions also count toward mastery like any other.
 */
@Service
public class MockExamService {

    public static final int MIN_MINUTES = 15;
    public static final int MAX_MINUTES = 240;

    public static class Conflict extends RuntimeException {
        public Conflict(String m) {
            super(m);
        }
    }

    public record ExamProblem(
            int position, long problemId, String slug, String title, String difficulty, List<String> tags,
            int points, Integer passed, Integer total, int attempts, int pending, boolean solved,
            /* first AC, seconds after the start */ Long solvedAfterSeconds) {}

    public record Topic(String tag, String name, double rating, double mastery) {}

    public record Exam(
            long id, String status, int minutes, List<String> focus, String company, Instant startedAt, Instant endsAt,
            Instant finishedAt, long remainingSeconds, List<ExamProblem> problems, int score, int maxScore,
            int solved, List<Topic> topics) {}

    public record ExamSummary(
            long id, String status, int minutes, String company, Instant startedAt, Instant finishedAt,
            int questions, int solved,
            int score, int maxScore) {}

    private final JdbcClient db;
    private final TransactionTemplate tx;
    private final OaProfileService profiles;

    public MockExamService(JdbcClient db, TransactionTemplate tx, OaProfileService profiles) {
        this.profiles = profiles;
        this.db = db;
        this.tx = tx;
    }

    /**
     * An exam ends when it is finished or its time is up. Reads derive that
     * (no writes on GET); only {@link #start} stores it, before the
     * one-open-exam-per-user index needs it.
     */
    private static final String FINISHED_AT =
            "coalesce(e.finished_at, CASE WHEN e.ends_at <= now() THEN e.ends_at END)";

    /** Marks the user's exams whose time is up as finished, at their end time. */
    void finishExpired(long userId) {
        db.sql("""
                        UPDATE practice.mock_exams SET finished_at = ends_at
                        WHERE user_id = ? AND finished_at IS NULL AND ends_at <= now()""")
                .param(userId).update();
    }

    /**
     * company: null or blank for none. onlyCompany: draw only from problems reported at that company, instead of
     * from the whole bank with its favourite topics counting more.
     */
    public Exam start(long userId, int questions, int minutes, Set<String> focus, String company, boolean onlyCompany) {
        String forCompany = company == null || company.isBlank() ? null : company.strip();
        if (onlyCompany && forCompany == null) {
            throw new IllegalArgumentException("name the company to take problems from");
        }
        if (forCompany != null && forCompany.length() > OaProfileService.MAX_COMPANY) {
            throw new IllegalArgumentException("company name is too long");
        }
        if (questions < MockExamComposer.MIN_QUESTIONS || questions > MockExamComposer.MAX_QUESTIONS) {
            throw new IllegalArgumentException("questions must be between %d and %d"
                    .formatted(MockExamComposer.MIN_QUESTIONS, MockExamComposer.MAX_QUESTIONS));
        }
        if (minutes < MIN_MINUTES || minutes > MAX_MINUTES) {
            throw new IllegalArgumentException("minutes must be between %d and %d".formatted(MIN_MINUTES, MAX_MINUTES));
        }
        Map<String, Double> ratings = ratings(userId);
        for (String t : focus) {
            if (!ratings.containsKey(t)) {
                throw new IllegalArgumentException("unknown topic: " + t);
            }
        }
        finishExpired(userId);
        Long id;
        try {
            id = tx.execute(s -> create(userId, questions, minutes, focus, forCompany, onlyCompany, ratings));
        } catch (DuplicateKeyException e) { // a concurrent start won the one-active-exam index
            throw new Conflict("finish your current mock exam first");
        }
        return get(userId, id).orElseThrow();
    }

    private long create(long userId, int questions, int minutes, Set<String> focus, String company,
            boolean onlyCompany, Map<String, Double> ratings) {
        if (db.sql("SELECT 1 FROM practice.mock_exams WHERE user_id = ? AND finished_at IS NULL")
                .param(userId).query().listOfRows().size() > 0) {
            throw new Conflict("finish your current mock exam first");
        }
        // Unsolved problems that can be judged here.
        List<Candidate> candidates = db.sql("""
                        SELECT p.id, p.slug, p.title, p.difficulty, p.tags, p.rating_offset
                        FROM practice.problems p
                        WHERE p.status = 'published' AND p.origin <> 'external' AND cardinality(p.tags) > 0
                          AND EXISTS (SELECT 1 FROM practice.test_cases t WHERE t.problem_id = p.id)
                          AND NOT EXISTS (SELECT 1 FROM practice.problem_progress g
                                          WHERE g.problem_id = p.id AND g.user_id = :user AND g.solved_at IS NOT NULL)
                          AND NOT EXISTS (SELECT 1 FROM practice.submissions s
                                          WHERE s.problem_id = p.id AND s.user_id = :user AND s.verdict = 'AC')
                          AND (NOT :only OR EXISTS (SELECT 1 FROM practice.problem_companies c WHERE c.problem_id = p.id
                                                    AND c.company_key = practice.company_key(:company)))""")
                .param("user", userId).param("only", onlyCompany).param("company", company, Types.VARCHAR)
                .query((rs, i) -> new Candidate(rs.getLong(1), rs.getString(2), rs.getString(3), rs.getString(4),
                        strings(rs.getArray(5)), rs.getDouble(6), true, null, null))
                .list();
        Set<Long> seen = new HashSet<>(db.sql("""
                        SELECT problem_id FROM practice.submissions WHERE user_id = ?
                        UNION
                        SELECT ep.problem_id FROM practice.mock_exam_problems ep
                        JOIN practice.mock_exams e ON e.id = ep.exam_id WHERE e.user_id = ?""")
                .params(userId, userId).query(Long.class).list());
        // A company's own problems already have its mix of topics; weighing them again would drop some.
        List<Candidate> picks = MockExamComposer.compose(questions, candidates, ratings, focus, seen,
                company == null || onlyCompany ? Map.of()
                        : profiles.profile(company).map(OaProfileService.Profile::weights).orElse(Map.of()));
        if (picks.size() < questions) {
            String where = (onlyCompany ? " from " + company : "") + (onlyCompany && focus.isEmpty() ? "" : " for these topics");
            throw new Conflict(picks.isEmpty()
                    ? "no unsolved problems left" + where
                    : "only %d unsolved problems left%s; ask for fewer questions".formatted(picks.size(), where));
        }
        long id = db.sql("""
                        INSERT INTO practice.mock_exams (user_id, minutes, focus, company, ends_at)
                        VALUES (?, ?, ?, ?, now() + make_interval(mins => ?)) RETURNING id""")
                .params(userId, minutes, focus.stream().sorted().toArray(String[]::new), company, minutes)
                .query(Long.class).single();
        for (int i = 0; i < picks.size(); i++) {
            db.sql("INSERT INTO practice.mock_exam_problems (exam_id, position, problem_id) VALUES (?, ?, ?)")
                    .params(id, i + 1, picks.get(i).id()).update();
        }
        return id;
    }

    /** Ends the exam now (no-op if it already ended). Empty if it isn't the user's. */
    public Optional<Exam> finish(long userId, long id) {
        db.sql("""
                        UPDATE practice.mock_exams SET finished_at = least(now(), ends_at)
                        WHERE id = ? AND user_id = ? AND finished_at IS NULL""")
                .params(id, userId).update();
        return get(userId, id);
    }

    public Optional<Exam> active(long userId) {
        return db.sql("SELECT id FROM practice.mock_exams WHERE user_id = ? AND finished_at IS NULL AND ends_at > now()")
                .param(userId).query(Long.class).optional()
                .flatMap(id -> get(userId, id));
    }

    public Optional<Exam> get(long userId, long id) {
        record Row(long id, int minutes, List<String> focus, Instant startedAt, Instant endsAt, Instant finishedAt,
                String company) {}
        Optional<Row> row = db.sql("""
                        SELECT e.id, e.minutes, e.focus, e.started_at, e.ends_at, %s, e.company
                        FROM practice.mock_exams e WHERE e.id = ? AND e.user_id = ?""".formatted(FINISHED_AT))
                .params(id, userId)
                .query((rs, i) -> new Row(rs.getLong(1), rs.getInt(2), strings(rs.getArray(3)),
                        rs.getTimestamp(4).toInstant(), rs.getTimestamp(5).toInstant(),
                        rs.getTimestamp(6) == null ? null : rs.getTimestamp(6).toInstant(), rs.getString(7)))
                .optional();
        if (row.isEmpty()) {
            return Optional.empty();
        }
        Row e = row.get();
        // Per problem: the best submission by share of tests passed, attempts, pending, first AC.
        List<ExamProblem> problems = db.sql("""
                        SELECT ep.position, p.id, p.slug, p.title, p.difficulty, p.tags,
                               best.passed, best.total,
                               (SELECT count(*) FROM practice.submissions s WHERE s.mock_exam_id = ep.exam_id
                                  AND s.problem_id = p.id)::int AS attempts,
                               (SELECT count(*) FROM practice.submissions s WHERE s.mock_exam_id = ep.exam_id
                                  AND s.problem_id = p.id AND s.status <> 'done')::int AS pending,
                               (SELECT min(s.created_at) FROM practice.submissions s WHERE s.mock_exam_id = ep.exam_id
                                  AND s.problem_id = p.id AND s.verdict = 'AC') AS first_ac
                        FROM practice.mock_exam_problems ep
                        JOIN practice.problems p ON p.id = ep.problem_id
                        LEFT JOIN LATERAL (
                            SELECT s.passed, s.total FROM practice.submissions s
                            WHERE s.mock_exam_id = ep.exam_id AND s.problem_id = p.id AND s.status = 'done'
                              AND s.total > 0
                            ORDER BY s.passed::float / s.total DESC, s.created_at LIMIT 1) best ON true
                        WHERE ep.exam_id = ?
                        ORDER BY ep.position""")
                .param(e.id())
                .query((rs, i) -> {
                    Integer passed = (Integer) rs.getObject(7);
                    Integer total = (Integer) rs.getObject(8);
                    Timestamp ac = rs.getTimestamp(11);
                    int points = passed == null || total == null ? 0 : (int) Math.floor(100.0 * passed / total);
                    return new ExamProblem(rs.getInt(1), rs.getLong(2), rs.getString(3), rs.getString(4),
                            rs.getString(5), strings(rs.getArray(6)), points, passed, total, rs.getInt(9),
                            rs.getInt(10), ac != null,
                            ac == null ? null : Duration.between(e.startedAt(), ac.toInstant()).toSeconds());
                })
                .list();

        Set<String> tags = new LinkedHashSet<>();
        problems.forEach(p -> tags.addAll(p.tags()));
        List<Topic> topics = new ArrayList<>();
        if (!tags.isEmpty()) {
            topics = db.sql("""
                            SELECT t.slug, t.name, coalesce(m.rating, ?) FROM practice.tags t
                            LEFT JOIN practice.mastery m ON m.tag = t.slug AND m.user_id = ?
                            WHERE t.slug = ANY (?) ORDER BY t.sort""")
                    .params(MasteryMath.START, userId, tags.toArray(String[]::new))
                    .query((rs, i) -> new Topic(rs.getString(1), rs.getString(2), rs.getDouble(3),
                            MasteryMath.mastery(rs.getDouble(3))))
                    .list();
        }
        boolean active = e.finishedAt() == null;
        long remaining = active ? Math.max(0, Duration.between(Instant.now(), e.endsAt()).toSeconds()) : 0;
        int score = problems.stream().mapToInt(ExamProblem::points).sum();
        int solved = (int) problems.stream().filter(ExamProblem::solved).count();
        return Optional.of(new Exam(e.id(), active ? "active" : "finished", e.minutes(), e.focus(), e.company(),
                e.startedAt(), e.endsAt(), e.finishedAt(), remaining, problems, score, 100 * problems.size(), solved, topics));
    }

    /** Newest first; one query (score as in {@link #get}: best submission's share of tests per problem). */
    public List<ExamSummary> list(long userId, int limit) {
        return db.sql("""
                        SELECT e.id, e.minutes, e.started_at, %s AS finished_at,
                               count(ep.problem_id)::int AS questions,
                               count(ac.x)::int AS solved,
                               coalesce(sum(floor(100.0 * best.passed / best.total)), 0)::int AS score,
                               e.company
                        FROM practice.mock_exams e
                        LEFT JOIN practice.mock_exam_problems ep ON ep.exam_id = e.id
                        LEFT JOIN LATERAL (
                            SELECT s.passed, s.total FROM practice.submissions s
                            WHERE s.mock_exam_id = e.id AND s.problem_id = ep.problem_id AND s.status = 'done'
                              AND s.total > 0
                            ORDER BY s.passed::float / s.total DESC, s.created_at LIMIT 1) best ON true
                        LEFT JOIN LATERAL (
                            SELECT 1 AS x FROM practice.submissions s
                            WHERE s.mock_exam_id = e.id AND s.problem_id = ep.problem_id AND s.verdict = 'AC'
                            LIMIT 1) ac ON true
                        WHERE e.user_id = ?
                        GROUP BY e.id
                        ORDER BY e.started_at DESC, e.id DESC
                        LIMIT ?""".formatted(FINISHED_AT))
                .params(userId, Math.clamp(limit, 1, 100))
                .query((rs, i) -> {
                    Timestamp finished = rs.getTimestamp(4);
                    int questions = rs.getInt(5);
                    return new ExamSummary(rs.getLong(1), finished == null ? "active" : "finished", rs.getInt(2),
                            rs.getString(8), rs.getTimestamp(3).toInstant(), finished == null ? null : finished.toInstant(),
                            questions, rs.getInt(6), rs.getInt(7), 100 * questions);
                })
                .list();
    }

    private Map<String, Double> ratings(long userId) {
        Map<String, Double> ratings = new LinkedHashMap<>();
        db.sql("""
                        SELECT t.slug, coalesce(m.rating, ?) FROM practice.tags t
                        LEFT JOIN practice.mastery m ON m.tag = t.slug AND m.user_id = ?
                        ORDER BY t.sort""")
                .params(MasteryMath.START, userId)
                .query((rs, i) -> ratings.put(rs.getString(1), rs.getDouble(2)))
                .list();
        return ratings;
    }

    private static List<String> strings(Array a) throws SQLException {
        return a == null ? List.of() : Arrays.asList((String[]) a.getArray());
    }
}

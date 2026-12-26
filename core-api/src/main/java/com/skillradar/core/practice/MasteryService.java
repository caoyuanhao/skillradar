package com.skillradar.core.practice;

import java.sql.Array;
import java.sql.SQLException;
import java.time.Instant;
import java.time.LocalDate;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Optional;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

import com.skillradar.core.practice.MasteryMath.Schedule;

/**
 * Turns judged submissions into topic ratings and review schedules
 * (practice.mastery, practice.problem_progress), and reads them back.
 *
 * <p>Each finished submission is rated exactly once: {@link #rate} claims it
 * in practice.rated_submissions inside the same transaction as the updates.
 * The judge.results listener rates a submission as soon as it is judged; a
 * sweep ({@link #catchUp}) rates any it missed (lost message, core-api down,
 * submissions from before this existed), oldest first.
 *
 * <p>What a submission counts as:
 * <ul>
 *   <li>CE and SE: ignored (not evidence of knowing the topic);</li>
 *   <li>on an unsolved problem: an attempt, which moves the user's rating on
 *       each of the problem's topics, and on the user's first attempt also the
 *       problem's rating; an AC solves it and schedules the first review;</li>
 *   <li>on a solved problem whose review is due: a review (SM-2 step);</li>
 *   <li>anything else on a solved problem: ignored, so re-submitting a solved
 *       problem cannot raise a rating.</li>
 * </ul>
 */
@Service
public class MasteryService {

    private static final Logger log = LoggerFactory.getLogger(MasteryService.class);

    public record TagMastery(
            String tag, String name, double rating, double mastery, int attempts, int solved, Instant updatedAt) {}

    public record Overview(List<TagMastery> tags, int solved, int attempted, int reviewsDue) {}

    public record Review(
            long problemId, String slug, String title, String difficulty, LocalDate dueOn, int intervalDays,
            int reviews, Instant solvedAt) {}

    private record Sub(
            long userId, long problemId, String status, String verdict, Instant finishedAt, String difficulty,
            double offset, List<String> tags) {}

    private record Progress(int attempts, Instant solvedAt, double easiness, int repetitions, int intervalDays,
            LocalDate dueOn) {}

    private final JdbcClient db;
    private final TransactionTemplate tx;

    public MasteryService(JdbcClient db, TransactionTemplate tx) {
        this.db = db;
        this.tx = tx;
    }

    /**
     * Rates one submission. Returns what it counted as ("attempt", "review",
     * "ignored"), or empty if it is not finished yet or was already rated.
     */
    public Optional<String> rate(long submissionId) {
        return Optional.ofNullable(tx.execute(status -> rateInTx(submissionId)));
    }

    /** Rates up to {@code limit} finished submissions that were missed; returns how many were rated. */
    public int catchUp(int limit) {
        List<Long> ids = db.sql("""
                        SELECT s.id FROM practice.submissions s
                        WHERE s.status = 'done'
                          AND NOT EXISTS (SELECT 1 FROM practice.rated_submissions r WHERE r.submission_id = s.id)
                        ORDER BY s.finished_at, s.id LIMIT ?""")
                .param(limit).query(Long.class).list();
        int n = 0;
        for (long id : ids) {
            try {
                if (rate(id).isPresent()) {
                    n++;
                }
            } catch (RuntimeException e) {
                log.warn("rating submission {} failed: {}", id, e.toString());
            }
        }
        return n;
    }

    private String rateInTx(long submissionId) {
        Sub s = db.sql("""
                        SELECT s.user_id, s.problem_id, s.status, s.verdict, s.finished_at, p.difficulty,
                               p.rating_offset, p.tags
                        FROM practice.submissions s JOIN practice.problems p ON p.id = s.problem_id
                        WHERE s.id = ?""")
                .param(submissionId)
                .query((rs, i) -> new Sub(rs.getLong(1), rs.getLong(2), rs.getString(3), rs.getString(4),
                        rs.getTimestamp(5) == null ? null : rs.getTimestamp(5).toInstant(), rs.getString(6),
                        rs.getDouble(7), strings(rs.getArray(8))))
                .optional().orElse(null);
        if (s == null || !"done".equals(s.status())) {
            return null;
        }
        // Claim the submission; a concurrent rater blocks here and then finds the row.
        int claimed = db.sql("""
                        INSERT INTO practice.rated_submissions (submission_id, kind) VALUES (?, 'ignored')
                        ON CONFLICT DO NOTHING""")
                .param(submissionId).update();
        if (claimed == 0) {
            return null;
        }
        String kind = kind(s);
        db.sql("UPDATE practice.rated_submissions SET kind = ? WHERE submission_id = ?")
                .params(kind, submissionId).update();
        return kind;
    }

    private String kind(Sub s) {
        if (s.verdict() == null || "CE".equals(s.verdict()) || "SE".equals(s.verdict())) {
            return "ignored";
        }
        boolean ac = "AC".equals(s.verdict());
        Instant at = s.finishedAt() == null ? Instant.now() : s.finishedAt();
        LocalDate day = LocalDate.ofInstant(at, ZoneOffset.UTC);
        db.sql("""
                        INSERT INTO practice.problem_progress (user_id, problem_id) VALUES (?, ?)
                        ON CONFLICT DO NOTHING""")
                .params(s.userId(), s.problemId()).update();
        Progress p = db.sql("""
                        SELECT attempts, solved_at, easiness, repetitions, interval_days, due_on
                        FROM practice.problem_progress WHERE user_id = ? AND problem_id = ? FOR UPDATE""")
                .params(s.userId(), s.problemId())
                .query((rs, i) -> new Progress(rs.getInt(1),
                        rs.getTimestamp(2) == null ? null : rs.getTimestamp(2).toInstant(), rs.getDouble(3),
                        rs.getInt(4), rs.getInt(5), rs.getObject(6, LocalDate.class)))
                .single();

        if (p.solvedAt() != null) {
            if (p.dueOn() == null || day.isBefore(p.dueOn())) {
                return "ignored";
            }
            Schedule next = MasteryMath.review(new Schedule(p.easiness(), p.repetitions(), p.intervalDays()),
                    ac ? MasteryMath.REVIEW_PASSED : MasteryMath.REVIEW_FAILED);
            saveSchedule(s, next, day, true);
            return "review";
        }

        double problemRating = MasteryMath.base(s.difficulty()) + s.offset();
        Double primaryExpected = null;
        List<String> tags = s.tags();
        if (!tags.isEmpty()) {
            // Lock topic rows in a fixed order so concurrent ratings cannot deadlock.
            for (String tag : tags.stream().sorted().distinct().toList()) {
                db.sql("""
                                INSERT INTO practice.mastery (user_id, tag, rating) VALUES (?, ?, ?)
                                ON CONFLICT DO NOTHING""")
                        .params(s.userId(), tag, MasteryMath.START).update();
            }
            db.sql("SELECT tag FROM practice.mastery WHERE user_id = ? AND tag = ANY (?) ORDER BY tag FOR UPDATE")
                    .params(s.userId(), tags.toArray(String[]::new)).query(String.class).list();
            double k = MasteryMath.userK(p.attempts());
            for (int i = 0; i < tags.size(); i++) {
                String tag = tags.get(i);
                if (tags.subList(0, i).contains(tag)) {
                    continue;
                }
                double rating = db.sql("SELECT rating FROM practice.mastery WHERE user_id = ? AND tag = ?")
                        .params(s.userId(), tag).query(Double.class).single();
                double e = MasteryMath.expected(rating, problemRating);
                if (i == 0) {
                    primaryExpected = e;
                }
                double delta = k * MasteryMath.tagWeight(i) * ((ac ? 1 : 0) - e);
                db.sql("""
                                UPDATE practice.mastery SET rating = rating + ?, attempts = attempts + 1,
                                    solved = solved + ?, updated_at = now()
                                WHERE user_id = ? AND tag = ?""")
                        .params(delta, ac ? 1 : 0, s.userId(), tag).update();
            }
        }
        if (p.attempts() == 0 && primaryExpected != null) {
            // The problem learns from first attempts only: later ones are not independent.
            db.sql("UPDATE practice.problems SET rating_offset = rating_offset - ? WHERE id = ?")
                    .params(MasteryMath.PROBLEM_K * ((ac ? 1 : 0) - primaryExpected), s.problemId()).update();
        }
        if (ac) {
            Schedule first = MasteryMath.review(Schedule.NEW, MasteryMath.firstSolveQuality(p.attempts() + 1));
            db.sql("""
                            UPDATE practice.problem_progress SET attempts = attempts + 1, solved_at = ?
                            WHERE user_id = ? AND problem_id = ?""")
                    .params(java.sql.Timestamp.from(at), s.userId(), s.problemId()).update();
            saveSchedule(s, first, day, false);
        } else {
            db.sql("""
                            UPDATE practice.problem_progress SET attempts = attempts + 1, updated_at = now()
                            WHERE user_id = ? AND problem_id = ?""")
                    .params(s.userId(), s.problemId()).update();
        }
        return "attempt";
    }

    private void saveSchedule(Sub s, Schedule next, LocalDate day, boolean review) {
        db.sql("""
                        UPDATE practice.problem_progress SET easiness = ?, repetitions = ?, interval_days = ?,
                            due_on = ?, reviews = reviews + ?, updated_at = now()
                        WHERE user_id = ? AND problem_id = ?""")
                .params(next.easiness(), next.repetitions(), next.intervalDays(),
                        day.plusDays(next.intervalDays()), review ? 1 : 0, s.userId(), s.problemId())
                .update();
    }

    private static List<String> strings(Array a) throws SQLException {
        if (a == null) {
            return List.of();
        }
        return new ArrayList<>(Arrays.asList((String[]) a.getArray()));
    }

    // ------------------------------------------------------------------ reading

    public Overview overview(long userId, LocalDate today) {
        List<TagMastery> tags = db.sql("""
                        SELECT t.slug, t.name, coalesce(m.rating, ?) AS rating, coalesce(m.attempts, 0) AS attempts,
                               coalesce(m.solved, 0) AS solved, m.updated_at
                        FROM practice.tags t
                        LEFT JOIN practice.mastery m ON m.tag = t.slug AND m.user_id = ?
                        ORDER BY t.sort""")
                .params(MasteryMath.START, userId)
                .query((rs, i) -> new TagMastery(rs.getString(1), rs.getString(2), rs.getDouble(3),
                        MasteryMath.mastery(rs.getDouble(3)), rs.getInt(4), rs.getInt(5),
                        rs.getTimestamp(6) == null ? null : rs.getTimestamp(6).toInstant()))
                .list();
        record Counts(int solved, int attempted, int due) {}
        Counts c = db.sql("""
                        SELECT count(*) FILTER (WHERE solved_at IS NOT NULL),
                               count(*) FILTER (WHERE solved_at IS NULL AND attempts > 0),
                               count(*) FILTER (WHERE due_on <= ?)
                        FROM practice.problem_progress WHERE user_id = ?""")
                .params(today, userId)
                .query((rs, i) -> new Counts(rs.getInt(1), rs.getInt(2), rs.getInt(3)))
                .single();
        return new Overview(tags, c.solved(), c.attempted(), c.due());
    }

    /** Solved problems due for review on or before {@code until}, most overdue first. */
    public List<Review> reviews(long userId, LocalDate until, int limit) {
        return db.sql("""
                        SELECT p.id, p.slug, p.title, p.difficulty, g.due_on, g.interval_days, g.reviews, g.solved_at
                        FROM practice.problem_progress g JOIN practice.problems p ON p.id = g.problem_id
                        WHERE g.user_id = ? AND g.due_on <= ? AND p.status = 'published'
                        ORDER BY g.due_on, p.id LIMIT ?""")
                .params(userId, until, Math.clamp(limit, 1, 200))
                .query((rs, i) -> new Review(rs.getLong(1), rs.getString(2), rs.getString(3), rs.getString(4),
                        rs.getObject(5, LocalDate.class), rs.getInt(6), rs.getInt(7),
                        rs.getTimestamp(8).toInstant()))
                .list();
    }
}

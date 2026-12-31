package com.skillradar.core.interview;

import java.time.Instant;
import java.util.List;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

import com.fasterxml.jackson.annotation.JsonRawValue;
import com.skillradar.core.interview.InterviewClient.Evaluated;
import com.skillradar.core.interview.MockInterviewService.Conflict;
import com.skillradar.core.interview.MockInterviewService.ConsentMissing;
import com.skillradar.core.interview.MockInterviewService.LimitReached;
import com.skillradar.core.interview.MockInterviewService.NotFound;
import com.skillradar.core.interview.MockInterviewService.Session;

/**
 * Reports on finished interviews. Scoring takes up to a few minutes, longer
 * than a request should, so it runs in the background and the page asks for
 * the result. Its cost falls under the same limits as the interview.
 */
@Service
public class MockEvaluationService {

    private static final Logger log = LoggerFactory.getLogger(MockEvaluationService.class);

    /** After this a running evaluation is lost. Longer than {@link InterviewClient#SCORING_TIMEOUT}. */
    private static final String STALE = "e.status = 'running' AND e.started_at < now() - interval '4 minutes'";

    /** status: none, running, done or failed (it can be started again). report: JSON, when done. */
    public record Evaluation(String status, @JsonRawValue String report, Instant finishedAt) {}

    private final JdbcClient db;
    private final TransactionTemplate tx;
    private final InterviewClient scorer;
    private final MockInterviewService interviews;

    public MockEvaluationService(
            JdbcClient db, TransactionTemplate tx, InterviewClient scorer, MockInterviewService interviews) {
        this.db = db;
        this.tx = tx;
        this.scorer = scorer;
        this.interviews = interviews;
    }

    public Evaluation get(long userId, long id) {
        interviews.get(userId, id).orElseThrow(NotFound::new);
        return db.sql("""
                        SELECT CASE WHEN %s THEN 'failed' ELSE e.status END AS status, e.report::text AS report,
                               e.finished_at
                        FROM interview.mock_evaluations e WHERE e.session_id = ?""".formatted(STALE))
                .param(id)
                .query((rs, i) -> new Evaluation(rs.getString("status"), rs.getString("report"),
                        MockInterviewService.instant(rs.getTimestamp("finished_at"))))
                .optional().orElse(new Evaluation("none", null, null));
    }

    /** Starts scoring, unless it is running or done. */
    public Evaluation start(long userId, long id) {
        Session s = interviews.get(userId, id).orElseThrow(NotFound::new);
        Evaluation now = get(userId, id);
        if (now.status().equals("running") || now.status().equals("done")) {
            return now;
        }
        if (s.status().equals("active")) {
            throw new Conflict("finish the interview first");
        }
        if (s.turns() == 0) {
            throw new Conflict("no question was answered, so there is nothing to score");
        }
        if (!interviews.consented(userId)) {
            throw new ConsentMissing();
        }
        Double budget = tx.execute(t -> claim(userId, id));
        if (budget != null) {
            Thread.ofVirtual().name("evaluation-" + id).start(() -> run(userId, id, budget));
        }
        return get(userId, id);
    }

    /**
     * What the scoring may cost, or null when someone else just started it. A
     * user's interviews are scored one at a time: together, none of them would
     * see what the others cost, and they could pass the limits.
     */
    private Double claim(long userId, long id) {
        db.sql("SELECT id FROM core.users WHERE id = ? FOR UPDATE").param(userId).query().singleRow();
        boolean another = db.sql("""
                        SELECT EXISTS (
                            SELECT 1 FROM interview.mock_evaluations e
                            JOIN interview.mock_sessions s ON s.id = e.session_id
                            WHERE s.user_id = ? AND e.session_id <> ? AND e.status = 'running' AND NOT (%s))"""
                        .formatted(STALE))
                .params(userId, id).query(Boolean.class).single();
        if (another) {
            throw new Conflict("another of your interviews is being scored; try again when its report is done");
        }
        double left = interviews.left(userId, id);
        if (left < MockInterviewService.SCORING_RESERVE_USD) {
            throw new LimitReached("the allowance for this interview, today or this month is used up");
        }
        boolean claimed = db.sql("""
                        INSERT INTO interview.mock_evaluations AS e (session_id, status) VALUES (?, 'running')
                        ON CONFLICT (session_id) DO UPDATE SET status = 'running', started_at = now(), finished_at = NULL
                        WHERE e.status = 'failed' OR (%s)""".formatted(STALE))
                .param(id).update() == 1;
        return claimed ? left : null;
    }

    private void run(long userId, long id, double budget) {
        Evaluated result = new Evaluated(null, List.of());
        try {
            String plan = db.sql("SELECT plan::text FROM interview.mock_sessions WHERE id = ?").param(id)
                    .query(String.class).single();
            result = scorer.evaluate(plan, interviews.history(id), budget);
        } catch (RuntimeException e) { // the message could hold content, so only the kind
            log.warn("interview {}: scoring failed: {}", id, e.getClass().getSimpleName());
        }
        try {
            save(userId, id, result);
        } catch (RuntimeException e) { // the row goes stale and counts as failed
            log.error("interview {}: the report could not be stored: {}", id, e.getClass().getSimpleName());
        }
    }

    /** The interview may be gone by now; the cost counts anyway. */
    private void save(long userId, long id, Evaluated result) {
        boolean done = result.report() != null && !result.report().isNull();
        tx.executeWithoutResult(t -> {
            db.sql("""
                            UPDATE interview.mock_evaluations
                            SET status = ?, report = ?::json, rubric_version = ?, finished_at = now()
                            WHERE session_id = ? AND status = 'running'""")
                    .params(done ? "done" : "failed", done ? result.report().toString() : null,
                            done ? result.report().path("version").asString() : null, id)
                    .update();
            interviews.record(userId, id, "scoring", result.calls());
        });
        if (!done) {
            log.warn("interview {}: no usable report ({})", id,
                    result.calls().stream().map(InterviewClient.Call::outcome).toList());
        }
    }
}

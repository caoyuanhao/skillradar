package com.skillradar.core.interview;

import java.sql.Timestamp;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.Set;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

import com.skillradar.core.interview.InterviewClient.Call;
import com.skillradar.core.interview.InterviewClient.Started;
import com.skillradar.core.interview.InterviewClient.Theme;
import com.skillradar.core.interview.InterviewClient.Turn;

/**
 * Mock interviews: consent, sessions, transcripts and spending limits. What the
 * interviewer says and does comes from the interview service.
 *
 * <p>An answer is claimed first ({@code busy_until}), then sent to the
 * interviewer without a transaction or connection held - that takes seconds -
 * and stored together with the reply. If the interviewer fails, nothing is
 * stored and the same answer can be sent again.
 *
 * <p>An interview whose time is long over counts as finished on the next read,
 * so nothing has to run at the deadline.
 */
@Service
public class MockInterviewService {

    private static final Logger log = LoggerFactory.getLogger(MockInterviewService.class);

    /** Of the consent text on the page. Raise it with any change to what is sent, kept or shared. */
    public static final int CONSENT_VERSION = 2;
    public static final int MAX_ANSWER = 6000;
    static final Set<String> LEVELS = Set.of("intern", "new_grad", "mid", "senior");
    /** Interviews whose questions the next one avoids. */
    private static final int RECENT = 8;
    /** Kept back in every limit, so that a finished interview can still be scored. */
    static final double SCORING_RESERVE_USD = 0.25;
    /** What must be left to begin: enough for a long interview and its scoring. */
    static final double MIN_START_USD = 0.75;

    public static class NotFound extends RuntimeException {
        public NotFound() {
            super("interview not found");
        }
    }

    public static class Conflict extends RuntimeException {
        public Conflict(String m) {
            super(m);
        }
    }

    public static class ConsentMissing extends RuntimeException {
        public ConsentMissing() {
            super("agree to how interviews are processed first");
        }
    }

    public static class LimitReached extends RuntimeException {
        public LimitReached(String m) {
            super(m);
        }
    }

    /** availability: ready, disabled (no API key), unavailable (try later), daily_limit or monthly_limit. */
    public record Status(
            String availability, int consentVersion, boolean consented, List<Integer> minutes, List<Theme> themes) {}

    /** from: interviewer or candidate. */
    public record Message(String from, String text, Instant at) {}

    public record Session(
            long id, String kind, String status, int minutes, /* 1-based */ int question, int questions,
            /* questions, or candidate_questions near the end */ String phase, Instant startedAt, Instant finishedAt,
            long remainingSeconds, /* answers so far; sent with the next one */ int turns,
            /* an answer is with the interviewer */ boolean busy, List<Message> messages) {}

    public record Summary(
            long id, String kind, String status, int minutes, int questions, int turns, Instant startedAt,
            Instant finishedAt, /* has a report */ boolean scored) {}

    /** The last answer may come a little after the planned end; the interviewer then closes. */
    private static final String FINISHED_AT =
            "coalesce(s.finished_at, CASE WHEN s.ends_at + interval '10 minutes' <= now() THEN s.ends_at END)";

    private final JdbcClient db;
    private final TransactionTemplate tx;
    private final InterviewClient interviewer;
    private final InterviewProperties limits;

    public MockInterviewService(
            JdbcClient db, TransactionTemplate tx, InterviewClient interviewer, InterviewProperties limits) {
        this.db = db;
        this.tx = tx;
        this.interviewer = interviewer;
        this.limits = limits;
    }

    // ------------------------------------------------------------ consent

    public Status status(long userId) {
        boolean consented = consented(userId);
        InterviewClient.Status s;
        try {
            s = interviewer.status();
        } catch (InterviewClient.Unavailable e) {
            return new Status("unavailable", CONSENT_VERSION, consented, List.of(), List.of());
        }
        String limit = usedUp(userId);
        return new Status(!s.enabled() ? "disabled" : limit != null ? limit : "ready", CONSENT_VERSION, consented,
                s.minutes(), s.themes());
    }

    /** version: of the text the user agreed to. */
    public void consent(long userId, int version) {
        if (version != CONSENT_VERSION) {
            throw new Conflict("the text has changed; reload the page and read it again");
        }
        db.sql("""
                        INSERT INTO interview.consents (user_id, version) VALUES (?, ?)
                        ON CONFLICT (user_id) DO UPDATE SET version = EXCLUDED.version, accepted_at = now()""")
                .params(userId, version).update();
    }

    /** Takes consent back; an interview in progress ends. Only a scoring already under way goes on. */
    public void withdraw(long userId) {
        tx.executeWithoutResult(t -> {
            db.sql("DELETE FROM interview.consents WHERE user_id = ?").param(userId).update();
            db.sql("UPDATE interview.mock_sessions SET finished_at = now() WHERE user_id = ? AND finished_at IS NULL")
                    .param(userId).update();
        });
    }

    boolean consented(long userId) {
        return db.sql("SELECT EXISTS (SELECT 1 FROM interview.consents WHERE user_id = ? AND version = ?)")
                .params(userId, CONSENT_VERSION).query(Boolean.class).single();
    }

    // ------------------------------------------------------------ interview

    /** level: null for none; themes: empty for any. */
    public Session start(long userId, int minutes, String level, List<String> themes) {
        if (level != null && !LEVELS.contains(level)) {
            throw new IllegalArgumentException("level must be one of " + LEVELS.stream().sorted().toList());
        }
        if (!consented(userId)) {
            throw new ConsentMissing();
        }
        db.sql("""
                        UPDATE interview.mock_sessions s SET finished_at = s.ends_at
                        WHERE s.user_id = ? AND s.finished_at IS NULL AND %s IS NOT NULL""".formatted(FINISHED_AT))
                .param(userId).update();
        if (active(userId).isPresent()) {
            throw new Conflict("finish your current interview first");
        }
        String limit = usedUp(userId);
        if (limit != null) {
            throw new LimitReached(limit.equals("daily_limit")
                    ? "you have used today's interview allowance; it frees up over the next 24 hours"
                    : "this site's interview allowance for the month is used up");
        }
        List<String> recent = db.sql("""
                        SELECT unnest(r.questions) FROM (
                            SELECT questions FROM interview.mock_sessions WHERE user_id = ?
                            ORDER BY started_at DESC LIMIT ?) r""")
                .params(userId, RECENT).query(String.class).list();
        Started started = interviewer.start(minutes, level, themes, recent);
        List<String> questions = new ArrayList<>();
        started.plan().path("questions").forEach(q -> questions.add(q.path("id").asString()));
        try {
            long id = tx.execute(t -> {
                long session = db.sql("""
                                INSERT INTO interview.mock_sessions
                                    (user_id, kind, minutes, questions, plan, state, ends_at)
                                VALUES (?, 'behavioral', ?, ?, ?::json, ?::json, now() + make_interval(mins => ?))
                                RETURNING id""")
                        .params(userId, minutes, questions.toArray(String[]::new), started.plan().toString(),
                                started.turn().state().toString(), minutes)
                        .query(Long.class).single();
                insertTurn(session, 0, null, null, started.turn());
                return session;
            });
            return get(userId, id).orElseThrow();
        } catch (DuplicateKeyException e) { // a concurrent start won the one-active-interview index
            throw new Conflict("finish your current interview first");
        }
    }

    /**
     * Sends the candidate's answer to the interviewer and returns the interview
     * with the reply. turns: the number of answers the caller has seen, so an
     * answer that did arrive isn't taken a second time.
     */
    public Session answer(long userId, long id, int turns, String text) {
        String said = text == null ? "" : text.replace("\0", "").strip();
        if (said.isEmpty()) {
            throw new IllegalArgumentException("write an answer first");
        }
        if (said.length() > MAX_ANSWER) {
            throw new IllegalArgumentException("answers can have at most " + MAX_ANSWER + " characters");
        }
        if (!consented(userId)) {
            throw new ConsentMissing();
        }
        record Claim(String plan, String state, double secondsLeft) {}
        // busy_until outlasts any wait for the interviewer; it only matters if this process dies.
        Claim claim = db.sql("""
                        UPDATE interview.mock_sessions s SET busy_until = now() + interval '90 seconds'
                        WHERE s.id = ? AND s.user_id = ? AND s.turns = ? AND %s IS NULL
                          AND (s.busy_until IS NULL OR s.busy_until < now())
                        RETURNING s.plan::text, s.state::text,
                                  extract(epoch FROM s.ends_at - now())::float8 AS seconds_left"""
                        .formatted(FINISHED_AT))
                .params(id, userId, turns).query(Claim.class).optional()
                .orElseThrow(() -> refusal(userId, id, turns));
        Instant answeredAt = Instant.now();
        Turn turn;
        try {
            turn = interviewer.turn(claim.plan(), claim.state(), history(id), said, claim.secondsLeft(),
                    budget(userId, id));
        } catch (RuntimeException e) {
            db.sql("UPDATE interview.mock_sessions SET busy_until = NULL WHERE id = ? AND turns = ?")
                    .params(id, turns).update();
            throw e;
        }
        boolean saved = Boolean.TRUE.equals(tx.execute(t -> save(userId, id, turns, said, answeredAt, turn)));
        if (!saved) {
            throw new Conflict("this interview has ended");
        }
        return get(userId, id).orElseThrow(NotFound::new);
    }

    /** The conversation as the model knows it: a JSON array of messages. */
    String history(long id) {
        return db.sql("""
                        SELECT json_agg(m.value ORDER BY t.seq, m.ordinality)::text
                        FROM interview.mock_turns t, json_array_elements(t.messages) WITH ORDINALITY m
                        WHERE t.session_id = ?""")
                .param(id).query(String.class).single();
    }

    /** Why an answer could not be claimed. */
    private RuntimeException refusal(long userId, long id, int turns) {
        return get(userId, id).<RuntimeException>map(s ->
                s.status().equals("finished") ? new Conflict("this interview has ended")
                        : s.turns() != turns ? new Conflict("an earlier answer already got a reply")
                                : new Conflict("the interviewer is still replying"))
                .orElseGet(NotFound::new);
    }

    /** False if the interview was ended or deleted while the interviewer was thinking; the cost counts anyway. */
    private boolean save(long userId, long id, int turns, String said, Instant answeredAt, Turn turn) {
        boolean open = db.sql("""
                        UPDATE interview.mock_sessions
                        SET state = ?::json, turns = turns + 1, busy_until = NULL,
                            finished_at = CASE WHEN ? THEN now() END
                        WHERE id = ? AND turns = ? AND finished_at IS NULL""")
                .params(turn.state().toString(), turn.state().path("phase").asString().equals("ended"), id, turns)
                .update() == 1;
        if (open) {
            insertTurn(id, turns + 1, said, answeredAt, turn);
        }
        record(userId, id, "interview", turn.calls());
        if (turn.scripted()) {
            log.warn("interview {}: turn {} was scripted ({})", id, turns + 1,
                    turn.calls().stream().map(Call::outcome).toList());
        }
        return open;
    }

    /** purpose: interview or scoring. */
    void record(long userId, long id, String purpose, List<Call> calls) {
        for (Call c : calls) {
            // The subqueries give NULL for an interview or a user that is gone.
            db.sql("""
                            INSERT INTO interview.model_calls (user_id, session_id, purpose, model, outcome,
                                input_tokens, cache_read_tokens, cache_write_tokens, output_tokens, cost_usd,
                                latency_ms)
                            VALUES ((SELECT id FROM core.users WHERE id = ?),
                                    (SELECT id FROM interview.mock_sessions WHERE id = ?),
                                    ?, ?, ?, ?, ?, ?, ?, ?, ?)""")
                    .params(userId, id, purpose, c.model(), c.outcome(), c.inputTokens(), c.cacheReadTokens(),
                            c.cacheWriteTokens(), c.outputTokens(), c.costUsd(), c.latencyMs())
                    .update();
        }
    }

    private void insertTurn(long session, int seq, String answer, Instant answeredAt, Turn t) {
        db.sql("""
                        INSERT INTO interview.mock_turns
                            (session_id, seq, answer, answered_at, action, reason, say, scripted, messages)
                        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?::json)""")
                .params(session, seq, answer, answeredAt == null ? null : Timestamp.from(answeredAt), t.action(),
                        t.reason(), t.say(), t.scripted(), t.messages().toString())
                .update();
    }

    /** Ends the interview now (no-op if it already ended). Empty if it isn't the user's. */
    public Optional<Session> finish(long userId, long id) {
        db.sql("""
                        UPDATE interview.mock_sessions s SET finished_at = coalesce(%s, now())
                        WHERE s.id = ? AND s.user_id = ? AND s.finished_at IS NULL""".formatted(FINISHED_AT))
                .params(id, userId).update();
        return get(userId, id);
    }

    /** Deletes the interview with its transcript. What it cost still counts. */
    public void delete(long userId, long id) {
        if (db.sql("DELETE FROM interview.mock_sessions WHERE id = ? AND user_id = ?").params(id, userId).update() == 0) {
            throw new NotFound();
        }
    }

    // ------------------------------------------------------------ reading

    public Optional<Session> active(long userId) {
        return db.sql("SELECT s.id FROM interview.mock_sessions s WHERE s.user_id = ? AND %s IS NULL"
                        .formatted(FINISHED_AT))
                .param(userId).query(Long.class).optional()
                .flatMap(id -> get(userId, id));
    }

    public Optional<Session> get(long userId, long id) {
        List<Message> messages = new ArrayList<>();
        Optional<Session> session = db.sql("""
                        SELECT s.id, s.kind, s.minutes, (s.state->>'question')::int + 1 AS question,
                               cardinality(s.questions) AS questions, s.state->>'phase' AS phase, s.started_at,
                               s.ends_at, %s AS finished_at, s.turns, coalesce(s.busy_until > now(), false) AS busy
                        FROM interview.mock_sessions s WHERE s.id = ? AND s.user_id = ?""".formatted(FINISHED_AT))
                .params(id, userId)
                .query((rs, i) -> {
                    Instant finished = instant(rs.getTimestamp("finished_at"));
                    long left = Duration.between(Instant.now(), rs.getTimestamp("ends_at").toInstant()).toSeconds();
                    return new Session(rs.getLong("id"), rs.getString("kind"), finished == null ? "active" : "finished",
                            rs.getInt("minutes"), rs.getInt("question"), rs.getInt("questions"), rs.getString("phase"),
                            instant(rs.getTimestamp("started_at")), finished, finished == null ? Math.max(0, left) : 0,
                            rs.getInt("turns"), finished == null && rs.getBoolean("busy"), messages);
                })
                .optional();
        if (session.isPresent()) {
            db.sql("SELECT answer, answered_at, say, created_at FROM interview.mock_turns WHERE session_id = ? ORDER BY seq")
                    .param(id)
                    .query(rs -> {
                        if (rs.getString("answer") != null) {
                            messages.add(new Message("candidate", rs.getString("answer"),
                                    instant(rs.getTimestamp("answered_at"))));
                        }
                        messages.add(new Message("interviewer", rs.getString("say"),
                                instant(rs.getTimestamp("created_at"))));
                    });
        }
        return session;
    }

    /** Newest first. */
    public List<Summary> list(long userId, int limit) {
        return db.sql("""
                        SELECT s.id, s.kind, s.minutes, cardinality(s.questions) AS questions, s.turns, s.started_at,
                               %s AS finished_at,
                               EXISTS (SELECT 1 FROM interview.mock_evaluations e
                                       WHERE e.session_id = s.id AND e.status = 'done') AS scored
                        FROM interview.mock_sessions s WHERE s.user_id = ?
                        ORDER BY s.started_at DESC, s.id DESC LIMIT ?""".formatted(FINISHED_AT))
                .params(userId, Math.clamp(limit, 1, 100))
                .query((rs, i) -> {
                    Instant finished = instant(rs.getTimestamp("finished_at"));
                    return new Summary(rs.getLong("id"), rs.getString("kind"), finished == null ? "active" : "finished",
                            rs.getInt("minutes"), rs.getInt("questions"), rs.getInt("turns"),
                            instant(rs.getTimestamp("started_at")), finished, rs.getBoolean("scored"));
                })
                .list();
    }

    static Instant instant(Timestamp t) {
        return t == null ? null : t.toInstant();
    }

    // ------------------------------------------------------------ spending

    private record Spent(double session, double day, double month) {}

    private Spent spent(long userId, Long session) {
        return db.sql("""
                        SELECT coalesce(sum(cost_usd) FILTER (WHERE session_id = ?), 0)::float8 AS session,
                               coalesce(sum(cost_usd) FILTER (
                                   WHERE user_id = ? AND at > now() - interval '24 hours'), 0)::float8 AS day,
                               coalesce(sum(cost_usd) FILTER (
                                   WHERE at >= date_trunc('month', now(), 'UTC')), 0)::float8 AS month
                        FROM interview.model_calls
                        WHERE at >= least(date_trunc('month', now(), 'UTC'), now() - interval '24 hours')""")
                .params(session, userId).query(Spent.class).single();
    }

    /** Null if there is room for another interview, else daily_limit or monthly_limit. */
    private String usedUp(long userId) {
        Spent s = spent(userId, null);
        if (limits.maxUsdPerMonth() - s.month() < MIN_START_USD) {
            return "monthly_limit";
        }
        return limits.maxUsdPerUserDay() - s.day() < MIN_START_USD ? "daily_limit" : null;
    }

    /** What the interviewer may still spend on this interview; at nearly nothing it wraps up. */
    private double budget(long userId, long id) {
        return Math.max(0, left(userId, id) - SCORING_RESERVE_USD);
    }

    /** What is left of the tightest limit; can be negative. */
    double left(long userId, long id) {
        Spent s = spent(userId, id);
        return Math.min(limits.maxUsdPerSession() - s.session(),
                Math.min(limits.maxUsdPerUserDay() - s.day(), limits.maxUsdPerMonth() - s.month()));
    }
}

package com.skillradar.core.practice;

import java.sql.Array;
import java.sql.SQLException;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;

import com.fasterxml.jackson.annotation.JsonUnwrapped;

import com.skillradar.core.practice.StudyPlanner.Candidate;
import com.skillradar.core.practice.StudyPlanner.Deadline;
import com.skillradar.core.practice.StudyPlanner.DueReview;
import com.skillradar.core.practice.StudyPlanner.Input;
import com.skillradar.core.practice.StudyPlanner.Plan;

/**
 * Loads a user's OA deadlines, topic ratings, unsolved problems and review
 * queue, and hands them to {@link StudyPlanner}. Nothing is stored but the
 * daily budget: the plan is recomputed on every read, so it follows each
 * judged submission and each change on the application board.
 */
@Service
public class StudyPlanService {

    public static final int DEFAULT_MINUTES = 60;

    /** Board statuses still heading for an OA. */
    private static final String OPEN_STATUSES = "('wishlist', 'applied', 'oa')";

    public record Settings(int dailyMinutes) {}

    /** What a deadline company's topic weights rest on; both 0: only the mix over all OAs. */
    public record OaBasis(String company, int labelled, int reports) {}

    public record PlanView(@JsonUnwrapped Plan plan, List<OaBasis> oaBasis) {}

    private final JdbcClient db;
    private final OaProfileService profiles;

    public StudyPlanService(JdbcClient db, OaProfileService profiles) {
        this.db = db;
        this.profiles = profiles;
    }

    public Settings settings(long userId) {
        return new Settings(db.sql("SELECT daily_minutes FROM practice.study_settings WHERE user_id = ?")
                .param(userId).query(Integer.class).optional().orElse(DEFAULT_MINUTES));
    }

    public Settings saveSettings(long userId, Settings s) {
        db.sql("""
                        INSERT INTO practice.study_settings (user_id, daily_minutes) VALUES (?, ?)
                        ON CONFLICT (user_id) DO UPDATE SET daily_minutes = excluded.daily_minutes, updated_at = now()""")
                .params(userId, s.dailyMinutes()).update();
        return s;
    }

    public PlanView plan(long userId, LocalDate today, int days) {
        List<Deadline> deadlines = db.sql("""
                        SELECT id, company, title, (oa_deadline AT TIME ZONE 'UTC')::date
                        FROM core.applications
                        WHERE user_id = ? AND oa_deadline IS NOT NULL AND status IN """ + OPEN_STATUSES + """
                          AND (oa_deadline AT TIME ZONE 'UTC')::date >= ?
                        ORDER BY oa_deadline, id""")
                .params(userId, today)
                .query((rs, i) -> new Deadline(rs.getLong(1), rs.getString(2), rs.getString(3),
                        rs.getObject(4, LocalDate.class)))
                .list();

        Map<String, Double> ratings = new LinkedHashMap<>();
        db.sql("""
                        SELECT t.slug, coalesce(m.rating, ?) FROM practice.tags t
                        LEFT JOIN practice.mastery m ON m.tag = t.slug AND m.user_id = ?
                        ORDER BY t.sort""")
                .params(MasteryMath.START, userId)
                .query((rs, i) -> ratings.put(rs.getString(1), rs.getDouble(2)))
                .list();

        // Unsolved: no solved progress row and no accepted submission (one the sweeper hasn't rated yet).
        List<Candidate> candidates = db.sql("""
                        SELECT p.id, p.slug, p.title, p.difficulty, p.tags, p.rating_offset, p.origin <> 'external',
                               p.source_label, p.external_url
                        FROM practice.problems p
                        WHERE p.status = 'published'
                          AND NOT EXISTS (SELECT 1 FROM practice.problem_progress g
                                          WHERE g.problem_id = p.id AND g.user_id = ? AND g.solved_at IS NOT NULL)
                          AND NOT EXISTS (SELECT 1 FROM practice.submissions s
                                          WHERE s.problem_id = p.id AND s.user_id = ? AND s.verdict = 'AC')""")
                .params(userId, userId)
                .query((rs, i) -> new Candidate(rs.getLong(1), rs.getString(2), rs.getString(3), rs.getString(4),
                        strings(rs.getArray(5)), rs.getDouble(6), rs.getBoolean(7), rs.getString(8),
                        rs.getString(9)))
                .list();

        List<DueReview> reviews = db.sql("""
                        SELECT p.id, p.slug, p.title, p.difficulty, g.due_on
                        FROM practice.problem_progress g JOIN practice.problems p ON p.id = g.problem_id
                        WHERE g.user_id = ? AND g.due_on <= ? AND p.status = 'published'""")
                .params(userId, today.plusDays(StudyPlanner.MAX_DAYS))
                .query((rs, i) -> new DueReview(rs.getLong(1), rs.getString(2), rs.getString(3), rs.getString(4),
                        rs.getObject(5, LocalDate.class)))
                .list();

        Map<String, Map<String, Double>> weights = new HashMap<>();
        List<OaBasis> basis = new ArrayList<>();
        for (String company : deadlines.stream().map(Deadline::company).distinct().toList()) {
            profiles.profile(company).ifPresent(p -> {
                weights.put(company, p.weights());
                basis.add(new OaBasis(company, p.labelled(), p.reports()));
            });
        }
        return new PlanView(StudyPlanner.plan(new Input(today, settings(userId).dailyMinutes(), days, deadlines, ratings,
                candidates, reviews, weights::get)), basis);
    }

    /**
     * Marks an external (link-only) problem done or not done. Returns empty if
     * there is no such published problem, false if it is judged here (those
     * are solved by submitting).
     */
    public Optional<Boolean> markDone(long userId, String slug, boolean done) {
        Optional<Boolean> external = db.sql(
                        "SELECT origin = 'external' FROM practice.problems WHERE slug = ? AND status = 'published'")
                .param(slug).query(Boolean.class).optional();
        if (external.isEmpty() || !external.get()) {
            return external;
        }
        if (done) {
            db.sql("""
                            INSERT INTO practice.problem_progress (user_id, problem_id, solved_at, self_reported)
                            SELECT ?, id, now(), true FROM practice.problems WHERE slug = ?
                            ON CONFLICT (user_id, problem_id) DO NOTHING""")
                    .params(userId, slug).update();
        } else {
            db.sql("""
                            DELETE FROM practice.problem_progress
                            WHERE user_id = ? AND self_reported
                              AND problem_id = (SELECT id FROM practice.problems WHERE slug = ?)""")
                    .params(userId, slug).update();
        }
        return Optional.of(true);
    }

    private static List<String> strings(Array a) throws SQLException {
        return a == null ? List.of() : Arrays.asList((String[]) a.getArray());
    }
}

package com.skillradar.core.profile;

import java.time.Duration;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseCookie;
import org.springframework.http.ResponseEntity;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.auth.AuthController;
import com.skillradar.core.auth.AuthService;
import com.skillradar.core.resume.ObjectStore;

/** The user's own data: export everything, or delete the account and its files. */
@RestController
@RequestMapping("/api/v1/me")
public class AccountController {

    private static final Logger log = LoggerFactory.getLogger(AccountController.class);

    public record DeleteRequest(@NotBlank String password) {}

    private final JdbcClient jdbc;
    private final PasswordEncoder passwords;
    private final ObjectStore store;

    public AccountController(JdbcClient jdbc, PasswordEncoder passwords, ObjectStore store) {
        this.jdbc = jdbc;
        this.passwords = passwords;
        this.store = store;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    /** Rows as maps, with SQL arrays turned into lists so they serialize as JSON arrays. */
    private List<Map<String, Object>> rows(String sql, long user) {
        List<Map<String, Object>> rows = jdbc.sql(sql).param(user).query().listOfRows();
        for (Map<String, Object> row : rows) {
            row.replaceAll((k, v) -> {
                if (v instanceof java.sql.Array a) {
                    try {
                        return List.of((Object[]) a.getArray());
                    } catch (java.sql.SQLException e) {
                        throw new IllegalStateException(e);
                    }
                }
                return v;
            });
        }
        return rows;
    }

    @GetMapping("/export")
    public ResponseEntity<Map<String, Object>> export(@AuthenticationPrincipal Jwt jwt) {
        long u = uid(jwt);
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("exportedAt", Instant.now());
        out.put("account", rows("SELECT id, email, display_name, created_at FROM core.users WHERE id = ?", u));
        out.put("preferences", rows("SELECT family, level, updated_at FROM core.user_preferences WHERE user_id = ?", u));
        out.put("skills", rows("SELECT skill_id, state, source, evidence, created_at, updated_at"
                + " FROM core.user_skills WHERE user_id = ? ORDER BY skill_id", u));
        out.put("resumes", rows("SELECT id, filename, size_bytes, created_at, detected::text AS detected, text"
                + " FROM core.resumes WHERE user_id = ? ORDER BY created_at", u));
        out.put("applications", rows("SELECT * FROM core.applications WHERE user_id = ? ORDER BY created_at", u));
        out.put("applicationEvents", rows("SELECT e.* FROM core.application_events e"
                + " JOIN core.applications a ON a.id = e.application_id WHERE a.user_id = ? ORDER BY e.at", u));
        out.put("watchlist", rows("SELECT id, target_type, target_id, created_at FROM core.watchlist"
                + " WHERE user_id = ? ORDER BY created_at", u));
        out.put("submissions", rows("SELECT s.id, p.slug AS problem, s.language, s.source, s.status, s.verdict,"
                + " s.passed, s.total, s.time_ms, s.memory_kb, s.created_at, s.finished_at, s.mock_exam_id FROM practice.submissions s"
                + " JOIN practice.problems p ON p.id = s.problem_id WHERE s.user_id = ? ORDER BY s.created_at", u));
        out.put("mastery", rows("SELECT tag, rating, attempts, solved, updated_at FROM practice.mastery"
                + " WHERE user_id = ? ORDER BY tag", u));
        out.put("problemProgress", rows("SELECT p.slug AS problem, g.attempts, g.solved_at, g.easiness,"
                + " g.repetitions, g.interval_days, g.due_on, g.reviews, g.self_reported FROM practice.problem_progress g"
                + " JOIN practice.problems p ON p.id = g.problem_id WHERE g.user_id = ? ORDER BY p.slug", u));
        out.put("studySettings", rows("SELECT daily_minutes, updated_at FROM practice.study_settings"
                + " WHERE user_id = ?", u));
        out.put("mockExams", rows("SELECT e.id, e.minutes, e.focus, e.company, e.started_at, e.ends_at, e.finished_at,"
                + " (SELECT array_agg(p.slug ORDER BY ep.position) FROM practice.mock_exam_problems ep"
                + " JOIN practice.problems p ON p.id = ep.problem_id WHERE ep.exam_id = e.id) AS problems"
                + " FROM practice.mock_exams e WHERE e.user_id = ? ORDER BY e.started_at", u));
        out.put("oaReports", rows("SELECT id, company, taken_on, platform, minutes, questions::text AS questions,"
                + " created_at FROM practice.oa_reports WHERE user_id = ? ORDER BY taken_on, id", u));
        out.put("interviewConsent", rows("SELECT version, accepted_at FROM interview.consents WHERE user_id = ?", u));
        out.put("mockInterviews", rows("SELECT id, kind, minutes, questions, started_at, ends_at, finished_at"
                + " FROM interview.mock_sessions WHERE user_id = ? ORDER BY started_at", u));
        // The interviewer's notes join the export when the interview is over.
        out.put("mockInterviewTurns", rows("SELECT t.session_id, t.seq, t.answer, t.answered_at, t.action,"
                + " CASE WHEN s.finished_at IS NOT NULL THEN t.reason END AS reason, t.say, t.scripted, t.created_at"
                + " FROM interview.mock_turns t JOIN interview.mock_sessions s ON s.id = t.session_id"
                + " WHERE s.user_id = ? ORDER BY t.session_id, t.seq", u));
        out.put("mockEvaluations", rows("SELECT e.session_id, e.status, e.rubric_version, e.report::text AS report,"
                + " e.started_at, e.finished_at FROM interview.mock_evaluations e"
                + " JOIN interview.mock_sessions s ON s.id = e.session_id WHERE s.user_id = ? ORDER BY e.session_id", u));
        out.put("interviewModelCalls", rows("SELECT at, session_id, purpose, model, outcome, input_tokens, cache_read_tokens,"
                + " cache_write_tokens, output_tokens, cost_usd, latency_ms FROM interview.model_calls"
                + " WHERE user_id = ? ORDER BY at, id", u));
        out.put("notifications", rows("SELECT id, type, reason, job_id, company, title, version, created_at, read_at"
                + " FROM core.notifications WHERE user_id = ? ORDER BY created_at", u));
        return ResponseEntity.ok()
                .header(HttpHeaders.CONTENT_DISPOSITION, "attachment; filename=\"skillradar-export.json\"")
                .header(HttpHeaders.CACHE_CONTROL, "no-store")
                .body(out);
    }

    /**
     * Deletes the account. Résumé files are removed from object storage first;
     * then the user row, which cascades to every other table. Only what the
     * user's interviews cost remains, without the user (interview.model_calls).
     */
    @DeleteMapping
    public ResponseEntity<Void> delete(@AuthenticationPrincipal Jwt jwt, @Valid @RequestBody DeleteRequest req) {
        long u = uid(jwt);
        String hash = jdbc.sql("SELECT password_hash FROM core.users WHERE id = ?").param(u).query(String.class)
                .optional().orElseThrow(AuthService.BadCredentials::new);
        if (!passwords.matches(req.password(), hash)) {
            throw new AuthService.BadCredentials();
        }
        List<String> keys = jdbc.sql("SELECT object_key FROM core.resumes WHERE user_id = ?").param(u)
                .query(String.class).list();
        for (String key : keys) {
            store.delete(key); // fails the request (503) rather than leaving files behind
        }
        jdbc.sql("DELETE FROM core.users WHERE id = ?").param(u).update();
        log.info("account {} deleted ({} résumé files removed)", u, keys.size());
        ResponseCookie clear = ResponseCookie.from(AuthController.REFRESH_COOKIE, "")
                .httpOnly(true).sameSite("Strict").path("/api/v1/auth").maxAge(Duration.ZERO).build();
        return ResponseEntity.noContent().header(HttpHeaders.SET_COOKIE, clear.toString()).build();
    }
}

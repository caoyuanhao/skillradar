package com.skillradar.core.practice;

import java.sql.Array;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;

/** Read side of the problem bank (practice.problems), with the caller's progress. */
@Service
public class ProblemService {

    public record Tag(String slug, String name, int problems) {}

    public record Company(String name, int problems) {}

    /**
     * status: "solved" (an accepted submission, or an external problem marked done), "attempted", or null.
     * companies: whose OAs it was reported in, if known.
     */
    public record Summary(
            long id, String slug, String title, String difficulty, List<String> tags, List<String> companies,
            String origin, String externalUrl, String sourceLabel, boolean judgeable, String status) {}

    public record Page(List<Summary> items, int total, int page, int size) {}

    public record Sample(String input, String output) {}

    public record Language(String id, String name, String timeLimit) {}

    /**
     * starter: the function or class to complete, for problems judged by unit tests; null when the solution is a
     * whole program. Those have visibleTests (names) instead of samples.
     */
    public record Detail(
            long id, String slug, String title, String difficulty, List<String> tags, List<String> companies,
            String origin, String externalUrl, String sourceLabel, boolean judgeable, String status, String statement,
            Integer timeLimitMs, Integer memoryLimitMb, String checker, String starter, List<Sample> samples,
            List<String> visibleTests, int hiddenTests,
            List<Language> languages, List<SubmissionService.Summary> recentSubmissions,
            /* withdrawn from the bank: readable (history links to it), not submittable */ boolean retired) {}

    public static final List<String> DIFFICULTIES = List.of("easy", "medium", "hard");

    // Mirrors the judge's per-language time factors (judge/internal/sandbox/languages.go).
    private static List<Language> languages(int baseMs) {
        return List.of(
                new Language("cpp", "C++ (g++ 14, GNU++20)", baseMs + " ms"),
                new Language("java", "Java (OpenJDK 25)", (2 * baseMs + 500) + " ms"),
                new Language("python", "Python 3.13", (5 * baseMs) + " ms"));
    }

    private static List<String> strings(ResultSet rs, String column) throws SQLException {
        Array a = rs.getArray(column);
        return a == null ? List.of() : List.of((String[]) a.getArray());
    }

    private static Summary summary(ResultSet rs, int i) throws SQLException {
        return new Summary(rs.getLong("id"), rs.getString("slug"), rs.getString("title"), rs.getString("difficulty"),
                strings(rs, "tags"), strings(rs, "companies"), rs.getString("origin"), rs.getString("external_url"),
                rs.getString("source_label"), rs.getBoolean("judgeable"), rs.getString("status"));
    }

    private final JdbcClient db;
    private final SubmissionService submissions;

    public ProblemService(JdbcClient db, SubmissionService submissions) {
        this.db = db;
        this.submissions = submissions;
    }

    public List<Tag> tags() {
        return db.sql("""
                        SELECT t.slug, t.name, count(p.id)::int AS problems
                        FROM practice.tags t
                        LEFT JOIN practice.problems p ON p.status = 'published' AND t.slug = ANY (p.tags)
                        GROUP BY t.slug, t.name, t.sort ORDER BY t.sort""")
                .query(Tag.class).list();
    }

    /** Companies that label at least one problem, by name. */
    public List<Company> companies() {
        return db.sql("""
                        SELECT mode() WITHIN GROUP (ORDER BY c.company) AS name, count(*)::int AS problems
                        FROM practice.problem_companies c
                        JOIN practice.problems p ON p.id = c.problem_id AND p.status = 'published'
                        GROUP BY c.company_key ORDER BY lower(mode() WITHIN GROUP (ORDER BY c.company))""")
                .query(Company.class).list();
    }

    /** User progress per problem, as a lateral subquery (null user: no progress). */
    private static final String STATUS = """
            (SELECT CASE WHEN bool_or(s.verdict = 'AC') OR EXISTS (SELECT 1 FROM practice.problem_progress g
                 WHERE g.problem_id = p.id AND g.user_id = :user AND g.self_reported) THEN 'solved'
             WHEN count(*) > 0 THEN 'attempted' END
             FROM practice.submissions s WHERE s.problem_id = p.id AND s.user_id = :user) AS status""";

    private static final String SUMMARY_COLUMNS = """
            p.id, p.slug, p.title, p.difficulty, p.tags, p.origin, p.external_url, p.source_label,
            ARRAY(SELECT c.company FROM practice.problem_companies c WHERE c.problem_id = p.id
                  ORDER BY lower(c.company)) AS companies,
            p.origin <> 'external' AS judgeable,""" + STATUS;

    /**
     * @param company only problems reported at this company, or null for all
     * @param kind "practice" (judged here), "external" (links), or null for both
     * @param status "solved", "attempted", "todo" or null; ignored without a user
     */
    public Page list(Long userId, String tag, String company, String difficulty, String kind, String query,
            String status, int page, int size) {
        List<String> where = new ArrayList<>(List.of("p.status = 'published'"));
        Map<String, Object> params = new java.util.HashMap<>();
        params.put("user", userId == null ? -1L : userId);
        if (tag != null && !tag.isBlank()) {
            where.add(":tag = ANY (p.tags)");
            params.put("tag", tag);
        }
        if (company != null && !company.isBlank()) {
            where.add("""
                    EXISTS (SELECT 1 FROM practice.problem_companies c WHERE c.problem_id = p.id
                            AND c.company_key = practice.company_key(:company))""");
            params.put("company", company);
        }
        if (difficulty != null && !difficulty.isBlank()) {
            if (!DIFFICULTIES.contains(difficulty)) {
                throw new IllegalArgumentException("difficulty must be one of " + DIFFICULTIES);
            }
            where.add("p.difficulty = :difficulty");
            params.put("difficulty", difficulty);
        }
        if ("practice".equals(kind)) {
            where.add("p.origin <> 'external'");
        } else if ("external".equals(kind)) {
            where.add("p.origin = 'external'");
        } else if (kind != null && !kind.isBlank()) {
            throw new IllegalArgumentException("kind must be practice or external");
        }
        if (query != null && !query.isBlank()) {
            where.add("(p.title ILIKE :q OR p.slug ILIKE :q OR p.source_label ILIKE :q)");
            params.put("q", "%" + query.strip().replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_") + "%");
        }
        String filtered = "SELECT " + SUMMARY_COLUMNS + " FROM practice.problems p WHERE " + String.join(" AND ", where);
        String outer = "SELECT * FROM (" + filtered + ") x";
        if (userId != null && status != null && !status.isBlank()) {
            outer += switch (status) {
                case "solved" -> " WHERE status = 'solved'";
                case "attempted" -> " WHERE status = 'attempted'";
                case "todo" -> " WHERE status IS NULL";
                default -> throw new IllegalArgumentException("status must be solved, attempted or todo");
            };
        }
        int total = db.sql("SELECT count(*) FROM (" + outer + ") c").params(params).query(Integer.class).single();
        int s = Math.clamp(size, 1, 100);
        int pg = Math.max(page, 0);
        params.put("limit", s);
        params.put("offset", (long) pg * s); // long: page * size can overflow an int
        // Practice problems first, then by difficulty and title.
        List<Summary> items = db.sql(outer + " " + """
                        ORDER BY judgeable DESC, array_position(ARRAY['easy','medium','hard'], difficulty), title, id
                        LIMIT :limit OFFSET :offset""")
                .params(params).query(ProblemService::summary).list();
        return new Page(items, total, pg, s);
    }

    public Optional<Detail> get(String slug, Long userId) {
        record Row(Summary p, String statement, int timeLimitMs, int memoryLimitMb, String checker, boolean retired,
                String unitLanguage, String starter) {}
        Optional<Row> row = db.sql("SELECT " + SUMMARY_COLUMNS + """
                        , p.statement, p.time_limit_ms, p.memory_limit_mb, COALESCE(p.checker->>'mode', 'tokens') AS checker,
                          p.status = 'retired' AS retired, u.language AS unit_language, u.starter
                        FROM practice.problems p LEFT JOIN practice.unit_tests u ON u.problem_id = p.id
                        WHERE p.slug = :slug AND p.status IN ('published', 'retired')""")
                .param("slug", slug).param("user", userId == null ? -1L : userId)
                .query((rs, i) -> new Row(summary(rs, i), rs.getString("statement"), rs.getInt("time_limit_ms"),
                        rs.getInt("memory_limit_mb"), rs.getString("checker"), rs.getBoolean("retired"),
                        rs.getString("unit_language"), rs.getString("starter")))
                .optional();
        return row.map(r -> {
            Summary p = r.p();
            List<Sample> samples = List.of();
            int hidden = 0;
            if (p.judgeable()) {
                samples = db.sql("""
                                SELECT input, expected AS output FROM practice.test_cases
                                WHERE problem_id = ? AND is_sample ORDER BY ordinal""")
                        .param(p.id()).query(Sample.class).list();
                hidden = db.sql("SELECT count(*) FROM practice.test_cases WHERE problem_id = ? AND NOT is_sample")
                        .param(p.id()).query(Integer.class).single();
            }
            List<SubmissionService.Summary> recent = userId == null ? List.of() : submissions.list(userId, p.id(), 5);
            boolean judged = p.judgeable();
            boolean unit = r.unitLanguage() != null;
            List<Language> languages = !judged ? List.of() : languages(r.timeLimitMs()).stream()
                    .filter(l -> !unit || l.id().equals(r.unitLanguage())).toList();
            return new Detail(p.id(), p.slug(), p.title(), p.difficulty(), p.tags(), p.companies(), p.origin(),
                    p.externalUrl(), p.sourceLabel(), judged, p.status(), judged ? r.statement() : null,
                    judged ? r.timeLimitMs() : null, judged ? r.memoryLimitMb() : null, judged ? r.checker() : null,
                    r.starter(), unit ? List.of() : samples, unit ? samples.stream().map(Sample::input).toList() : List.of(),
                    hidden, languages, recent, r.retired());
        });
    }
}

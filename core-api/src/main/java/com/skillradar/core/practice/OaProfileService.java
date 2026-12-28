package com.skillradar.core.practice;

import java.time.Instant;
import java.time.LocalDate;
import java.time.YearMonth;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;

import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;

import com.fasterxml.jackson.annotation.JsonIgnore;
import com.skillradar.core.practice.OaProfiles.Child;
import com.skillradar.core.practice.OaProfiles.Evidence;
import com.skillradar.core.practice.OaProfiles.Prior;

import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.json.JsonMapper;

/**
 * Company OA profiles and the user reports that feed them. Profiles are
 * computed on read from practice.oa_index* (loaded by analytics.oa.index) and
 * practice.oa_reports. Companies match by practice.company_key(name).
 *
 * <p>Reports hold labels only. The company name is the one free text; it is
 * shown back to its author and never to anyone else.
 */
@Service
public class OaProfileService {

    public static final int MAX_COMPANY = 200;
    public static final int MAX_REPORTS = 200;
    public static final int MAX_QUESTIONS = 10;
    public static final int MAX_TOPICS = 5;
    public static final Set<String> PLATFORMS = Set.of("codesignal", "hackerrank", "codility", "hackerearth",
            "coderpad", "leetcode", "company", "other", "unknown");
    private static final Set<String> DIFFICULTIES = Set.of("easy", "medium", "hard");
    private static final YearMonth EARLIEST = YearMonth.of(2015, 1);

    private static final JsonMapper JSON = JsonMapper.builder().build();
    private static final TypeReference<LinkedHashMap<String, Double>> SHARES = new TypeReference<>() {};
    private static final TypeReference<LinkedHashMap<String, Integer>> COUNTS = new TypeReference<>() {};
    private static final TypeReference<LinkedHashMap<String, Child>> CHILDREN = new TypeReference<>() {};
    private static final TypeReference<List<ReportQuestion>> QUESTIONS = new TypeReference<>() {};

    public static class Conflict extends RuntimeException {
        public Conflict(String m) {
            super(m);
        }
    }

    /** difficulty: easy, medium, hard, or null when the user can't say. */
    public record ReportQuestion(List<String> topics, String difficulty) {}

    public record NewReport(
            String company, YearMonth takenOn, String platform, Integer minutes, List<ReportQuestion> questions) {}

    public record Report(
            long id, String company, String takenOn, String platform, Integer minutes, List<ReportQuestion> questions,
            Instant createdAt) {}

    /** share: of the company's coding questions; typical: the same over all OAs. */
    public record TopicShare(String tag, String name, double share, double typical) {}

    public record Source(String name, String url, String license, LocalDate asOf) {}

    /**
     * known: false when neither the index nor any report has the company, so
     * the topics are just the mix over all OAs. indexed: OA questions of any
     * kind in the index; labelled: coding questions with topics, index and
     * reports together (what the topic shares rest on). minutes and questions
     * per OA are medians over reports, null without any.
     */
    public record Profile(
            String company, boolean known, int indexed, int labelled, int reports, String lastReported,
            List<TopicShare> topics, Map<String, Integer> difficulty, Map<String, Integer> formats,
            Map<String, Integer> platforms, Integer minutes, Integer questions, Source source,
            /* for the planner, see OaProfiles.weights */ @JsonIgnore Map<String, Double> weights) {}

    public record CompanySummary(String name, int questions, int labelled, String lastReported) {}

    private record Index(Prior prior, Source source) {}

    private record Company(String name, int questions, int coding, int labelled, int design,
            Map<String, Integer> topics, Map<String, Integer> difficulty, Map<String, Integer> formats,
            String lastReported) {}

    private record Row(long user, String platform, Integer minutes, List<ReportQuestion> questions) {}

    private final JdbcClient db;

    public OaProfileService(JdbcClient db) {
        this.db = db;
    }

    /** Empty when no index is loaded: then there is no mix to fall back on. */
    public Optional<Profile> profile(String company) {
        Optional<Index> index = index();
        if (index.isEmpty()) {
            return Optional.empty();
        }
        Prior prior = index.get().prior();
        Optional<Company> c = db.sql("""
                        SELECT name, questions, coding, labelled, design, topics::text, difficulty::text,
                               formats::text, last_reported
                        FROM practice.oa_index_companies WHERE company_key = practice.company_key(?)""")
                .param(company)
                .query((rs, i) -> new Company(rs.getString(1), rs.getInt(2), rs.getInt(3), rs.getInt(4), rs.getInt(5),
                        JSON.readValue(rs.getString(6), COUNTS), JSON.readValue(rs.getString(7), COUNTS),
                        JSON.readValue(rs.getString(8), COUNTS), rs.getString(9)))
                .optional();
        List<Row> reports = db.sql("""
                        SELECT user_id, platform, minutes, questions::text FROM practice.oa_reports
                        WHERE company_key = practice.company_key(?) ORDER BY user_id, id""")
                .param(company)
                .query((rs, i) -> new Row(rs.getLong(1), rs.getString(2), (Integer) rs.getObject(3),
                        JSON.readValue(rs.getString(4), QUESTIONS)))
                .list();

        Evidence evidence = c.map(x -> {
            Map<String, Double> n = new LinkedHashMap<>();
            x.topics().forEach((t, k) -> n.put(t, k.doubleValue()));
            return new Evidence(x.coding(), x.labelled(), x.design(), n);
        }).orElse(Evidence.NONE);
        Map<Long, List<Set<String>>> byUser = new LinkedHashMap<>();
        Map<String, Integer> difficulty = new TreeMap<>(c.map(Company::difficulty).orElse(Map.of()));
        Map<String, Integer> platforms = new TreeMap<>();
        List<Integer> minutes = new ArrayList<>();
        int labelled = c.map(Company::labelled).orElse(0);
        for (Row r : reports) {
            for (ReportQuestion q : r.questions()) {
                Set<String> topics = new HashSet<>(q.topics());
                byUser.computeIfAbsent(r.user(), k -> new ArrayList<>()).add(topics);
                if (!topics.isEmpty() && !topics.contains(OaProfiles.DESIGN)) {
                    labelled++;
                }
                if (q.difficulty() != null) {
                    difficulty.merge(q.difficulty(), 1, Integer::sum);
                }
            }
            if (!r.platform().equals("unknown")) {
                platforms.merge(r.platform(), 1, Integer::sum);
            }
            if (r.minutes() != null) {
                minutes.add(r.minutes());
            }
        }
        for (List<Set<String>> questions : byUser.values()) {
            evidence = evidence.plus(OaProfiles.ofUser(questions, prior.children()));
        }

        Map<String, Double> shares = OaProfiles.shares(prior, evidence);
        Map<String, Double> typical = OaProfiles.shares(prior, Evidence.NONE);
        List<TopicShare> topics = db.sql("SELECT slug, name FROM practice.tags ORDER BY sort")
                .query((rs, i) -> new TopicShare(rs.getString(1), rs.getString(2),
                        shares.getOrDefault(rs.getString(1), 0.0), typical.getOrDefault(rs.getString(1), 0.0)))
                .list().stream()
                .sorted((a, b) -> Double.compare(b.share(), a.share()))
                .toList();
        return Optional.of(new Profile(c.map(Company::name).orElse(company.strip()), c.isPresent() || !reports.isEmpty(),
                c.map(Company::questions).orElse(0), labelled, reports.size(),
                c.map(Company::lastReported).orElse(null), topics, difficulty,
                c.map(Company::formats).orElse(Map.of()), platforms, OaProfiles.median(minutes),
                OaProfiles.median(reports.stream().map(r -> r.questions().size()).toList()), index.get().source(),
                OaProfiles.weights(shares)));
    }

    private Optional<Index> index() {
        return db.sql("""
                        SELECT prior_strength, design_share, prior::text, children::text, source, source_url, license,
                               as_of
                        FROM practice.oa_index""")
                .query((rs, i) -> new Index(
                        new Prior(rs.getDouble(1), rs.getDouble(2), JSON.readValue(rs.getString(3), SHARES),
                                JSON.readValue(rs.getString(4), CHILDREN)),
                        new Source(rs.getString(5), rs.getString(6), rs.getString(7), rs.getObject(8, LocalDate.class))))
                .optional();
    }

    /** Companies in the index, most OA questions first; q matches any part of the name. */
    public List<CompanySummary> companies(String q, int limit) {
        return db.sql("""
                        SELECT name, questions, labelled, last_reported FROM practice.oa_index_companies
                        WHERE position(lower(?) IN lower(name)) > 0
                        ORDER BY questions DESC, name LIMIT ?""")
                .params(q.strip(), Math.clamp(limit, 1, 500))
                .query((rs, i) -> new CompanySummary(rs.getString(1), rs.getInt(2), rs.getInt(3), rs.getString(4)))
                .list();
    }

    // ------------------------------------------------------------------ reports

    private static final String SELECT_REPORT = """
            SELECT id, company, to_char(taken_on, 'YYYY-MM'), platform, minutes, questions::text, created_at
            FROM practice.oa_reports""";

    private static Report report(java.sql.ResultSet rs, int i) throws java.sql.SQLException {
        return new Report(rs.getLong(1), rs.getString(2), rs.getString(3), rs.getString(4),
                (Integer) rs.getObject(5), JSON.readValue(rs.getString(6), QUESTIONS), rs.getTimestamp(7).toInstant());
    }

    public List<Report> reports(long userId) {
        return db.sql(SELECT_REPORT + " WHERE user_id = ? ORDER BY taken_on DESC, id DESC")
                .param(userId).query(OaProfileService::report).list();
    }

    public Report add(long userId, NewReport r) {
        NewReport ok = check(r);
        int count = db.sql("SELECT count(*) FROM practice.oa_reports WHERE user_id = ?").param(userId)
                .query(Integer.class).single();
        if (count >= MAX_REPORTS) {
            throw new Conflict("you already have %d reports".formatted(MAX_REPORTS));
        }
        try {
            long id = db.sql("""
                            INSERT INTO practice.oa_reports (user_id, company, taken_on, platform, minutes, questions)
                            VALUES (?, ?, ?, ?, ?, ?::jsonb) RETURNING id""")
                    .params(userId, ok.company(), ok.takenOn().atDay(1), ok.platform(), ok.minutes(),
                            JSON.writeValueAsString(ok.questions()))
                    .query(Long.class).single();
            return db.sql(SELECT_REPORT + " WHERE id = ?").param(id).query(OaProfileService::report).single();
        } catch (DuplicateKeyException e) {
            throw new Conflict("you already reported this company's OA for that month; delete it to report again");
        }
    }

    public boolean delete(long userId, long id) {
        return db.sql("DELETE FROM practice.oa_reports WHERE id = ? AND user_id = ?").params(id, userId).update() > 0;
    }

    private NewReport check(NewReport r) {
        require(r.company() != null && !r.company().isBlank(), "company is required");
        String company = r.company().strip();
        require(company.length() <= MAX_COMPANY, "company name is too long");
        require(r.takenOn() != null, "takenOn is required (YYYY-MM)");
        // A day of slack: the user's month can start before UTC's.
        YearMonth latest = YearMonth.from(LocalDate.now(ZoneOffset.UTC).plusDays(1));
        require(!r.takenOn().isAfter(latest) && !r.takenOn().isBefore(EARLIEST),
                "takenOn must be between %s and this month".formatted(EARLIEST));
        String platform = r.platform() == null ? "unknown" : r.platform();
        require(PLATFORMS.contains(platform), "unknown platform");
        require(r.minutes() == null || r.minutes() >= 10 && r.minutes() <= 600, "minutes must be between 10 and 600");
        require(r.questions() != null && !r.questions().isEmpty() && r.questions().size() <= MAX_QUESTIONS,
                "give 1 to %d questions".formatted(MAX_QUESTIONS));
        Set<String> tags = new HashSet<>(db.sql("SELECT slug FROM practice.tags").query(String.class).list());
        List<ReportQuestion> questions = new ArrayList<>();
        for (ReportQuestion q : r.questions()) {
            require(q != null, "a question is empty");
            List<String> topics = q.topics() == null ? List.of() : q.topics().stream().distinct().toList();
            require(topics.size() <= MAX_TOPICS, "at most %d topics per question".formatted(MAX_TOPICS));
            // Closed lists only: nothing typed by the user gets in here.
            require(topics.stream().allMatch(t -> t != null && tags.contains(t)), "unknown topic");
            require(q.difficulty() == null || DIFFICULTIES.contains(q.difficulty()), "unknown difficulty");
            questions.add(new ReportQuestion(topics, q.difficulty()));
        }
        return new NewReport(company, r.takenOn(), platform, r.minutes(), questions);
    }

    private static void require(boolean ok, String message) {
        if (!ok) {
            throw new IllegalArgumentException(message);
        }
    }
}

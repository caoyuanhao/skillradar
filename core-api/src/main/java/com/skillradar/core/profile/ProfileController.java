package com.skillradar.core.profile;

import java.util.List;
import java.util.Locale;
import java.util.Map;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotNull;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.resume.UserSkillRepository;
import com.skillradar.core.trends.AnalyticsHttp;
import com.skillradar.core.trends.TrendEnums.Family;
import com.skillradar.core.trends.TrendEnums.Level;

import tools.jackson.core.JacksonException;
import tools.jackson.databind.DeserializationFeature;
import tools.jackson.databind.PropertyNamingStrategies;
import tools.jackson.databind.json.JsonMapper;

/** The user's target role and the learning priorities that follow from it. */
@RestController
@RequestMapping("/api/v1/me")
public class ProfileController {

    public record Preferences(@NotNull Family family, @NotNull Level level) {}

    public record Demand(double value, double share, int roles, double requiredShare) {}

    public record GrowthFactor(double factor, Double relativeChange) {}

    public record AdjacencyFactor(double factor, double p, String via) {}

    public record Priority(
            String id, String name, String category, double score, Demand demand, GrowthFactor growth,
            AdjacencyFactor adjacency) {}

    public record Priorities(
            String week, String family, String level, int growthWeeks, int known, List<Priority> items) {}

    private static final JsonMapper JSON = JsonMapper.builder()
            .propertyNamingStrategy(PropertyNamingStrategies.SNAKE_CASE)
            .disable(DeserializationFeature.FAIL_ON_UNKNOWN_PROPERTIES)
            .build();

    private final JdbcClient jdbc;
    private final UserSkillRepository userSkills;
    private final AnalyticsHttp analytics;

    public ProfileController(JdbcClient jdbc, UserSkillRepository userSkills, AnalyticsHttp analytics) {
        this.jdbc = jdbc;
        this.userSkills = userSkills;
        this.analytics = analytics;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @GetMapping("/preferences")
    public Preferences preferences(@AuthenticationPrincipal Jwt jwt) {
        return load(uid(jwt));
    }

    @PutMapping("/preferences")
    public Preferences save(@AuthenticationPrincipal Jwt jwt, @Valid @RequestBody Preferences p) {
        jdbc.sql("""
                        INSERT INTO core.user_preferences (user_id, family, level) VALUES (?, ?, ?)
                        ON CONFLICT (user_id) DO UPDATE
                        SET family = EXCLUDED.family, level = EXCLUDED.level, updated_at = now()""")
                .params(uid(jwt), p.family().api(), p.level().api())
                .update();
        return p;
    }

    /**
     * Ranked skills to learn next. family / level default to the saved
     * preferences; the user's confirmed skills are the "known" set (skills
     * they removed count as not known).
     */
    @GetMapping("/priorities")
    public Priorities priorities(
            @AuthenticationPrincipal Jwt jwt,
            @RequestParam(required = false) Family family,
            @RequestParam(required = false) Level level,
            @RequestParam(defaultValue = "30") int limit) {
        long user = uid(jwt);
        Preferences saved = load(user);
        Family f = family != null ? family : saved.family();
        Level l = level != null ? level : saved.level();
        List<String> known = userSkills.list(user).stream()
                .filter(s -> "confirmed".equals(s.state()))
                .map(UserSkillRepository.UserSkill::skillId)
                .toList();
        String body = analytics.post("/v1/trends/priorities", Map.of(
                "known", known,
                "family", f.api(),
                "level", l.api(),
                "limit", Math.clamp(limit, 1, 100)));
        try {
            return JSON.readValue(body, Priorities.class);
        } catch (JacksonException e) {
            throw new AnalyticsHttp.Unavailable("unexpected analytics response", e);
        }
    }

    private Preferences load(long user) {
        return jdbc.sql("SELECT family, level FROM core.user_preferences WHERE user_id = ?")
                .param(user)
                .query((rs, i) -> new Preferences(
                        Family.valueOf(rs.getString(1).toUpperCase(Locale.ROOT)),
                        Level.valueOf(rs.getString(2).toUpperCase(Locale.ROOT))))
                .optional()
                .orElse(new Preferences(Family.TECH, Level.ALL));
    }

    @ExceptionHandler({AnalyticsHttp.Unavailable.class, AnalyticsHttp.NotFound.class})
    ProblemDetail analyticsDown(RuntimeException e) {
        ProblemDetail p = ProblemDetail.forStatusAndDetail(HttpStatus.SERVICE_UNAVAILABLE,
                "market data is temporarily unavailable");
        p.setTitle("Try again later");
        return p;
    }
}

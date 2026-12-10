package com.skillradar.core.trends;

import java.util.List;
import java.util.Optional;

import org.springframework.stereotype.Service;
import org.springframework.web.util.UriComponentsBuilder;

import com.skillradar.core.trends.TrendEnums.Cohort;
import com.skillradar.core.trends.TrendEnums.Family;
import com.skillradar.core.trends.TrendEnums.GrowthDirection;
import com.skillradar.core.trends.TrendEnums.Level;
import com.skillradar.core.trends.TrendModels.CompanyHit;
import com.skillradar.core.trends.TrendModels.CompanyStack;
import com.skillradar.core.trends.TrendModels.GrowthResult;
import com.skillradar.core.trends.TrendModels.SkillNetwork;
import com.skillradar.core.trends.TrendModels.SkillRanking;
import com.skillradar.core.trends.TrendModels.SkillTrend;
import com.skillradar.core.trends.TrendModels.TrendMeta;

import tools.jackson.core.JacksonException;
import tools.jackson.databind.DeserializationFeature;
import tools.jackson.databind.PropertyNamingStrategies;
import tools.jackson.databind.json.JsonMapper;

/** Typed access to the analytics trend API (/v1/trends). */
@Service
public class TrendsService {

    private static final String BASE = "/v1/trends";

    private static final JsonMapper JSON = JsonMapper.builder()
            .propertyNamingStrategy(PropertyNamingStrategies.SNAKE_CASE)
            .disable(DeserializationFeature.FAIL_ON_UNKNOWN_PROPERTIES)
            .disable(DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES)
            .build();

    private record CompanyList(String week, List<CompanyHit> companies) {}

    private final AnalyticsHttp http;

    public TrendsService(AnalyticsHttp http) {
        this.http = http;
    }

    public TrendMeta meta() {
        return read(BASE + "/meta", TrendMeta.class);
    }

    /** @throws AnalyticsHttp.NotFound if the week has no data */
    public SkillRanking topSkills(
            Family family, Level level, Cohort cohort, String week, String category, int limit) {
        var uri = UriComponentsBuilder.fromPath(BASE + "/skills")
                .queryParam("family", family.api())
                .queryParam("level", level.api())
                .queryParam("cohort", cohort.api())
                .queryParam("limit", limit);
        if (week != null && !week.isBlank()) {
            uri.queryParam("week", week);
        }
        if (category != null && !category.isBlank()) {
            uri.queryParam("category", category);
        }
        return read(uri.encode().build().toUriString(), SkillRanking.class);
    }

    public Optional<SkillTrend> skill(String id, Family family, Level level) {
        var uri = UriComponentsBuilder.fromPath(BASE + "/skills/{id}")
                .queryParam("family", family.api())
                .queryParam("level", level.api())
                .buildAndExpand(id)
                .encode()
                .toUriString();
        return optional(uri, SkillTrend.class);
    }

    public GrowthResult growth(
            Family family, Level level, int weeks, int minRoles, int limit, GrowthDirection direction, boolean adjusted) {
        var uri = UriComponentsBuilder.fromPath(BASE + "/growth")
                .queryParam("family", family.api())
                .queryParam("level", level.api())
                .queryParam("weeks", weeks)
                .queryParam("min_roles", minRoles)
                .queryParam("limit", limit)
                .queryParam("direction", direction.api())
                .queryParam("adjust", adjusted)
                .encode()
                .build()
                .toUriString();
        return read(uri, GrowthResult.class);
    }

    public List<CompanyHit> companies(String query, int limit) {
        var uri = UriComponentsBuilder.fromPath(BASE + "/companies")
                .queryParam("q", query)
                .queryParam("limit", limit)
                .encode()
                .build()
                .toUriString();
        return read(uri, CompanyList.class).companies();
    }

    public SkillNetwork network(int nodes, double minLift, int minRoles, int perNode) {
        var uri = UriComponentsBuilder.fromPath(BASE + "/network")
                .queryParam("nodes", nodes)
                .queryParam("min_lift", minLift)
                .queryParam("min_roles", minRoles)
                .queryParam("per_node", perNode)
                .encode()
                .build()
                .toUriString();
        return read(uri, SkillNetwork.class);
    }

    public Optional<CompanyStack> company(long id) {
        return optional(BASE + "/companies/" + id, CompanyStack.class);
    }

    private <T> Optional<T> optional(String uri, Class<T> type) {
        try {
            return Optional.of(read(uri, type));
        } catch (AnalyticsHttp.NotFound e) {
            return Optional.empty();
        }
    }

    private <T> T read(String uri, Class<T> type) {
        String body = http.get(uri);
        try {
            return JSON.readValue(body, type);
        } catch (JacksonException e) {
            throw new AnalyticsHttp.Unavailable("unexpected analytics response for " + uri, e);
        }
    }
}

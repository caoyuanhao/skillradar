package com.skillradar.core.trends;

import java.util.List;

import org.springframework.graphql.data.method.annotation.Argument;
import org.springframework.graphql.data.method.annotation.QueryMapping;
import org.springframework.stereotype.Controller;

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

/** GraphQL queries over skill trends (schema: graphql/trends.graphqls). */
@Controller
public class TrendsGraphQlController {

    static final int MAX_LIMIT = 200;

    private final TrendsService trends;

    public TrendsGraphQlController(TrendsService trends) {
        this.trends = trends;
    }

    @QueryMapping
    public TrendMeta trendMeta() {
        return trends.meta();
    }

    @QueryMapping
    public SkillRanking topSkills(
            @Argument Family family,
            @Argument Level level,
            @Argument Cohort cohort,
            @Argument String week,
            @Argument String category,
            @Argument int limit) {
        return trends.topSkills(family, level, cohort, week, category, clamp(limit));
    }

    @QueryMapping
    public SkillTrend skill(@Argument String id, @Argument Family family, @Argument Level level) {
        return trends.skill(id, family, level).orElse(null);
    }

    @QueryMapping
    public GrowthResult skillGrowth(
            @Argument Family family,
            @Argument Level level,
            @Argument int weeks,
            @Argument int minRoles,
            @Argument int limit,
            @Argument GrowthDirection direction,
            @Argument boolean adjusted) {
        return trends.growth(
                family, level, Math.clamp(weeks, 4, 26), Math.max(minRoles, 1), clamp(limit), direction, adjusted);
    }

    @QueryMapping
    public List<CompanyHit> companies(@Argument String query, @Argument int limit) {
        String q = query.strip();
        if (q.isEmpty()) {
            return List.of();
        }
        return trends.companies(q.length() > 80 ? q.substring(0, 80) : q, Math.clamp(limit, 1, 50));
    }

    @QueryMapping
    public CompanyStack company(@Argument String id) {
        long companyId;
        try {
            companyId = Long.parseLong(id);
        } catch (NumberFormatException e) {
            return null;
        }
        return trends.company(companyId).orElse(null);
    }

    @QueryMapping
    public SkillNetwork skillNetwork(
            @Argument int nodes, @Argument double minLift, @Argument int minRoles, @Argument int perNode) {
        return trends.network(
                Math.clamp(nodes, 5, 150), Math.clamp(minLift, 1.0, 50.0), Math.max(minRoles, 1), Math.clamp(perNode, 1, 20));
    }

    private static int clamp(int limit) {
        return Math.clamp(limit, 1, MAX_LIMIT);
    }
}

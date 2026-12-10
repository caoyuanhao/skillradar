package com.skillradar.core.trends;

import java.util.List;

/**
 * Response shapes of the analytics trend API (snake_case JSON, mapped by
 * {@link TrendsService}) and of the GraphQL schema (camelCase, same names).
 * Dates stay ISO-8601 strings.
 */
public final class TrendModels {

    private TrendModels() {}

    public record WeekInfo(String week, Integer openRoles, Integer newRoles) {}

    public record BuildInfo(String builtAt, String taxonomy, int durationMs) {}

    public record TrendMeta(
            List<WeekInfo> weeks,
            String latestWeek,
            int fullWeeks,
            boolean growthAvailable,
            BuildInfo lastBuild,
            List<String> notes) {}

    public record SkillStat(
            String id,
            String name,
            String category,
            int roles,
            double share,
            int companies,
            double requiredShare,
            Double shareChange) {}

    public record SkillRanking(
            String week, String cohort, String family, String level, int totalRoles, List<SkillStat> skills) {}

    public record SkillInfo(String id, String name, String category, String categoryName, String parentId) {}

    public record SeriesPoint(String week, String cohort, int totalRoles, int roles, double share) {}

    public record Breakdown(String key, int totalRoles, int roles, double share) {}

    public record RelatedSkill(
            String id, String name, String category, int roles, double lift, double pOther, double pBack) {}

    public record Related(List<RelatedSkill> distinctive, List<RelatedSkill> mostCommon) {}

    public record CompanyShare(long id, String name, int roles, double share) {}

    public record PostingAge(
            String recentSince,
            double recentShare,
            double longOpenShare,
            Double ratio,
            int recentRoles,
            int longOpenRoles) {}

    public record SkillTrend(
            SkillInfo skill,
            String week,
            String family,
            String level,
            List<SeriesPoint> series,
            List<Breakdown> byFamily,
            List<Breakdown> byLevel,
            Related related,
            List<CompanyShare> topCompanies,
            PostingAge postingAge) {}

    public record GrowthSkill(
            String id,
            String name,
            String category,
            double slope,
            double change,
            Double r2,
            double firstShare,
            double lastShare,
            int lastRoles,
            int weeks,
            List<Double> points) {}

    public record GrowthResult(
            String status,
            Integer fullWeeks,
            Integer needed,
            List<String> weeks,
            String direction,
            String method,
            List<GrowthSkill> skills) {}

    public record CompanyHit(long id, String name, int skills, int topSkillRoles) {}

    public record CompanySkill(String id, String name, String category, int roles, double share) {}

    public record CompanyStack(String week, long id, String name, String ats, List<CompanySkill> skills) {}

    public record NetworkNode(String id, String name, String category, int roles, double share) {}

    public record NetworkEdge(String source, String target, int roles, double lift) {}

    public record SkillNetwork(String week, List<NetworkNode> nodes, List<NetworkEdge> edges) {}
}

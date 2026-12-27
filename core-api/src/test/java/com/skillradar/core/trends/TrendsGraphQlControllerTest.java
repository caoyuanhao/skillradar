package com.skillradar.core.trends;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

import java.util.List;
import java.util.Optional;
import java.util.stream.Collectors;
import java.util.stream.IntStream;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.graphql.test.autoconfigure.GraphQlTest;
import org.springframework.context.annotation.Import;
import org.springframework.graphql.execution.ErrorType;
import org.springframework.graphql.test.tester.GraphQlTester;
import org.springframework.test.context.bean.override.mockito.MockitoBean;

import com.skillradar.core.trends.TrendEnums.Cohort;
import com.skillradar.core.trends.TrendEnums.Family;
import com.skillradar.core.trends.TrendEnums.Level;
import com.skillradar.core.trends.TrendModels.SkillRanking;
import com.skillradar.core.trends.TrendModels.SkillStat;

@GraphQlTest(TrendsGraphQlController.class)
@Import({AnalyticsErrorResolver.class, GraphQlLimits.class})
class TrendsGraphQlControllerTest {

    @Autowired
    GraphQlTester graphQl;

    @MockitoBean
    TrendsService trends;

    private static SkillRanking ranking() {
        return new SkillRanking("2026-11-16", "open", "tech", "all", 100, List.of(
                new SkillStat("python", "Python", "language", 40, 0.4, 30, 0.7, 0.02),
                new SkillStat("rust", "Rust", "language", 5, 0.05, 4, 0.6, null)));
    }

    @Test
    void topSkillsUsesSchemaDefaults() {
        given(trends.topSkills(any(), any(), any(), any(), any(), anyInt())).willReturn(ranking());

        graphQl.document("{ topSkills { totalRoles skills { id share requiredShare shareChange } } }")
                .execute()
                .path("topSkills.totalRoles").entity(Integer.class).isEqualTo(100)
                .path("topSkills.skills[0].id").entity(String.class).isEqualTo("python")
                .path("topSkills.skills[1].shareChange").valueIsNull();

        verify(trends).topSkills(Family.TECH, Level.ALL, Cohort.OPEN, null, null, 50);
    }

    @Test
    void topSkillsPassesEnumsAndClampsLimit() {
        given(trends.topSkills(any(), any(), any(), any(), any(), anyInt())).willReturn(ranking());

        graphQl.document("{ topSkills(family: ML_AI, level: NEW_GRAD, cohort: NEW, limit: 5000) { week } }")
                .execute()
                .path("topSkills.week").entity(String.class).isEqualTo("2026-11-16");

        verify(trends).topSkills(Family.ML_AI, Level.NEW_GRAD, Cohort.NEW, null, null, 200);
    }

    @Test
    void unknownSkillIsNull() {
        given(trends.skill(eq("cobol"), any(), any())).willReturn(Optional.empty());

        graphQl.document("{ skill(id: \"cobol\") { week } }")
                .execute()
                .path("skill").valueIsNull();
    }

    @Test
    void unknownWeekIsNotFoundError() {
        given(trends.topSkills(any(), any(), any(), eq("2001-01-01"), isNull(), anyInt()))
                .willThrow(new AnalyticsHttp.NotFound("no data for the week of 2001-01-01"));

        graphQl.document("{ topSkills(week: \"2001-01-01\") { week } }")
                .execute()
                .errors()
                .satisfy(errors -> {
                    assertThat(errors).hasSize(1);
                    assertThat(errors.getFirst().getErrorType()).isEqualTo(ErrorType.NOT_FOUND);
                    assertThat(errors.getFirst().getMessage()).contains("2001-01-01");
                });
    }

    @Test
    void analyticsOutageIsGenericInternalError() {
        given(trends.meta()).willThrow(new AnalyticsHttp.Unavailable("analytics unreachable", null));

        graphQl.document("{ trendMeta { fullWeeks } }")
                .execute()
                .errors()
                .satisfy(errors -> {
                    assertThat(errors).hasSize(1);
                    assertThat(errors.getFirst().getErrorType()).isEqualTo(ErrorType.INTERNAL_ERROR);
                    assertThat(errors.getFirst().getMessage()).isEqualTo("trend data is temporarily unavailable");
                });
    }

    @Test
    void nonNumericCompanyIdIsNull() {
        graphQl.document("{ company(id: \"abc\") { name } }")
                .execute()
                .path("company").valueIsNull();
    }

    @Test
    void networkClampsArguments() {
        given(trends.network(anyInt(), org.mockito.ArgumentMatchers.anyDouble(), anyInt(), anyInt()))
                .willReturn(new TrendModels.SkillNetwork("2026-11-16", List.of(), List.of()));

        graphQl.document("{ skillNetwork(nodes: 999, minLift: 0.2, perNode: 0) { week } }")
                .execute()
                .path("skillNetwork.week").entity(String.class).isEqualTo("2026-11-16");

        verify(trends).network(150, 1.0, 30, 1);
    }

    @Test
    void growthDefaultsToUpAndAdjusted() {
        given(trends.growth(any(), any(), anyInt(), anyInt(), anyInt(), any(), org.mockito.ArgumentMatchers.anyBoolean()))
                .willReturn(new TrendModels.GrowthResult("ok", null, null, List.of("2026-11-09"), "up", "family_mix_adjusted",
                        List.of(new TrendModels.GrowthSkill("ai-agents", "AI Agents", "genai", 0.0011, 0.0033, 0.95,
                                0.1254, 0.1285, 5072, 4, List.of(0.1254, 0.1262, 0.1275, 0.1285)))));

        graphQl.document("{ skillGrowth { method skills { id change points } } }")
                .execute()
                .path("skillGrowth.method").entity(String.class).isEqualTo("family_mix_adjusted")
                .path("skillGrowth.skills[0].points").entityList(Double.class).hasSize(4);

        verify(trends).growth(Family.TECH, Level.ALL, 8, 30, 30, TrendEnums.GrowthDirection.UP, true);
    }

    @Test
    void blankCompanyQueryReturnsNothing() {
        graphQl.document("{ companies(query: \"   \") { id } }")
                .execute()
                .path("companies").entityList(Object.class).hasSize(0);
    }

    private static String aliases(int n) {
        return IntStream.range(0, n).mapToObj(i -> "a" + i + ": skill(id: \"s" + i + "\") { week }")
                .collect(Collectors.joining(" ", "{ ", " }"));
    }

    @Test
    void tenRootFieldsAreAllowed() {
        given(trends.skill(any(), any(), any())).willReturn(Optional.empty());
        graphQl.document(aliases(10)).execute().errors().verify().path("a9").valueIsNull();
        verify(trends, times(10)).skill(any(), any(), any());
    }

    @Test
    void moreRootFieldsAreRejectedBeforeAnyIsResolved() {
        graphQl.document(aliases(11)).execute().errors()
                .expect(e -> e.getMessage() != null && e.getMessage().contains("complexity")).verify();
        verify(trends, never()).skill(any(), any(), any());
    }

    @Test
    void introspectionStillWorks() {
        // the query GraphiQL sends
        graphQl.document(graphql.introspection.IntrospectionQuery.INTROSPECTION_QUERY)
                .execute().errors().verify().path("__schema.types").entityList(Object.class).hasSizeGreaterThan(10);
    }

    @Test
    void absurdlyDeepQueriesAreRejected() {
        String deep = "{ __schema { types { " + "ofType { ".repeat(20) + "name" + " }".repeat(20) + " } } }";
        graphQl.document(deep).execute().errors()
                .expect(e -> e.getMessage() != null && e.getMessage().contains("depth")).verify();
    }
}

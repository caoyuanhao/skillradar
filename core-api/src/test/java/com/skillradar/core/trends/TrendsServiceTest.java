package com.skillradar.core.trends;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.requestTo;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withResourceNotFound;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withServerError;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withSuccess;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.restclient.test.autoconfigure.RestClientTest;
import org.springframework.http.MediaType;
import org.springframework.test.web.client.MockRestServiceServer;

import com.skillradar.core.trends.TrendEnums.Cohort;
import com.skillradar.core.trends.TrendEnums.Family;
import com.skillradar.core.trends.TrendEnums.Level;

@RestClientTest({AnalyticsHttp.class, TrendsService.class})
class TrendsServiceTest {

    private static final String BASE = "http://localhost:8001/v1/trends";

    @Autowired
    TrendsService trends;

    @Autowired
    MockRestServiceServer server;

    @Test
    void parsesSnakeCaseRanking() {
        server.expect(requestTo(BASE + "/skills?family=ml_ai&level=new_grad&cohort=open&limit=2"))
                .andRespond(withSuccess("""
                        {"week": "2026-11-16", "cohort": "open", "family": "ml_ai", "level": "new_grad",
                         "total_roles": 95, "skills": [
                           {"id": "python", "name": "Python", "category": "language", "roles": 69,
                            "share": 0.7263, "companies": 51, "required_share": 0.8406,
                            "share_change": null, "unexpected": 1}]}
                        """, MediaType.APPLICATION_JSON));

        var r = trends.topSkills(Family.ML_AI, Level.NEW_GRAD, Cohort.OPEN, null, null, 2);

        assertThat(r.totalRoles()).isEqualTo(95);
        assertThat(r.skills().getFirst().requiredShare()).isEqualTo(0.8406);
        assertThat(r.skills().getFirst().shareChange()).isNull();
        server.verify();
    }

    @Test
    void encodesCompanyQueryOnce() {
        server.expect(requestTo(BASE + "/companies?q=AT%26T%20Labs&limit=5"))
                .andRespond(withSuccess("""
                        {"week": "2026-11-16", "companies": [
                          {"id": 7, "name": "AT&T Labs", "skills": 12, "top_skill_roles": 3}]}
                        """, MediaType.APPLICATION_JSON));

        var hits = trends.companies("AT&T Labs", 5);

        assertThat(hits).singleElement().satisfies(h -> {
            assertThat(h.name()).isEqualTo("AT&T Labs");
            assertThat(h.topSkillRoles()).isEqualTo(3);
        });
    }

    @Test
    void notFoundIsEmpty() {
        server.expect(requestTo(BASE + "/skills/cobol?family=tech&level=all"))
                .andRespond(withResourceNotFound());

        assertThat(trends.skill("cobol", Family.TECH, Level.ALL)).isEmpty();
    }

    @Test
    void serverErrorIsUnavailable() {
        server.expect(requestTo(BASE + "/meta")).andRespond(withServerError());

        assertThatThrownBy(() -> trends.meta()).isInstanceOf(AnalyticsHttp.Unavailable.class);
    }

    @Test
    void growthInsufficientHistory() {
        server.expect(requestTo(BASE + "/growth?family=tech&level=all&weeks=8&min_roles=30&limit=30&direction=down&adjust=true"))
                .andRespond(withSuccess("""
                        {"status": "insufficient_history", "full_weeks": 1, "needed": 4, "skills": []}
                        """, MediaType.APPLICATION_JSON));

        var g = trends.growth(Family.TECH, Level.ALL, 8, 30, 30, TrendEnums.GrowthDirection.DOWN, true);

        assertThat(g.status()).isEqualTo("insufficient_history");
        assertThat(g.fullWeeks()).isEqualTo(1);
        assertThat(g.weeks()).isNull();
    }
}

package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.within;

import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.Set;

import org.junit.jupiter.api.Test;

import com.skillradar.core.practice.OaProfiles.Child;
import com.skillradar.core.practice.OaProfiles.Evidence;
import com.skillradar.core.practice.OaProfiles.Prior;

class OaProfilesTest {

    static final Map<String, Child> CHILDREN = Map.of("bfs", new Child("graphs", 0.5));
    static final Prior PRIOR = new Prior(40, 0.1, Map.of("graphs", 0.2, "strings", 0.3), CHILDREN);

    @Test
    void withoutEvidenceSharesAreThePrior() {
        Map<String, Double> s = OaProfiles.shares(PRIOR, Evidence.NONE);
        assertThat(s.get("graphs")).isEqualTo(0.9 * 0.2, within(1e-12));
        assertThat(s.get("bfs")).isEqualTo(0.5 * 0.9 * 0.2, within(1e-12)); // a fixed part of graphs
        assertThat(s.get("design")).isEqualTo(0.1, within(1e-12));
    }

    @Test
    void evidencePullsSharesByItsSize() {
        double few = OaProfiles.shares(PRIOR, new Evidence(4, 4, 0, Map.of("graphs", 4.0))).get("graphs");
        double many = OaProfiles.shares(PRIOR, new Evidence(400, 400, 0, Map.of("graphs", 400.0))).get("graphs");
        // (4 + 40·0.2) / 44, times 1 − (40·0.1) / 44
        assertThat(few).isEqualTo(12.0 / 44 * (1 - 4.0 / 44), within(1e-12));
        assertThat(many).isGreaterThan(0.9);
    }

    @Test
    void unlabelledQuestionsOnlyMoveTheDesignShare() {
        Map<String, Double> s = OaProfiles.shares(PRIOR, new Evidence(40, 0, 0, Map.of()));
        assertThat(s.get("design")).isEqualTo(4.0 / 80, within(1e-12));
        assertThat(s.get("graphs") / s.get("strings")).isEqualTo(0.2 / 0.3, within(1e-12));
    }

    @Test
    void oneUserCountsForAtMostFourQuestions() {
        Evidence e = OaProfiles.ofUser(Collections.nCopies(40, Set.of("graphs")), CHILDREN);
        assertThat(e.coding()).isEqualTo(4, within(1e-9));
        assertThat(e.topics().get("graphs")).isEqualTo(4, within(1e-9));
        Evidence two = OaProfiles.ofUser(Collections.nCopies(2, Set.of("graphs")), CHILDREN);
        assertThat(two.labelled()).isEqualTo(2, within(1e-9)); // small reports are not scaled up
    }

    @Test
    void reportedQuestionsMapToTheIndexTopics() {
        Evidence e = OaProfiles.ofUser(
                List.of(Set.of("bfs", "graphs"), Set.of("design", "strings"), Set.of()), CHILDREN);
        assertThat(e.topics()).containsOnly(Map.entry("graphs", 1.0)); // once, though both name it
        assertThat(e.design()).isEqualTo(1);
        assertThat(e.coding()).isEqualTo(2);
        assertThat(e.labelled()).isEqualTo(1);
    }

    @Test
    void weightsAverageOne() {
        Map<String, Double> w = OaProfiles.weights(OaProfiles.shares(PRIOR, Evidence.NONE));
        assertThat(w.values().stream().mapToDouble(x -> x).average().orElseThrow()).isEqualTo(1, within(1e-12));
        assertThat(w.get("strings")).isGreaterThan(w.get("graphs"));
    }

    @Test
    void medianIgnoresOneOutlier() {
        assertThat(OaProfiles.median(List.of())).isNull();
        assertThat(OaProfiles.median(List.of(70, 600, 70))).isEqualTo(70);
        assertThat(OaProfiles.median(List.of(60, 75))).isEqualTo(68);
    }
}

package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

import org.junit.jupiter.api.Test;

import com.skillradar.core.practice.StudyPlanner.Candidate;

class MockExamComposerTest {

    static Map<String, Double> ratings(Object... kv) {
        Map<String, Double> m = new LinkedHashMap<>();
        for (String t : List.of("graphs", "heap", "trees", "math")) {
            m.put(t, MasteryMath.START);
        }
        for (int i = 0; i < kv.length; i += 2) {
            m.put((String) kv[i], ((Number) kv[i + 1]).doubleValue());
        }
        return m;
    }

    static Candidate c(long id, String difficulty, String... tags) {
        return new Candidate(id, "p" + id, "P" + id, difficulty, List.of(tags), 0, true, null, null);
    }

    static List<Long> ids(List<Candidate> cs) {
        return cs.stream().map(Candidate::id).toList();
    }

    @Test
    void picksAcrossTopicsAndOrdersEasyToHard() {
        List<Candidate> pool = List.of(c(1, "hard", "graphs"), c(2, "easy", "graphs"), c(3, "medium", "heap"),
                c(4, "easy", "heap"), c(5, "medium", "trees"));
        List<Candidate> picks = MockExamComposer.compose(3, pool, ratings(), Set.of(), Set.of());
        assertThat(picks).hasSize(3);
        assertThat(picks.stream().map(x -> x.tags().getFirst()).distinct()).hasSize(3); // three topics
        assertThat(picks).extracting(StudyPlanner::problemRating).isSorted();
    }

    @Test
    void weakTopicsComeFirst() {
        List<Candidate> pool = List.of(c(1, "medium", "graphs"), c(2, "medium", "heap"));
        assertThat(ids(MockExamComposer.compose(1, pool, ratings("heap", 1000, "graphs", 1500), Set.of(), Set.of())))
                .containsExactly(2L);
    }

    @Test
    void focusRestrictsTheTopics() {
        List<Candidate> pool = List.of(c(1, "easy", "graphs"), c(2, "easy", "heap", "math"), c(3, "easy", "trees"));
        assertThat(ids(MockExamComposer.compose(4, pool, ratings("graphs", 900), Set.of("math", "trees"), Set.of())))
                .containsExactlyInAnyOrder(2L, 3L);
    }

    @Test
    void unseenProblemsBeatSeenOnes() {
        List<Candidate> pool = List.of(c(1, "easy", "graphs"), c(2, "easy", "graphs"));
        assertThat(ids(MockExamComposer.compose(1, pool, ratings(), Set.of(), Set.of(1L)))).containsExactly(2L);
        // but a seen problem still fills a slot when nothing else is left
        assertThat(ids(MockExamComposer.compose(2, pool, ratings(), Set.of(), Set.of(1L))))
                .containsExactlyInAnyOrder(1L, 2L);
    }

    @Test
    void externalProblemsNeverQualifyAndShortPoolsGiveFewerPicks() {
        Candidate ext = new Candidate(9, "lc9", "LC9", "easy", List.of("graphs"), 0, false, "LeetCode 9", "u");
        List<Candidate> picks = MockExamComposer.compose(3, List.of(ext, c(1, "easy", "graphs")), ratings(),
                Set.of(), Set.of());
        assertThat(ids(picks)).containsExactly(1L);
    }
}

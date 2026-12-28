package com.skillradar.core.practice;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

import com.skillradar.core.practice.StudyPlanner.Candidate;

/**
 * Picks the problems of a mock exam (DESIGN §6g). Pure, like {@link StudyPlanner},
 * and scored the same way: weak topics first, problems near a 60% predicted
 * chance preferred, and each pick lowering the score of its topics so an exam
 * spans several. Without a focus every topic counts; with one, only problems
 * tagged with a focus topic qualify. For a company, topics also count by how
 * often its OAs ask them. Problems tried before, or already seen in
 * an earlier exam, count half, so a new exam is mostly new problems. The
 * picks are ordered easy to hard, as exams usually are.
 */
public final class MockExamComposer {

    public static final int MIN_QUESTIONS = 1;
    public static final int MAX_QUESTIONS = 4;
    public static final double SEEN_FACTOR = 0.5;

    private MockExamComposer() {}

    /** seen: ids tried before or used in an earlier exam. Judgeable candidates only. */
    public static List<Candidate> compose(int questions, List<Candidate> candidates, Map<String, Double> ratings,
            Set<String> focus, Set<Long> seen) {
        return compose(questions, candidates, ratings, focus, seen, Map.of());
    }

    /** weights: how much each topic counts, from a company's OA profile; empty means all the same. */
    public static List<Candidate> compose(int questions, List<Candidate> candidates, Map<String, Double> ratings,
            Set<String> focus, Set<Long> seen, Map<String, Double> weights) {
        Map<String, Double> priority = new HashMap<>();
        for (String t : ratings.keySet()) {
            if (focus.isEmpty() || focus.contains(t)) {
                priority.put(t, weights.isEmpty() ? 1.0 : weights.getOrDefault(t, 0.0));
            }
        }
        List<Candidate> pool = candidates.stream()
                .filter(Candidate::judgeable)
                .filter(c -> focus.isEmpty() || c.tags().stream().anyMatch(focus::contains))
                .sorted(Comparator.comparingLong(Candidate::id))
                .toList();
        Map<String, Integer> planned = new HashMap<>();
        Set<Long> used = new HashSet<>();
        List<Candidate> picks = new ArrayList<>();
        while (picks.size() < questions) {
            Candidate best = null;
            double bestScore = 0;
            for (Candidate c : pool) {
                if (used.contains(c.id())) {
                    continue;
                }
                double s = StudyPlanner.score(c, ratings, priority, planned) * (seen.contains(c.id()) ? SEEN_FACTOR : 1);
                if (s > bestScore + 1e-12) {
                    best = c;
                    bestScore = s;
                }
            }
            if (best == null) {
                break;
            }
            used.add(best.id());
            picks.add(best);
            for (String t : new HashSet<>(best.tags())) {
                planned.merge(t, 1, Integer::sum);
            }
        }
        picks.sort(Comparator.comparingDouble(StudyPlanner::problemRating).thenComparingLong(Candidate::id));
        return picks;
    }
}

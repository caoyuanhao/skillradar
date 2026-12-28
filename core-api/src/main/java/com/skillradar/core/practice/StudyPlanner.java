package com.skillradar.core.practice;

import java.time.LocalDate;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Function;

/**
 * Greedy day-by-day study planner (DESIGN §6d, v1). Pure: no I/O, so the same
 * inputs always give the same plan.
 *
 * <p>Each day, due reviews go first (oldest first; what doesn't fit moves to
 * the next day). The rest of the day's minutes go to unsolved problems, best
 * score first, until nothing else fits:
 *
 * <pre>
 *   topic priority(t, day) = Σ_deadlines w(day, d) × freq(t | company of d) × (1 − mastery(t)) × spread(t)
 *   problem score          = Σ_i tagWeight(i) × priority(tag_i) × fit(p) × (0.8 if it can't be judged here)
 * </pre>
 *
 * <ul>
 *   <li>w = 1 / (1 + days left / 7): sooner deadlines count more; a deadline
 *       stops counting on its day. With no deadline ahead, one general goal with w = 1.</li>
 *   <li>freq(t | company): the company's OA profile ({@link OaProfiles}), scaled
 *       to average 1 so that companies with and without one count alike;
 *       without a profile every topic weighs the same.</li>
 *   <li>fit: how close the predicted chance of solving it, E, is to 0.6, the
 *       "hard but doable" zone: 0.5 + 0.5 × exp(−((E − 0.6) / 0.25)²). It mostly
 *       picks among problems of one topic; the floor keeps it from overruling
 *       weakness (a stretch problem in a weak topic still beats an easy win in
 *       a strong one).</li>
 *   <li>spread: × 0.7 for every problem of the topic already in the plan, so
 *       the plan covers weak topics broadly instead of drilling one.</li>
 * </ul>
 *
 * <p>A planned problem is assumed solved, so its SM-2 reviews (1 day, then 6
 * days later) are planned too.
 */
public final class StudyPlanner {

    public static final int REVIEW_MINUTES = 15;
    public static final int MAX_DAYS = 28;
    public static final int DEFAULT_DAYS = 7;
    public static final double TARGET_SUCCESS = 0.6;
    /** Floor of fit, so a stretch problem in a weak topic still beats an easy win in a strong one. */
    public static final double MIN_FIT = 0.5;
    public static final double SPREAD = 0.7;
    public static final double EXTERNAL_FACTOR = 0.8;

    private StudyPlanner() {}

    public static int minutes(String difficulty) {
        return switch (difficulty) {
            case "easy" -> 20;
            case "hard" -> 50;
            default -> 35;
        };
    }

    public static double fit(double expected) {
        double z = (expected - TARGET_SUCCESS) / 0.25;
        return MIN_FIT + (1 - MIN_FIT) * Math.exp(-z * z);
    }

    public static double deadlineWeight(long daysLeft) {
        return 1 / (1 + daysLeft / 7.0);
    }

    // ------------------------------------------------------------------ inputs and outputs

    public record Deadline(long applicationId, String company, String title, LocalDate date) {}

    public record Candidate(
            long id, String slug, String title, String difficulty, List<String> tags, double ratingOffset,
            boolean judgeable, String sourceLabel, String externalUrl) {}

    public record DueReview(long problemId, String slug, String title, String difficulty, LocalDate dueOn) {}

    public record Input(
            LocalDate today, int dailyMinutes, int days, List<Deadline> deadlines, Map<String, Double> ratings,
            List<Candidate> candidates, List<DueReview> reviews,
            /* company → topic weights; null or missing company: every topic the same */
            Function<String, Map<String, Double>> topicWeights) {}

    /** kind: "new" (an unsolved problem) or "review". */
    public record Item(
            String kind, long problemId, String slug, String title, String difficulty, List<String> tags,
            int minutes, boolean judgeable, String sourceLabel, String externalUrl,
            /* predicted chance of solving it, new problems only */ Double expected,
            /* mastery of the first tag before the plan, new problems only */ Double mastery,
            /* the deadlines this problem counts toward */ List<String> forCompanies,
            /* for reviews: the original due date (earlier than the day when overdue) */ LocalDate dueOn) {}

    public record Day(LocalDate date, int capacity, int minutes, List<Item> items, List<Deadline> deadlines) {}

    public record Plan(
            LocalDate today, int dailyMinutes, LocalDate until, List<Deadline> deadlines, List<Day> days,
            int newProblems, int reviews, int unplacedReviews, int candidatesLeft, boolean uniformTopics) {}

    // ------------------------------------------------------------------ planning

    private record PendingReview(DueReview r, LocalDate dueOn) {}

    public static Plan plan(Input in) {
        LocalDate today = in.today();
        List<Deadline> ahead = in.deadlines().stream()
                .filter(d -> !d.date().isBefore(today))
                .sorted(Comparator.comparing(Deadline::date).thenComparing(Deadline::applicationId))
                .toList();
        LocalDate until;
        if (ahead.isEmpty()) {
            until = today.plusDays(Math.clamp(in.days(), 1, MAX_DAYS) - 1L);
        } else {
            LocalDate last = ahead.getLast().date().minusDays(1); // prepare up to the day before
            until = last.isBefore(today) ? today : last;
            until = until.isAfter(today.plusDays(MAX_DAYS - 1L)) ? today.plusDays(MAX_DAYS - 1L) : until;
        }

        List<Candidate> candidates = in.candidates().stream().sorted(Comparator.comparingLong(Candidate::id)).toList();
        Map<String, Integer> planned = new HashMap<>();
        Set<Long> used = new HashSet<>();
        List<PendingReview> pending = new ArrayList<>(in.reviews().stream()
                .sorted(Comparator.comparing(DueReview::dueOn).thenComparing(DueReview::problemId))
                .map(r -> new PendingReview(r, r.dueOn()))
                .toList());
        boolean uniform = true;
        List<Day> days = new ArrayList<>();
        int newCount = 0;
        int reviewCount = 0;

        for (LocalDate day = today; !day.isAfter(until); day = day.plusDays(1)) {
            int left = in.dailyMinutes();
            List<Item> items = new ArrayList<>();

            // 1. reviews due by today, oldest first; the rest wait
            pending.sort(Comparator.comparing(PendingReview::dueOn).thenComparing(p -> p.r().problemId()));
            for (var it = pending.iterator(); it.hasNext();) {
                PendingReview p = it.next();
                if (p.dueOn().isAfter(day) || left < REVIEW_MINUTES) {
                    continue;
                }
                DueReview r = p.r();
                items.add(new Item("review", r.problemId(), r.slug(), r.title(), r.difficulty(), List.of(),
                        REVIEW_MINUTES, true, null, null, null, null, List.of(), p.dueOn()));
                left -= REVIEW_MINUTES;
                reviewCount++;
                it.remove();
            }

            // 2. goals for this day: deadlines still ahead, or one general goal
            final LocalDate d = day;
            List<Deadline> active = ahead.stream().filter(x -> x.date().isAfter(d)).toList();
            Map<String, Double> priority = new HashMap<>();
            Map<String, Set<String>> companiesByTag = new HashMap<>();
            if (active.isEmpty()) {
                for (String t : in.ratings().keySet()) {
                    priority.put(t, 1.0);
                }
            } else {
                for (Deadline x : active) {
                    double w = deadlineWeight(ChronoUnit.DAYS.between(day, x.date()));
                    Map<String, Double> freq = in.topicWeights() == null ? null : in.topicWeights().apply(x.company());
                    if (freq != null && !freq.isEmpty()) {
                        uniform = false;
                    }
                    for (String t : in.ratings().keySet()) {
                        double f = freq == null || freq.isEmpty() ? 1.0 : freq.getOrDefault(t, 0.0);
                        if (f > 0) {
                            priority.merge(t, w * f, Double::sum);
                            companiesByTag.computeIfAbsent(t, k -> new LinkedHashSet<>()).add(x.company());
                        }
                    }
                }
            }

            // 3. new problems, best score first, while something fits
            while (true) {
                Candidate best = null;
                double bestScore = 0;
                for (Candidate c : candidates) {
                    if (used.contains(c.id()) || minutes(c.difficulty()) > left || c.tags().isEmpty()) {
                        continue;
                    }
                    double s = score(c, in.ratings(), priority, planned);
                    if (s > bestScore + 1e-12) { // candidates are in id order, so ties keep the lowest id
                        best = c;
                        bestScore = s;
                    }
                }
                if (best == null) {
                    break;
                }
                used.add(best.id());
                int m = minutes(best.difficulty());
                left -= m;
                newCount++;
                for (String t : new LinkedHashSet<>(best.tags())) {
                    planned.merge(t, 1, Integer::sum);
                }
                String first = best.tags().getFirst();
                double r = in.ratings().getOrDefault(first, MasteryMath.START);
                items.add(new Item("new", best.id(), best.slug(), best.title(), best.difficulty(), best.tags(), m,
                        best.judgeable(), best.sourceLabel(), best.externalUrl(),
                        MasteryMath.expected(r, problemRating(best)), MasteryMath.mastery(r),
                        best.tags().stream().flatMap(t -> companiesByTag.getOrDefault(t, Set.of()).stream())
                                .distinct().toList(),
                        null));
                if (best.judgeable()) { // its first SM-2 reviews, assuming it gets solved
                    DueReview again = new DueReview(best.id(), best.slug(), best.title(), best.difficulty(), day.plusDays(1));
                    pending.add(new PendingReview(again, day.plusDays(1)));
                    pending.add(new PendingReview(again, day.plusDays(7)));
                }
            }

            List<Deadline> onDay = ahead.stream().filter(x -> x.date().equals(d)).toList();
            days.add(new Day(day, in.dailyMinutes(), in.dailyMinutes() - left, items, onDay));
        }

        final LocalDate end = until;
        int unplaced = (int) pending.stream().filter(p -> !p.dueOn().isAfter(end)).count();
        int left = (int) in.candidates().stream().filter(c -> !used.contains(c.id())).count();
        return new Plan(today, in.dailyMinutes(), until, ahead, days, newCount, reviewCount, unplaced, left,
                uniform);
    }

    static double problemRating(Candidate c) {
        return MasteryMath.base(c.difficulty()) + c.ratingOffset();
    }

    static double score(Candidate c, Map<String, Double> ratings, Map<String, Double> priority,
            Map<String, Integer> planned) {
        double s = 0;
        List<String> tags = List.copyOf(new LinkedHashSet<>(c.tags()));
        for (int i = 0; i < tags.size(); i++) {
            String t = tags.get(i);
            double rating = ratings.getOrDefault(t, MasteryMath.START);
            double need = 1 - MasteryMath.mastery(rating);
            double spread = Math.pow(SPREAD, planned.getOrDefault(t, 0));
            s += MasteryMath.tagWeight(i) * priority.getOrDefault(t, 0.0) * need * spread;
        }
        double first = ratings.getOrDefault(tags.getFirst(), MasteryMath.START);
        s *= fit(MasteryMath.expected(first, problemRating(c)));
        return c.judgeable() ? s : s * EXTERNAL_FACTOR;
    }
}

package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

import org.junit.jupiter.api.Test;

import com.skillradar.core.practice.StudyPlanner.Candidate;
import com.skillradar.core.practice.StudyPlanner.Day;
import com.skillradar.core.practice.StudyPlanner.Deadline;
import com.skillradar.core.practice.StudyPlanner.DueReview;
import com.skillradar.core.practice.StudyPlanner.Input;
import com.skillradar.core.practice.StudyPlanner.Item;
import com.skillradar.core.practice.StudyPlanner.Plan;

class StudyPlannerTest {

    static final LocalDate TODAY = LocalDate.of(2027, 1, 4);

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

    static Candidate external(long id, String difficulty, String... tags) {
        return new Candidate(id, "lc" + id, "LC" + id, difficulty, List.of(tags), 0, false, "LeetCode " + id,
                "https://leetcode.com/problems/x/");
    }

    static Input in(int minutes, List<Deadline> deadlines, Map<String, Double> ratings, List<Candidate> cands,
            List<DueReview> reviews) {
        return new Input(TODAY, minutes, 7, deadlines, ratings, cands, reviews, null);
    }

    static List<Long> newIds(Day d) {
        return d.items().stream().filter(i -> i.kind().equals("new")).map(Item::problemId).toList();
    }

    static List<Long> allNew(Plan p) {
        List<Long> out = new ArrayList<>();
        p.days().forEach(d -> out.addAll(newIds(d)));
        return out;
    }

    @Test
    void withoutDeadlinesPlansTheRequestedDaysWithinTheBudget() {
        List<Candidate> cands = new ArrayList<>();
        for (int i = 1; i <= 40; i++) {
            cands.add(c(i, i % 3 == 0 ? "hard" : i % 3 == 1 ? "easy" : "medium", List.of("graphs", "heap", "trees", "math").get(i % 4)));
        }
        Plan p = StudyPlanner.plan(in(60, List.of(), ratings(), cands, List.of()));
        assertThat(p.days()).hasSize(7);
        assertThat(p.until()).isEqualTo(TODAY.plusDays(6));
        assertThat(p.uniformTopics()).isTrue();
        for (Day d : p.days()) {
            assertThat(d.minutes()).isLessThanOrEqualTo(60).isEqualTo(d.items().stream().mapToInt(Item::minutes).sum());
            assertThat(d.minutes()).isGreaterThan(0);
        }
        assertThat(allNew(p)).doesNotHaveDuplicates();
        assertThat(p.newProblems() + p.candidatesLeft()).isEqualTo(40);
    }

    @Test
    void dueReviewsComeFirstOldestFirstAndOverflowToTheNextDay() {
        List<DueReview> due = List.of(
                new DueReview(7, "a", "A", "medium", TODAY),
                new DueReview(8, "b", "B", "easy", TODAY.minusDays(3)));
        Plan p = StudyPlanner.plan(in(15, List.of(), ratings(), List.of(c(1, "easy", "graphs")), due));
        Day d0 = p.days().get(0);
        assertThat(d0.items()).extracting(Item::problemId).containsExactly(8L); // most overdue first
        assertThat(d0.items().getFirst().dueOn()).isEqualTo(TODAY.minusDays(3));
        assertThat(p.days().get(1).items()).extracting(Item::problemId).containsExactly(7L);
        // the easy problem (20 min) never fits a 15-minute day
        assertThat(p.newProblems()).isZero();
        assertThat(p.reviews()).isEqualTo(2);
    }

    @Test
    void weakTopicsGoFirst() {
        // even when the weak topic only has a stretch problem (E = 0.12) and the strong one a comfortable one (0.76)
        Plan p = StudyPlanner.plan(in(35, List.of(), ratings("graphs", 1050, "heap", 1600),
                List.of(c(1, "medium", "heap"), c(2, "medium", "graphs")), List.of()));
        assertThat(newIds(p.days().get(0))).containsExactly(2L);
    }

    @Test
    void prefersProblemsNearASixtyPercentChance() {
        // at 1200: easy (1100) is E = 0.64, medium 0.24, hard 0.05
        Plan p = StudyPlanner.plan(in(50, List.of(), ratings(),
                List.of(c(1, "hard", "graphs"), c(2, "medium", "graphs"), c(3, "easy", "graphs")), List.of()));
        Item first = p.days().get(0).items().getFirst();
        assertThat(first.problemId()).isEqualTo(3L);
        assertThat(first.expected()).isBetween(0.6, 0.7);
        assertThat(first.mastery()).isEqualTo(MasteryMath.mastery(MasteryMath.START));
        // a strong user gets the hard one first
        Plan strong = StudyPlanner.plan(in(50, List.of(), ratings("graphs", 1800),
                List.of(c(1, "hard", "graphs"), c(2, "medium", "graphs"), c(3, "easy", "graphs")), List.of()));
        assertThat(strong.days().get(0).items().getFirst().problemId()).isEqualTo(1L);
    }

    @Test
    void spreadsAcrossTopicsInsteadOfDrillingOne() {
        Plan p = StudyPlanner.plan(in(40, List.of(), ratings(),
                List.of(c(1, "easy", "graphs"), c(2, "easy", "graphs"), c(3, "easy", "heap")), List.of()));
        assertThat(newIds(p.days().get(0))).containsExactly(1L, 3L);
    }

    @Test
    void plannedSolvesBringTheirReviewsNextDayAndAWeekLater() {
        Plan p = StudyPlanner.plan(in(20, List.of(), ratings(),
                List.of(c(1, "easy", "graphs"), external(2, "easy", "heap"), c(3, "easy", "trees")), List.of()));
        assertThat(newIds(p.days().get(0))).containsExactly(1L);
        Day d1 = p.days().get(1);
        assertThat(d1.items()).extracting(Item::kind, Item::problemId).containsExactly(
                org.assertj.core.groups.Tuple.tuple("review", 1L));
        assertThat(p.days().get(2).items()).extracting(Item::problemId).containsExactly(3L);
        // external problems: no review planned; day 3 reviews problem 3, so the external one lands on day 4
        assertThat(p.days().get(3).items()).extracting(Item::kind).containsExactly("review");
        assertThat(p.days().get(4).items()).extracting(Item::problemId).containsExactly(2L);
        assertThat(p.days().get(5).items()).isEmpty();
        assertThat(p.days().get(6).items()).isEmpty(); // problem 1's second review is on day 7, past the plan

        Plan longer = StudyPlanner.plan(new Input(TODAY, 20, 10, List.of(), ratings(),
                List.of(c(1, "easy", "graphs"), external(2, "easy", "heap"), c(3, "easy", "trees")), List.of(), null));
        assertThat(longer.days().get(7).items()).extracting(Item::kind, Item::problemId).containsExactly(
                org.assertj.core.groups.Tuple.tuple("review", 1L));
        assertThat(longer.days().get(9).items()).extracting(Item::kind, Item::problemId).containsExactly(
                org.assertj.core.groups.Tuple.tuple("review", 3L));
    }

    @Test
    void judgedProblemsBeatEqualExternalOnes() {
        Plan p = StudyPlanner.plan(in(20, List.of(), ratings(),
                List.of(external(1, "easy", "graphs"), c(2, "easy", "graphs")), List.of()));
        assertThat(newIds(p.days().get(0))).containsExactly(2L);
        assertThat(p.days().get(0).items().getFirst().judgeable()).isTrue();
    }

    @Test
    void deadlinesSetTheHorizonAndTheReasons() {
        List<Deadline> ds = List.of(
                new Deadline(1, "Acme", "SWE Intern", TODAY.plusDays(2)),
                new Deadline(2, "Globex", "New Grad", TODAY.plusDays(4)),
                new Deadline(3, "Gone", "Old", TODAY.minusDays(1)));
        List<Candidate> cands = new ArrayList<>();
        for (int i = 1; i <= 10; i++) {
            cands.add(c(i, "easy", i % 2 == 0 ? "graphs" : "heap"));
        }
        Plan p = StudyPlanner.plan(in(20, ds, ratings(), cands, List.of()));
        assertThat(p.until()).isEqualTo(TODAY.plusDays(3)); // the day before the last deadline
        assertThat(p.days()).hasSize(4);
        assertThat(p.deadlines()).extracting(Deadline::company).containsExactly("Acme", "Globex");
        assertThat(p.days().get(0).items().getFirst().forCompanies()).containsExactly("Acme", "Globex");
        assertThat(p.days().get(2).deadlines()).extracting(Deadline::company).containsExactly("Acme");
        // on Acme's day, only Globex is still ahead
        Item onDay2 = p.days().get(2).items().stream().filter(i -> i.kind().equals("new")).findFirst().orElseThrow();
        assertThat(onDay2.forCompanies()).containsExactly("Globex");
    }

    @Test
    void aDeadlineTodayStillPlansTodayAndFarOnesAreCapped() {
        Plan today = StudyPlanner.plan(in(20, List.of(new Deadline(1, "Acme", "x", TODAY)), ratings(),
                List.of(c(1, "easy", "graphs")), List.of()));
        assertThat(today.days()).hasSize(1);
        Plan far = StudyPlanner.plan(in(20, List.of(new Deadline(1, "Acme", "x", TODAY.plusDays(90))), ratings(),
                List.of(c(1, "easy", "graphs")), List.of()));
        assertThat(far.days()).hasSize(StudyPlanner.MAX_DAYS);
    }

    @Test
    void companyTopicWeightsReplaceTheUniformDefault() {
        Function<String, Map<String, Double>> profiles = company -> Map.of("graphs", 1.0);
        Input input = new Input(TODAY, 40, 7, List.of(new Deadline(1, "Acme", "x", TODAY.plusDays(5))),
                ratings("graphs", 1500), List.of(c(1, "easy", "heap"), c(2, "easy", "graphs")), List.of(), profiles);
        Plan p = StudyPlanner.plan(input);
        assertThat(p.uniformTopics()).isFalse();
        assertThat(allNew(p)).containsExactly(2L); // heap never shows up for Acme
    }

    @Test
    void theSameInputGivesTheSamePlan() {
        List<Candidate> cands = new ArrayList<>();
        for (int i = 1; i <= 20; i++) {
            cands.add(c(i, "medium", "graphs", "heap"));
        }
        Input input = in(90, List.of(), ratings(), cands, List.of());
        assertThat(StudyPlanner.plan(input)).isEqualTo(StudyPlanner.plan(input));
    }
}

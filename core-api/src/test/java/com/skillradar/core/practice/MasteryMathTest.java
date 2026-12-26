package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.within;

import org.junit.jupiter.api.Test;

import com.skillradar.core.practice.MasteryMath.Schedule;

class MasteryMathTest {

    @Test
    void expectedScoreIsSymmetricAndCentred() {
        assertThat(MasteryMath.expected(1400, 1400)).isEqualTo(0.5);
        assertThat(MasteryMath.expected(1800, 1400)).isCloseTo(10.0 / 11, within(1e-9));
        assertThat(MasteryMath.expected(1200, 1400) + MasteryMath.expected(1400, 1200)).isCloseTo(1, within(1e-12));
    }

    @Test
    void masteryIsTheChanceOfSolvingAMedium() {
        assertThat(MasteryMath.mastery(MasteryMath.MEDIUM)).isEqualTo(0.5);
        assertThat(MasteryMath.mastery(MasteryMath.START)).isCloseTo(0.240, within(0.001));
        assertThat(MasteryMath.mastery(1700)).isGreaterThan(0.8);
    }

    @Test
    void difficultyBases() {
        assertThat(MasteryMath.base("easy")).isLessThan(MasteryMath.base("medium"));
        assertThat(MasteryMath.base("medium")).isEqualTo(MasteryMath.MEDIUM);
        assertThat(MasteryMath.base("hard")).isGreaterThan(MasteryMath.base("medium"));
    }

    @Test
    void repeatedFailuresCostLessAndLess() {
        assertThat(MasteryMath.userK(0)).isEqualTo(MasteryMath.USER_K);
        assertThat(MasteryMath.userK(1)).isEqualTo(MasteryMath.USER_K / 2);
        assertThat(MasteryMath.userK(9)).isEqualTo(MasteryMath.USER_K / 10);
        assertThat(MasteryMath.userK(-1)).isEqualTo(MasteryMath.USER_K);
        assertThat(MasteryMath.tagWeight(0)).isEqualTo(1);
        assertThat(MasteryMath.tagWeight(2)).isEqualTo(MasteryMath.SECONDARY_TAG_WEIGHT);
    }

    @Test
    void sm2IntervalsGrow() {
        Schedule s = MasteryMath.review(Schedule.NEW, 5);
        assertThat(s.intervalDays()).isEqualTo(1);
        assertThat(s.repetitions()).isEqualTo(1);
        assertThat(s.easiness()).isCloseTo(2.6, within(1e-9));
        s = MasteryMath.review(s, 4);
        assertThat(s.intervalDays()).isEqualTo(6);
        s = MasteryMath.review(s, 4);
        assertThat(s.intervalDays()).isEqualTo((int) Math.round(6 * 2.6));
        assertThat(s.repetitions()).isEqualTo(3);
    }

    @Test
    void failedReviewStartsOverButKeepsLowerEasiness() {
        Schedule s = new Schedule(2.5, 4, 40);
        Schedule after = MasteryMath.review(s, MasteryMath.REVIEW_FAILED);
        assertThat(after.intervalDays()).isEqualTo(1);
        assertThat(after.repetitions()).isZero();
        assertThat(after.easiness()).isLessThan(2.5);
    }

    @Test
    void easinessHasAFloor() {
        Schedule s = Schedule.NEW;
        for (int i = 0; i < 20; i++) {
            s = MasteryMath.review(s, 0);
        }
        assertThat(s.easiness()).isEqualTo(MasteryMath.MIN_EASINESS);
    }

    @Test
    void firstSolveQuality() {
        assertThat(MasteryMath.firstSolveQuality(1)).isEqualTo(5);
        assertThat(MasteryMath.firstSolveQuality(2)).isEqualTo(4);
        assertThat(MasteryMath.firstSolveQuality(7)).isEqualTo(3);
    }
}

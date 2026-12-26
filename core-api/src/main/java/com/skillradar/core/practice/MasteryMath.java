package com.skillradar.core.practice;

/**
 * The numbers behind mastery tracking, kept free of I/O so they can be tested
 * on their own.
 *
 * <p>Elo: a user has a rating per topic, a problem has a rating (a base for
 * its difficulty plus a learned offset). A rated attempt moves the user's
 * rating by K * (outcome - expected). K shrinks with every failed attempt on
 * the same problem, so ten wrong answers do not cost ten times as much as
 * one, and nothing moves once the problem is solved. Mastery is the expected
 * score against a medium problem: the chance of solving a typical medium.
 *
 * <p>SM-2: a solved problem comes back for review after 1 day, then 6, then
 * the previous interval times its easiness factor; a failed review starts
 * over at 1 day. Quality on first solve: 5 if solved on the first attempt, 4
 * on the second, 3 after that.
 */
public final class MasteryMath {

    public static final double START = 1200;
    public static final double MEDIUM = 1400;
    public static final double USER_K = 40;
    public static final double PROBLEM_K = 16;
    /** A problem's first tag is its main topic; other tags count half. */
    public static final double SECONDARY_TAG_WEIGHT = 0.5;
    public static final double MIN_EASINESS = 1.3;
    /** Quality given to a passed or failed review. */
    public static final int REVIEW_PASSED = 4;
    public static final int REVIEW_FAILED = 2;

    private MasteryMath() {}

    public static double base(String difficulty) {
        return switch (difficulty) {
            case "easy" -> 1100;
            case "hard" -> 1700;
            default -> MEDIUM;
        };
    }

    /** Probability that a user with rating {@code user} solves a problem rated {@code problem}. */
    public static double expected(double user, double problem) {
        return 1 / (1 + Math.pow(10, (problem - user) / 400));
    }

    /** K for a user's attempt after {@code priorAttempts} failed ones on the same problem. */
    public static double userK(int priorAttempts) {
        return USER_K / (1 + Math.max(0, priorAttempts));
    }

    public static double tagWeight(int index) {
        return index == 0 ? 1 : SECONDARY_TAG_WEIGHT;
    }

    /** 0..1: the chance of solving a medium problem at this rating. */
    public static double mastery(double rating) {
        return expected(rating, MEDIUM);
    }

    /** SM-2 quality of a first solve that took {@code attempts} rated attempts (including the AC). */
    public static int firstSolveQuality(int attempts) {
        return attempts <= 1 ? 5 : attempts == 2 ? 4 : 3;
    }

    public record Schedule(double easiness, int repetitions, int intervalDays) {
        public static final Schedule NEW = new Schedule(2.5, 0, 0);
    }

    /** One SM-2 step with quality 0..5. */
    public static Schedule review(Schedule s, int quality) {
        int q = Math.clamp(quality, 0, 5);
        double easiness = Math.max(MIN_EASINESS, s.easiness() + 0.1 - (5 - q) * (0.08 + (5 - q) * 0.02));
        if (q < 3) {
            return new Schedule(easiness, 0, 1);
        }
        int interval = switch (s.repetitions()) {
            case 0 -> 1;
            case 1 -> 6;
            default -> (int) Math.round(s.intervalDays() * s.easiness());
        };
        return new Schedule(easiness, s.repetitions() + 1, interval);
    }
}

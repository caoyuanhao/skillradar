package com.skillradar.core.trends;

import java.util.Locale;

/** GraphQL enums for trend slices; the analytics API takes their lower-case names. */
public final class TrendEnums {

    private TrendEnums() {}

    public enum Family {
        TECH, SOFTWARE, ML_AI, DATA, INFRA_DEVOPS, SECURITY, QA, HARDWARE, RESEARCH, PRODUCT,
        DESIGN, BUSINESS_OPS, SALES_MARKETING, OTHER;

        public String api() {
            return name().toLowerCase(Locale.ROOT);
        }
    }

    public enum Level {
        ALL, INTERN, NEW_GRAD, MID, SENIOR, STAFF_PLUS, MANAGER;

        public String api() {
            return name().toLowerCase(Locale.ROOT);
        }
    }

    public enum GrowthDirection {
        UP, DOWN;

        public String api() {
            return name().toLowerCase(Locale.ROOT);
        }
    }

    public enum Cohort {
        OPEN, NEW;

        public String api() {
            return name().toLowerCase(Locale.ROOT);
        }
    }
}

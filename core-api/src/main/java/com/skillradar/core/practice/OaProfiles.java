package com.skillradar.core.practice;

import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * How often a company's OAs touch each topic (DESIGN §6a). Pure, no I/O.
 *
 * <p>Evidence is a set of coding questions with topic labels, from the public
 * index and from user reports. Few companies have more than a handful, so each
 * topic's share leans on the mix over all OAs:
 *
 * <pre>
 *   share(t) = (n_t + K × prior(t)) / (n + K)
 * </pre>
 *
 * K was picked by cross-validation (analytics.oa.index evaluate). With no
 * evidence the share is the prior itself. A question can touch several
 * topics, so shares don't add up to 1.
 *
 * <p>Two topics need care. "design" is a kind of question, not a label on a
 * coding question: its share is that of design questions, and the others are
 * shares of the rest. Narrow topics the index has no labels for (BFS under
 * graphs, prefix sums under arrays) get a fixed fraction of their parent.
 */
public final class OaProfiles {

    public static final String DESIGN = "design";
    /** One user's questions about a company count at most as much as this many. */
    public static final double MAX_PER_USER = 4;

    private OaProfiles() {}

    public record Child(String parent, double share) {}

    /** The mix over all OAs. */
    public record Prior(double strength, double designShare, Map<String, Double> topics, Map<String, Child> children) {}

    /** Weighted question counts. coding includes questions without topic labels; labelled doesn't. */
    public record Evidence(double coding, double labelled, double design, Map<String, Double> topics) {

        public static final Evidence NONE = new Evidence(0, 0, 0, Map.of());

        public Evidence plus(Evidence o) {
            Map<String, Double> sum = new HashMap<>(topics);
            o.topics.forEach((t, n) -> sum.merge(t, n, Double::sum));
            return new Evidence(coding + o.coding, labelled + o.labelled, design + o.design, sum);
        }
    }

    /**
     * One user's reported questions (their topics) as evidence. A question
     * tagged "design" counts as a design question. Narrow topics count for
     * their parent. More than {@link #MAX_PER_USER} questions are scaled down.
     */
    public static Evidence ofUser(List<? extends Set<String>> questions, Map<String, Child> children) {
        double w = Math.min(1, MAX_PER_USER / Math.max(1, questions.size()));
        double coding = 0;
        double labelled = 0;
        double design = 0;
        Map<String, Double> topics = new HashMap<>();
        for (Set<String> q : questions) {
            if (q.contains(DESIGN)) {
                design += w;
                continue;
            }
            coding += w;
            if (q.isEmpty()) {
                continue;
            }
            labelled += w;
            Set<String> parents = new HashSet<>();
            for (String t : q) {
                parents.add(children.containsKey(t) ? children.get(t).parent() : t);
            }
            for (String t : parents) {
                topics.merge(t, w, Double::sum);
            }
        }
        return new Evidence(coding, labelled, design, topics);
    }

    /** Topic → share of the company's coding questions that touch it, for every topic of the prior. */
    public static Map<String, Double> shares(Prior prior, Evidence e) {
        double k = prior.strength();
        double design = (e.design() + k * prior.designShare()) / (e.design() + e.coding() + k);
        Map<String, Double> out = new LinkedHashMap<>();
        prior.topics().forEach((t, p) ->
                out.put(t, (1 - design) * (e.topics().getOrDefault(t, 0.0) + k * p) / (e.labelled() + k)));
        prior.children().forEach((t, c) -> out.put(t, c.share() * out.getOrDefault(c.parent(), 0.0)));
        out.put(DESIGN, design);
        return out;
    }

    /**
     * Shares scaled to average 1 over the topics. The planner gives topics of
     * a company without a profile weight 1, so without this such a company
     * would outweigh one that has a profile.
     */
    public static Map<String, Double> weights(Map<String, Double> shares) {
        double mean = shares.values().stream().mapToDouble(Double::doubleValue).average().orElse(0);
        Map<String, Double> out = new LinkedHashMap<>();
        shares.forEach((t, s) -> out.put(t, mean > 0 ? s / mean : 1));
        return out;
    }

    /** Median, rounded half up; null when empty. */
    public static Integer median(List<Integer> values) {
        if (values.isEmpty()) {
            return null;
        }
        List<Integer> v = values.stream().sorted().toList();
        int mid = v.size() / 2;
        return v.size() % 2 == 1 ? v.get(mid) : (int) Math.round((v.get(mid - 1) + v.get(mid)) / 2.0);
    }
}

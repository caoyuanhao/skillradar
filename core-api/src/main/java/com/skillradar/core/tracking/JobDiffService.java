package com.skillradar.core.tracking;

import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Service;

import com.github.difflib.DiffUtils;
import com.github.difflib.patch.AbstractDelta;

/**
 * What changed between two versions of a posting: a line diff of the text
 * and, more useful at a glance, which skills were added, removed or changed
 * requirement level (from the skill engine's extraction of each version).
 */
@Service
public class JobDiffService {

    /** Equal runs longer than this are shortened to their first and last CONTEXT lines. */
    static final int COLLAPSE = 6;
    static final int CONTEXT = 2;

    public record Version(long versionId, int versionNo, Instant capturedAt) {}

    /** type: equal | insert | delete | change. skipped: lines elided from an equal run. */
    public record Hunk(String type, List<String> oldLines, List<String> newLines, int skipped) {}

    public record SkillChange(String id, String name, String from, String to) {}

    public record Diff(
            long jobId,
            Version from,
            Version to,
            List<Hunk> hunks,
            List<SkillChange> addedSkills,
            List<SkillChange> removedSkills,
            List<SkillChange> changedLevel) {}

    public static class NotFound extends RuntimeException {
        public NotFound(String what) {
            super(what + " not found");
        }
    }

    private final JdbcClient jdbc;

    public JobDiffService(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    public List<Version> versions(long jobId) {
        List<Version> v = jdbc.sql("SELECT id AS version_id, version_no, captured_at FROM ingestion.job_versions"
                        + " WHERE job_id = ? ORDER BY version_no")
                .param(jobId)
                .query(Version.class)
                .list();
        if (v.isEmpty()) {
            throw new NotFound("job");
        }
        return v;
    }

    /** from / to are version numbers; defaults: to = latest, from = the one before it. */
    public Diff diff(long jobId, Integer from, Integer to) {
        List<Version> all = versions(jobId);
        Version newer = to == null ? all.getLast() : find(all, to);
        Version older = from == null
                ? all.stream().filter(v -> v.versionNo() < newer.versionNo()).reduce((a, b) -> b).orElse(newer)
                : find(all, from);
        List<String> a = lines(text(older.versionId()));
        List<String> b = lines(text(newer.versionId()));

        List<Hunk> hunks = new ArrayList<>();
        for (AbstractDelta<String> d : DiffUtils.diff(a, b, true).getDeltas()) {
            List<String> src = d.getSource().getLines();
            List<String> tgt = d.getTarget().getLines();
            switch (d.getType()) {
                case EQUAL -> hunks.add(collapse(src));
                case INSERT -> hunks.add(new Hunk("insert", List.of(), tgt, 0));
                case DELETE -> hunks.add(new Hunk("delete", src, List.of(), 0));
                case CHANGE -> hunks.add(new Hunk("change", src, tgt, 0));
            }
        }

        Map<String, String[]> before = skills(older.versionId());
        Map<String, String[]> after = skills(newer.versionId());
        List<SkillChange> added = new ArrayList<>();
        List<SkillChange> removed = new ArrayList<>();
        List<SkillChange> changed = new ArrayList<>();
        after.forEach((id, s) -> {
            String[] old = before.get(id);
            if (old == null) {
                added.add(new SkillChange(id, s[0], null, s[1]));
            } else if (!old[1].equals(s[1])) {
                changed.add(new SkillChange(id, s[0], old[1], s[1]));
            }
        });
        before.forEach((id, s) -> {
            if (!after.containsKey(id)) {
                removed.add(new SkillChange(id, s[0], s[1], null));
            }
        });
        return new Diff(jobId, older, newer, hunks, added, removed, changed);
    }

    static Hunk collapse(List<String> equal) {
        if (equal.size() <= COLLAPSE) {
            return new Hunk("equal", equal, equal, 0);
        }
        List<String> kept = new ArrayList<>(equal.subList(0, CONTEXT));
        kept.addAll(equal.subList(equal.size() - CONTEXT, equal.size()));
        return new Hunk("equal", kept, kept, equal.size() - 2 * CONTEXT);
    }

    private static Version find(List<Version> all, int no) {
        return all.stream().filter(v -> v.versionNo() == no).findFirst()
                .orElseThrow(() -> new NotFound("version " + no));
    }

    private String text(long versionId) {
        return jdbc.sql("SELECT description_text FROM ingestion.job_versions WHERE id = ?")
                .param(versionId).query(String.class).single();
    }

    static List<String> lines(String text) {
        return Arrays.stream(text.split("\\R")).map(String::stripTrailing).filter(l -> !l.isBlank()).toList();
    }

    /** skill id → [name, requirement] for one version. */
    private Map<String, String[]> skills(long versionId) {
        return jdbc.sql("""
                        SELECT js.skill_id, s.name, js.requirement
                        FROM skills.job_skills js JOIN skills.skills s ON s.id = js.skill_id
                        WHERE js.job_version_id = ?""")
                .param(versionId)
                .query((rs, i) -> new String[] {rs.getString(1), rs.getString(2), rs.getString(3)})
                .list()
                .stream()
                .collect(Collectors.toMap(r -> r[0], r -> new String[] {r[1], r[2]}, (x, y) -> x,
                        java.util.TreeMap::new));
    }
}

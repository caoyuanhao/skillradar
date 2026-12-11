package com.skillradar.core.resume;

import java.time.Instant;
import java.util.Collection;
import java.util.List;
import java.util.Set;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

/** core.user_skills, joined with the taxonomy (skills.skills) for names. */
@Repository
public class UserSkillRepository {

    public record UserSkill(
            String skillId,
            String name,
            String category,
            String categoryName,
            String state,
            String source,
            Long resumeId,
            List<String> evidence,
            Instant updatedAt) {}

    public record SkillRef(String id, String name, String category, String categoryName) {}

    /** What happened to a detected skill when a résumé was applied. */
    public enum Outcome { ADDED, UPDATED, KEPT_MANUAL, KEPT_DISMISSED }

    private final JdbcClient jdbc;

    public UserSkillRepository(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    public List<UserSkill> list(long userId) {
        return jdbc.sql("""
                        SELECT us.skill_id, s.name, s.category, c.name AS category_name, us.state, us.source,
                               us.resume_id, us.evidence, us.updated_at
                        FROM core.user_skills us
                        JOIN skills.skills s ON s.id = us.skill_id
                        JOIN skills.categories c ON c.id = s.category
                        WHERE us.user_id = ?
                        ORDER BY us.state, c.name, s.name""")
                .param(userId)
                .query((rs, i) -> new UserSkill(
                        rs.getString("skill_id"),
                        rs.getString("name"),
                        rs.getString("category"),
                        rs.getString("category_name"),
                        rs.getString("state"),
                        rs.getString("source"),
                        (Long) rs.getObject("resume_id"),
                        List.of((String[]) rs.getArray("evidence").getArray()),
                        rs.getTimestamp("updated_at").toInstant()))
                .list();
    }

    /** Existing taxonomy skills among the given ids. */
    public Set<String> existing(Collection<String> ids) {
        if (ids.isEmpty()) {
            return Set.of();
        }
        return Set.copyOf(jdbc.sql("SELECT id FROM skills.skills WHERE id = ANY (?)")
                .param(ids.toArray(String[]::new))
                .query(String.class)
                .list());
    }

    public List<SkillRef> search(String q, int limit) {
        return jdbc.sql("""
                        SELECT s.id, s.name, s.category, c.name AS category_name
                        FROM skills.skills s JOIN skills.categories c ON c.id = s.category
                        WHERE s.name ILIKE '%' || ? || '%' OR s.id ILIKE '%' || ? || '%'
                        ORDER BY (lower(s.name) = lower(?)) DESC, (s.name ILIKE ? || '%') DESC, length(s.name), s.name
                        LIMIT ?""")
                .params(q, q, q, q, limit)
                .query(SkillRef.class)
                .list();
    }

    /**
     * Applies one detected skill from a résumé. New skills are added as
     * confirmed; a résumé-sourced row is refreshed; the user's own choices
     * (manual additions, removals) are left alone.
     */
    public Outcome applyDetected(long userId, String skillId, long resumeId, List<String> terms) {
        String[] evidence = terms.toArray(String[]::new);
        int inserted = jdbc.sql("""
                        INSERT INTO core.user_skills (user_id, skill_id, state, source, resume_id, evidence)
                        VALUES (?, ?, 'confirmed', 'resume', ?, ?)
                        ON CONFLICT (user_id, skill_id) DO NOTHING""")
                .params(userId, skillId, resumeId, evidence)
                .update();
        if (inserted == 1) {
            return Outcome.ADDED;
        }
        String[] row = jdbc.sql("SELECT state, source FROM core.user_skills WHERE user_id = ? AND skill_id = ?")
                .params(userId, skillId)
                .query((rs, i) -> new String[] {rs.getString(1), rs.getString(2)})
                .single();
        if ("dismissed".equals(row[0])) {
            return Outcome.KEPT_DISMISSED;
        }
        if ("manual".equals(row[1])) {
            return Outcome.KEPT_MANUAL;
        }
        jdbc.sql("UPDATE core.user_skills SET resume_id = ?, evidence = ?, updated_at = now()"
                        + " WHERE user_id = ? AND skill_id = ?")
                .params(resumeId, evidence, userId, skillId)
                .update();
        return Outcome.UPDATED;
    }

    /** The user says they have this skill (adds it, or restores a dismissed one). */
    public void confirm(long userId, String skillId) {
        jdbc.sql("""
                        INSERT INTO core.user_skills (user_id, skill_id, state, source)
                        VALUES (?, ?, 'confirmed', 'manual')
                        ON CONFLICT (user_id, skill_id)
                        DO UPDATE SET state = 'confirmed', updated_at = now()""")
                .params(userId, skillId)
                .update();
    }

    /** The user says they do not have this skill; remembered so résumés do not re-add it. */
    public void dismiss(long userId, String skillId) {
        jdbc.sql("""
                        INSERT INTO core.user_skills (user_id, skill_id, state, source)
                        VALUES (?, ?, 'dismissed', 'manual')
                        ON CONFLICT (user_id, skill_id)
                        DO UPDATE SET state = 'dismissed', updated_at = now()""")
                .params(userId, skillId)
                .update();
    }
}

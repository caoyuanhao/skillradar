package com.skillradar.core.tracking;

import java.time.Instant;
import java.util.List;
import java.util.Optional;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

/** Read-only view of postings and companies collected by ingestion. */
@Repository
public class JobCatalog {

    public record JobRef(
            long id, long companyId, String company, String title, String location, String url, String status) {}

    public record CompanyRef(long id, String name, int openJobs) {}

    public record JdVersion(long versionId, int versionNo, String text, Instant capturedAt) {}

    private static final String JOB = """
            SELECT j.id, j.company_id, c.name AS company, j.title, j.location, j.url, j.status
            FROM ingestion.jobs j JOIN ingestion.companies c ON c.id = j.company_id""";

    private final JdbcClient jdbc;

    public JobCatalog(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    /** Postings whose title or company contains every word of the query. */
    public List<JobRef> searchJobs(String q, Long companyId, boolean openOnly, int limit) {
        String[] words = q.strip().split("\\s+");
        StringBuilder where = new StringBuilder(" WHERE true");
        List<Object> params = new java.util.ArrayList<>();
        for (String w : words) {
            if (!w.isEmpty()) {
                where.append(" AND (j.title ILIKE '%' || ? || '%' OR c.name ILIKE '%' || ? || '%')");
                params.add(w);
                params.add(w);
            }
        }
        if (companyId != null) {
            where.append(" AND j.company_id = ?");
            params.add(companyId);
        }
        if (openOnly) {
            where.append(" AND j.status = 'OPEN'");
        }
        params.add(limit);
        return jdbc.sql(JOB + where + " ORDER BY j.status DESC, j.first_seen_at DESC, j.id DESC LIMIT ?")
                .params(params)
                .query(JobRef.class)
                .list();
    }

    public Optional<JobRef> job(long id) {
        return jdbc.sql(JOB + " WHERE j.id = ?").param(id).query(JobRef.class).optional();
    }

    public List<CompanyRef> searchCompanies(String q, int limit) {
        return jdbc.sql("""
                        SELECT c.id, c.name, count(j.id) FILTER (WHERE j.status = 'OPEN') AS open_jobs
                        FROM ingestion.companies c LEFT JOIN ingestion.jobs j ON j.company_id = c.id
                        WHERE c.name ILIKE '%' || ? || '%'
                        GROUP BY c.id, c.name
                        ORDER BY (lower(c.name) = lower(?)) DESC, open_jobs DESC, c.name LIMIT ?""")
                .params(q.strip(), q.strip(), limit)
                .query(CompanyRef.class)
                .list();
    }

    public Optional<CompanyRef> company(long id) {
        return jdbc.sql("""
                        SELECT c.id, c.name, count(j.id) FILTER (WHERE j.status = 'OPEN') AS open_jobs
                        FROM ingestion.companies c LEFT JOIN ingestion.jobs j ON j.company_id = c.id
                        WHERE c.id = ? GROUP BY c.id, c.name""")
                .param(id)
                .query(CompanyRef.class)
                .optional();
    }

    /** The posting's current description, as ingestion last versioned it. */
    public Optional<JdVersion> currentVersion(long jobId) {
        return jdbc.sql("""
                        SELECT v.id AS version_id, v.version_no, v.description_text AS text, v.captured_at
                        FROM ingestion.jobs j
                        JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
                        WHERE j.id = ?""")
                .param(jobId)
                .query(JdVersion.class)
                .optional();
    }
}

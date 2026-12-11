package com.skillradar.core.tracking;

import java.time.Instant;
import java.util.List;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.tracking.JobCatalog.CompanyRef;
import com.skillradar.core.tracking.JobCatalog.JobRef;

/** Watched companies and jobs, plus search over tracked postings. */
@RestController
@RequestMapping("/api/v1")
public class WatchlistController {

    public record WatchRequest(@NotNull @Pattern(regexp = "company|job") String targetType, @NotNull Long targetId) {}

    /** A watched item with what the user needs to recognise it. */
    public record WatchItem(
            long id, String targetType, long targetId, String name, String company, String status, Integer openJobs,
            Instant createdAt) {}

    static class TargetNotFound extends RuntimeException {
        TargetNotFound(String what) {
            super(what + " not found");
        }
    }

    private final JdbcClient jdbc;
    private final JobCatalog catalog;

    public WatchlistController(JdbcClient jdbc, JobCatalog catalog) {
        this.jdbc = jdbc;
        this.catalog = catalog;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @GetMapping("/jobs")
    public List<JobRef> jobs(
            @RequestParam(defaultValue = "") String q,
            @RequestParam(required = false) Long companyId,
            @RequestParam(defaultValue = "true") boolean openOnly,
            @RequestParam(defaultValue = "20") int limit) {
        if (q.isBlank() && companyId == null) {
            return List.of();
        }
        return catalog.searchJobs(q.length() > 100 ? q.substring(0, 100) : q, companyId, openOnly,
                Math.clamp(limit, 1, 50));
    }

    @GetMapping("/companies")
    public List<CompanyRef> companies(@RequestParam String q, @RequestParam(defaultValue = "20") int limit) {
        if (q.isBlank() || q.length() > 80) {
            return List.of();
        }
        return catalog.searchCompanies(q, Math.clamp(limit, 1, 50));
    }

    @GetMapping("/watchlist")
    public List<WatchItem> list(@AuthenticationPrincipal Jwt jwt) {
        return jdbc.sql("""
                        SELECT w.id, w.target_type, w.target_id,
                               coalesce(j.title, c.name) AS name,
                               coalesce(jc.name, c.name) AS company,
                               j.status,
                               CASE WHEN w.target_type = 'company'
                                    THEN (SELECT count(*) FROM ingestion.jobs x
                                          WHERE x.company_id = w.target_id AND x.status = 'OPEN')::int END AS open_jobs,
                               w.created_at
                        FROM core.watchlist w
                        LEFT JOIN ingestion.jobs j ON w.target_type = 'job' AND j.id = w.target_id
                        LEFT JOIN ingestion.companies jc ON jc.id = j.company_id
                        LEFT JOIN ingestion.companies c ON w.target_type = 'company' AND c.id = w.target_id
                        WHERE w.user_id = ?
                        ORDER BY w.created_at DESC, w.id DESC""")
                .param(uid(jwt))
                .query(WatchItem.class)
                .list();
    }

    /** Idempotent: watching something twice returns the existing entry (200) instead of 201. */
    @PostMapping("/watchlist")
    public ResponseEntity<WatchItem> watch(@AuthenticationPrincipal Jwt jwt, @Valid @RequestBody WatchRequest req) {
        boolean exists = "job".equals(req.targetType())
                ? catalog.job(req.targetId()).isPresent()
                : catalog.company(req.targetId()).isPresent();
        if (!exists) {
            throw new TargetNotFound(req.targetType());
        }
        long user = uid(jwt);
        int inserted = jdbc.sql("""
                        INSERT INTO core.watchlist (user_id, target_type, target_id) VALUES (?, ?, ?)
                        ON CONFLICT (user_id, target_type, target_id) DO NOTHING""")
                .params(user, req.targetType(), req.targetId())
                .update();
        WatchItem item = list(jwt).stream()
                .filter(w -> w.targetType().equals(req.targetType()) && w.targetId() == req.targetId())
                .findFirst()
                .orElseThrow();
        return ResponseEntity.status(inserted == 1 ? HttpStatus.CREATED : HttpStatus.OK).body(item);
    }

    @DeleteMapping("/watchlist/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void unwatch(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        int n = jdbc.sql("DELETE FROM core.watchlist WHERE id = ? AND user_id = ?").params(id, uid(jwt)).update();
        if (n == 0) {
            throw new TargetNotFound("watchlist entry");
        }
    }

    @ExceptionHandler(TargetNotFound.class)
    ProblemDetail notFound(TargetNotFound e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }
}

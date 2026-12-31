package com.skillradar.core.practice;

import java.util.List;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** The public problem bank. Signed-in callers also see their progress. */
@RestController
public class ProblemController {

    private final ProblemService problems;

    public ProblemController(ProblemService problems) {
        this.problems = problems;
    }

    private static Long uid(Jwt jwt) {
        return jwt == null ? null : Long.parseLong(jwt.getSubject());
    }

    @GetMapping("/api/v1/problem-tags")
    public List<ProblemService.Tag> tags() {
        return problems.tags();
    }

    /** Companies to filter by; empty when no problem has a company label. */
    @GetMapping("/api/v1/problem-companies")
    public List<ProblemService.Company> companies() {
        return problems.companies();
    }

    @GetMapping("/api/v1/problems")
    public ProblemService.Page list(
            @AuthenticationPrincipal Jwt jwt,
            @RequestParam(required = false) String tag,
            @RequestParam(required = false) String company,
            @RequestParam(required = false) String difficulty,
            @RequestParam(required = false) String kind,
            @RequestParam(required = false) String q,
            @RequestParam(required = false) String status,
            @RequestParam(defaultValue = "0") int page,
            @RequestParam(defaultValue = "50") int size) {
        return problems.list(uid(jwt), tag, company, difficulty, kind, q, status, page, size);
    }

    @GetMapping("/api/v1/problems/{slug}")
    public ProblemService.Detail get(@AuthenticationPrincipal Jwt jwt, @PathVariable String slug) {
        return problems.get(slug, uid(jwt))
                .orElseThrow(() -> new SubmissionService.NotFound("problem not found"));
    }

    @ExceptionHandler(SubmissionService.NotFound.class)
    ProblemDetail notFound(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }

    @ExceptionHandler(IllegalArgumentException.class)
    ProblemDetail invalid(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, e.getMessage());
    }
}

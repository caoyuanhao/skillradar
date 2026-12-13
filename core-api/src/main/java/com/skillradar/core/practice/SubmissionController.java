package com.skillradar.core.practice;

import java.net.URI;
import java.util.List;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotNull;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.practice.SubmissionService.Detail;
import com.skillradar.core.practice.SubmissionService.Summary;

/** Submitting code for judging and reading the results: /api/v1/submissions. */
@RestController
@RequestMapping("/api/v1/submissions")
public class SubmissionController {

    public record CreateRequest(@NotNull Long problemId, @NotNull String language, @NotNull String source) {}

    private final SubmissionService submissions;

    public SubmissionController(SubmissionService submissions) {
        this.submissions = submissions;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    /** 202: the submission is queued; poll GET /{id} (or wait for the push) for the verdict. */
    @PostMapping
    public ResponseEntity<Summary> create(@AuthenticationPrincipal Jwt jwt, @Valid @RequestBody CreateRequest r) {
        Summary s = submissions.create(uid(jwt), r.problemId(), r.language(), r.source());
        return ResponseEntity.accepted().location(URI.create("/api/v1/submissions/" + s.id())).body(s);
    }

    @GetMapping("/{id}")
    public Detail get(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return submissions.get(uid(jwt), id).orElseThrow(() -> new SubmissionService.NotFound("submission not found"));
    }

    @GetMapping
    public List<Summary> list(
            @AuthenticationPrincipal Jwt jwt,
            @RequestParam(required = false) Long problemId,
            @RequestParam(defaultValue = "20") int limit) {
        return submissions.list(uid(jwt), problemId, limit);
    }

    @ExceptionHandler(SubmissionService.NotFound.class)
    ProblemDetail notFound(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }

    @ExceptionHandler(SubmissionService.NotJudgeable.class)
    ProblemDetail notJudgeable(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.UNPROCESSABLE_CONTENT, e.getMessage());
    }

    @ExceptionHandler(SubmissionService.TooMany.class)
    ResponseEntity<ProblemDetail> tooMany(RuntimeException e) {
        return ResponseEntity.status(HttpStatus.TOO_MANY_REQUESTS).header("Retry-After", "10")
                .body(ProblemDetail.forStatusAndDetail(HttpStatus.TOO_MANY_REQUESTS, e.getMessage()));
    }

    @ExceptionHandler(IllegalArgumentException.class)
    ProblemDetail invalid(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, e.getMessage());
    }
}

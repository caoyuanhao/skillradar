package com.skillradar.core.practice;

import java.util.LinkedHashSet;
import java.util.List;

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

import com.skillradar.core.practice.MockExamService.Exam;
import com.skillradar.core.practice.MockExamService.ExamSummary;

/** Timed mock exams: /api/v1/mock-exams. */
@RestController
@RequestMapping("/api/v1/mock-exams")
public class MockExamController {

    /**
     * focus: topic slugs; empty or missing means the weakest topics. company: weigh topics by its OA profile, or,
     * with onlyCompany, take only problems reported there.
     */
    public record StartBody(
            Integer questions, Integer minutes, List<String> focus, String company, Boolean onlyCompany) {}

    private final MockExamService exams;

    public MockExamController(MockExamService exams) {
        this.exams = exams;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @PostMapping
    public ResponseEntity<Exam> start(@AuthenticationPrincipal Jwt jwt, @RequestBody StartBody body) {
        Exam e = exams.start(uid(jwt), body.questions() == null ? 2 : body.questions(),
                body.minutes() == null ? 60 : body.minutes(),
                body.focus() == null ? new LinkedHashSet<>() : new LinkedHashSet<>(body.focus()),
                body.company(), Boolean.TRUE.equals(body.onlyCompany()));
        return ResponseEntity.status(HttpStatus.CREATED).body(e);
    }

    @GetMapping
    public List<ExamSummary> list(@AuthenticationPrincipal Jwt jwt, @RequestParam(defaultValue = "20") int limit) {
        return exams.list(uid(jwt), limit);
    }

    /** The exam in progress, or 204 when there is none. */
    @GetMapping("/active")
    public ResponseEntity<Exam> active(@AuthenticationPrincipal Jwt jwt) {
        return exams.active(uid(jwt)).map(ResponseEntity::ok).orElseGet(() -> ResponseEntity.noContent().build());
    }

    @GetMapping("/{id}")
    public Exam get(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return exams.get(uid(jwt), id).orElseThrow(() -> new SubmissionService.NotFound("mock exam not found"));
    }

    @PostMapping("/{id}/finish")
    public Exam finish(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return exams.finish(uid(jwt), id).orElseThrow(() -> new SubmissionService.NotFound("mock exam not found"));
    }

    @ExceptionHandler(SubmissionService.NotFound.class)
    ProblemDetail notFound(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }

    @ExceptionHandler(MockExamService.Conflict.class)
    ProblemDetail conflict(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, e.getMessage());
    }

    @ExceptionHandler(IllegalArgumentException.class)
    ProblemDetail invalid(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, e.getMessage());
    }
}

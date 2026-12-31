package com.skillradar.core.interview;

import java.util.List;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.interview.MockEvaluationService.Evaluation;
import com.skillradar.core.interview.MockInterviewService.Session;
import com.skillradar.core.interview.MockInterviewService.Status;
import com.skillradar.core.interview.MockInterviewService.Summary;

/** Mock interviews in writing: /api/v1/mock-interviews. */
@RestController
@RequestMapping("/api/v1/mock-interviews")
public class MockInterviewController {

    /** level: what the candidate is preparing for, or none. themes: ids from the status; empty for any. */
    public record StartBody(Integer minutes, String level, List<String> themes) {}

    /** turns: the interview's number of answers when this one was written. */
    public record AnswerBody(int turns, String text) {}

    public record ConsentBody(int version) {}

    private final MockInterviewService interviews;
    private final MockEvaluationService evaluations;

    public MockInterviewController(MockInterviewService interviews, MockEvaluationService evaluations) {
        this.interviews = interviews;
        this.evaluations = evaluations;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    /** Whether an interview can be started now, and with which settings. */
    @GetMapping("/status")
    public Status status(@AuthenticationPrincipal Jwt jwt) {
        return interviews.status(uid(jwt));
    }

    @PutMapping("/consent")
    public ResponseEntity<Void> consent(@AuthenticationPrincipal Jwt jwt, @RequestBody ConsentBody body) {
        interviews.consent(uid(jwt), body.version());
        return ResponseEntity.noContent().build();
    }

    @DeleteMapping("/consent")
    public ResponseEntity<Void> withdraw(@AuthenticationPrincipal Jwt jwt) {
        interviews.withdraw(uid(jwt));
        return ResponseEntity.noContent().build();
    }

    @PostMapping
    public ResponseEntity<Session> start(@AuthenticationPrincipal Jwt jwt, @RequestBody StartBody body) {
        Session s = interviews.start(uid(jwt), body.minutes() == null ? 30 : body.minutes(), body.level(),
                body.themes() == null ? List.of() : body.themes());
        return ResponseEntity.status(HttpStatus.CREATED).body(s);
    }

    @GetMapping
    public List<Summary> list(@AuthenticationPrincipal Jwt jwt, @RequestParam(defaultValue = "20") int limit) {
        return interviews.list(uid(jwt), limit);
    }

    /** The interview in progress, or 204 when there is none. */
    @GetMapping("/active")
    public ResponseEntity<Session> active(@AuthenticationPrincipal Jwt jwt) {
        return interviews.active(uid(jwt)).map(ResponseEntity::ok).orElseGet(() -> ResponseEntity.noContent().build());
    }

    @GetMapping("/{id}")
    public Session get(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return interviews.get(uid(jwt), id).orElseThrow(MockInterviewService.NotFound::new);
    }

    /** Answers the interviewer and waits for the reply (seconds). */
    @PostMapping("/{id}/answers")
    public Session answer(@AuthenticationPrincipal Jwt jwt, @PathVariable long id, @RequestBody AnswerBody body) {
        return interviews.answer(uid(jwt), id, body.turns(), body.text());
    }

    @PostMapping("/{id}/finish")
    public Session finish(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return interviews.finish(uid(jwt), id).orElseThrow(MockInterviewService.NotFound::new);
    }

    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        interviews.delete(uid(jwt), id);
        return ResponseEntity.noContent().build();
    }

    /** The report, or how far it is. */
    @GetMapping("/{id}/evaluation")
    public Evaluation evaluation(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return evaluations.get(uid(jwt), id);
    }

    /** Has a finished interview scored, in the background; ask for the result above. */
    @PostMapping("/{id}/evaluation")
    public ResponseEntity<Evaluation> evaluate(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        return ResponseEntity.accepted().body(evaluations.start(uid(jwt), id));
    }

    private static ProblemDetail problem(HttpStatus status, RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(status, e.getMessage());
    }

    @ExceptionHandler(MockInterviewService.NotFound.class)
    ProblemDetail notFound(RuntimeException e) {
        return problem(HttpStatus.NOT_FOUND, e);
    }

    @ExceptionHandler(MockInterviewService.Conflict.class)
    ProblemDetail conflict(RuntimeException e) {
        return problem(HttpStatus.CONFLICT, e);
    }

    @ExceptionHandler(MockInterviewService.ConsentMissing.class)
    ProblemDetail consentMissing(RuntimeException e) {
        return problem(HttpStatus.FORBIDDEN, e);
    }

    @ExceptionHandler(MockInterviewService.LimitReached.class)
    ProblemDetail limitReached(RuntimeException e) {
        return problem(HttpStatus.TOO_MANY_REQUESTS, e);
    }

    @ExceptionHandler(InterviewClient.Unavailable.class)
    ProblemDetail unavailable(RuntimeException e) {
        return problem(HttpStatus.SERVICE_UNAVAILABLE, e);
    }

    @ExceptionHandler(InterviewClient.Rejected.class)
    ProblemDetail rejected(RuntimeException e) {
        return problem(HttpStatus.BAD_GATEWAY, e);
    }

    @ExceptionHandler(IllegalArgumentException.class)
    ProblemDetail invalid(RuntimeException e) {
        return problem(HttpStatus.BAD_REQUEST, e);
    }
}

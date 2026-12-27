package com.skillradar.core.tracking;

import java.net.URI;
import java.time.Instant;
import java.util.List;

import jakarta.validation.Valid;
import jakarta.validation.constraints.Size;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.tracking.ApplicationService.Application;
import com.skillradar.core.tracking.ApplicationService.Event;

/** The application board: /api/v1/applications. */
@RestController
@RequestMapping("/api/v1/applications")
public class ApplicationController {

    /** Either jobId (a tracked posting) or company + title (a manual entry). */
    public record CreateRequest(
            Long jobId,
            @Size(max = 200) String company,
            @Size(max = 300) String title,
            @Size(max = 2000) String url,
            String status,
            @Size(max = 10000) String notes) {}

    public record UpdateRequest(
            String status, @Size(max = 10000) String notes, Instant appliedAt, Instant oaDeadline,
            Instant interviewAt, List<String> clear) {}

    public record Detail(Application application, String jdSnapshot, List<Event> events) {}

    private final ApplicationService apps;

    public ApplicationController(ApplicationService apps) {
        this.apps = apps;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @GetMapping
    public List<Application> list(@AuthenticationPrincipal Jwt jwt) {
        return apps.list(uid(jwt));
    }

    @GetMapping("/{id}")
    public Detail get(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        long user = uid(jwt);
        return new Detail(apps.get(user, id), apps.snapshot(user, id).orElse(null), apps.events(user, id));
    }

    @PostMapping
    public ResponseEntity<Application> create(@AuthenticationPrincipal Jwt jwt, @Valid @RequestBody CreateRequest r) {
        long user = uid(jwt);
        Application a;
        if (r.jobId() != null) {
            a = apps.createFromJob(user, r.jobId(), r.status(), r.notes());
        } else if (r.company() != null && !r.company().isBlank() && r.title() != null && !r.title().isBlank()) {
            if (r.url() != null && !r.url().isBlank() && !r.url().strip().matches("(?i)https?://\\S+")) {
                throw new IllegalArgumentException("url must be an http(s) link");
            }
            a = apps.createManual(user, r.company(), r.title(), r.url(), r.status(), r.notes());
        } else {
            throw new IllegalArgumentException("give jobId, or company and title");
        }
        return ResponseEntity.created(URI.create("/api/v1/applications/" + a.id())).body(a);
    }

    @PatchMapping("/{id}")
    public Application update(
            @AuthenticationPrincipal Jwt jwt, @PathVariable long id, @Valid @RequestBody UpdateRequest r) {
        return apps.update(uid(jwt), id, new ApplicationService.Changes(
                r.status(), r.notes(), r.appliedAt(), r.oaDeadline(), r.interviewAt(), r.clear()));
    }

    @DeleteMapping("/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void delete(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        apps.delete(uid(jwt), id);
    }

    @ExceptionHandler(ApplicationService.NotFound.class)
    ProblemDetail notFound(ApplicationService.NotFound e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }

    @ExceptionHandler(ApplicationService.AlreadyTracked.class)
    ProblemDetail duplicate(ApplicationService.AlreadyTracked e) {
        ProblemDetail p = ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, e.getMessage());
        p.setProperty("existingId", e.existingId);
        return p;
    }

    @ExceptionHandler({ApplicationService.InvalidStatus.class, IllegalArgumentException.class})
    ProblemDetail invalid(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, e.getMessage());
    }
}

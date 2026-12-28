package com.skillradar.core.practice;

import java.time.Clock;
import java.time.LocalDate;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.practice.StudyPlanService.PlanView;
import com.skillradar.core.practice.StudyPlanService.Settings;

import jakarta.validation.Valid;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;

/** The caller's study plan and its settings, and "done" marks for external problems. Dates are UTC. */
@RestController
@Validated
@RequestMapping("/api/v1/me")
public class StudyPlanController {

    public record SettingsBody(@Min(15) @Max(600) int dailyMinutes) {}

    private final StudyPlanService plans;
    private final Clock clock;

    @Autowired
    public StudyPlanController(StudyPlanService plans) {
        this(plans, Clock.systemUTC());
    }

    StudyPlanController(StudyPlanService plans, Clock clock) {
        this.plans = plans;
        this.clock = clock;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    /**
     * Day-by-day plan up to the day before the last OA deadline on the board
     * (at most 28 days), or for {@code days} days when there is none.
     */
    @GetMapping("/study-plan")
    public PlanView plan(@AuthenticationPrincipal Jwt jwt, @RequestParam(defaultValue = "7") int days) {
        return plans.plan(uid(jwt), LocalDate.now(clock), days);
    }

    @GetMapping("/study-settings")
    public Settings settings(@AuthenticationPrincipal Jwt jwt) {
        return plans.settings(uid(jwt));
    }

    @PutMapping("/study-settings")
    public Settings saveSettings(@AuthenticationPrincipal Jwt jwt, @Valid @RequestBody SettingsBody body) {
        return plans.saveSettings(uid(jwt), new Settings(body.dailyMinutes()));
    }

    /** Marks an external problem done (it can't be judged here). */
    @PutMapping("/problems/{slug}/done")
    public ResponseEntity<Void> markDone(@AuthenticationPrincipal Jwt jwt, @PathVariable String slug) {
        return done(jwt, slug, true);
    }

    @DeleteMapping("/problems/{slug}/done")
    public ResponseEntity<Void> unmarkDone(@AuthenticationPrincipal Jwt jwt, @PathVariable String slug) {
        return done(jwt, slug, false);
    }

    private ResponseEntity<Void> done(Jwt jwt, String slug, boolean done) {
        Boolean external = plans.markDone(uid(jwt), slug, done)
                .orElseThrow(() -> new SubmissionService.NotFound("problem not found"));
        if (!external) {
            throw new IllegalArgumentException("problems judged here are solved by submitting");
        }
        return ResponseEntity.noContent().build();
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

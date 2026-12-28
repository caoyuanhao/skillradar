package com.skillradar.core.practice;

import java.time.DateTimeException;
import java.time.YearMonth;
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
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.practice.OaProfileService.CompanySummary;
import com.skillradar.core.practice.OaProfileService.NewReport;
import com.skillradar.core.practice.OaProfileService.Profile;
import com.skillradar.core.practice.OaProfileService.Report;
import com.skillradar.core.practice.OaProfileService.ReportQuestion;

/** Company OA profiles (/api/v1/oa) and the caller's own OA reports (/api/v1/me/oa-reports). */
@RestController
@RequestMapping("/api/v1")
public class OaProfileController {

    /** takenOn: YYYY-MM. */
    public record ReportBody(
            String company, String takenOn, String platform, Integer minutes, List<ReportQuestion> questions) {}

    private final OaProfileService profiles;

    public OaProfileController(OaProfileService profiles) {
        this.profiles = profiles;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @GetMapping("/oa/companies")
    public List<CompanySummary> companies(
            @RequestParam(defaultValue = "") String q, @RequestParam(defaultValue = "50") int limit) {
        return profiles.companies(q, limit);
    }

    /** A company nobody has reported still gets a profile: the mix over all OAs, with known = false. */
    @GetMapping("/oa/profile")
    public Profile profile(@RequestParam String company) {
        if (company.isBlank() || company.length() > OaProfileService.MAX_COMPANY) {
            throw new IllegalArgumentException("give a company name");
        }
        return profiles.profile(company)
                .orElseThrow(() -> new SubmissionService.NotFound("no OA index is loaded"));
    }

    @GetMapping("/me/oa-reports")
    public List<Report> reports(@AuthenticationPrincipal Jwt jwt) {
        return profiles.reports(uid(jwt));
    }

    @PostMapping("/me/oa-reports")
    public ResponseEntity<Report> add(@AuthenticationPrincipal Jwt jwt, @RequestBody ReportBody b) {
        YearMonth month;
        try {
            month = b.takenOn() == null ? null : YearMonth.parse(b.takenOn());
        } catch (DateTimeException e) {
            throw new IllegalArgumentException("takenOn must look like 2026-12");
        }
        Report r = profiles.add(uid(jwt),
                new NewReport(b.company(), month, b.platform(), b.minutes(), b.questions()));
        return ResponseEntity.status(HttpStatus.CREATED).body(r);
    }

    @DeleteMapping("/me/oa-reports/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void delete(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        if (!profiles.delete(uid(jwt), id)) {
            throw new SubmissionService.NotFound("report not found");
        }
    }

    @ExceptionHandler(SubmissionService.NotFound.class)
    ProblemDetail notFound(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }

    @ExceptionHandler(OaProfileService.Conflict.class)
    ProblemDetail conflict(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, e.getMessage());
    }

    @ExceptionHandler(IllegalArgumentException.class)
    ProblemDetail invalid(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, e.getMessage());
    }
}

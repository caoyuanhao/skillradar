package com.skillradar.core.tracking;

import java.util.List;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** Version history and diffs of a tracked posting (signed-in users). */
@RestController
@RequestMapping("/api/v1/jobs/{jobId}")
public class JobDiffController {

    private final JobDiffService diffs;

    public JobDiffController(JobDiffService diffs) {
        this.diffs = diffs;
    }

    @GetMapping("/versions")
    public List<JobDiffService.Version> versions(@PathVariable long jobId) {
        return diffs.versions(jobId);
    }

    @GetMapping("/diff")
    public JobDiffService.Diff diff(
            @PathVariable long jobId,
            @RequestParam(required = false) Integer from,
            @RequestParam(required = false) Integer to) {
        return diffs.diff(jobId, from, to);
    }

    @ExceptionHandler(JobDiffService.NotFound.class)
    ProblemDetail notFound(JobDiffService.NotFound e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }
}

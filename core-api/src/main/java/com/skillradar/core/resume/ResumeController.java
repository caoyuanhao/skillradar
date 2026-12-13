package com.skillradar.core.resume;

import java.io.IOException;
import java.util.List;

import org.springframework.http.ContentDisposition;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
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
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RequestPart;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.multipart.MultipartFile;

import com.skillradar.core.resume.ResumeRepository.ResumeRow;
import com.skillradar.core.resume.UserSkillRepository.SkillRef;
import com.skillradar.core.resume.UserSkillRepository.UserSkill;

/** The signed-in user's résumés and skill profile. */
@RestController
@RequestMapping("/api/v1")
public class ResumeController {

    private static final org.slf4j.Logger log = org.slf4j.LoggerFactory.getLogger(ResumeController.class);

    public record ResumeView(long id, String filename, int sizeBytes, java.time.Instant createdAt) {
        static ResumeView of(ResumeRow r) {
            return new ResumeView(r.id(), r.filename(), r.sizeBytes(), r.createdAt());
        }
    }

    public record UploadView(ResumeView resume, List<ResumeService.DetectedView> detected) {}

    private final ResumeService resumes;
    private final ResumeRepository resumeRows;
    private final UserSkillRepository userSkills;

    public ResumeController(ResumeService resumes, ResumeRepository resumeRows, UserSkillRepository userSkills) {
        this.resumes = resumes;
        this.resumeRows = resumeRows;
        this.userSkills = userSkills;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @PostMapping(path = "/resumes", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    @ResponseStatus(HttpStatus.CREATED)
    public UploadView upload(@AuthenticationPrincipal Jwt jwt, @RequestPart("file") MultipartFile file)
            throws IOException {
        var result = resumes.upload(uid(jwt), file.getOriginalFilename(), file.getBytes());
        return new UploadView(ResumeView.of(result.resume()), result.detected());
    }

    @GetMapping("/resumes")
    public List<ResumeView> list(@AuthenticationPrincipal Jwt jwt) {
        return resumeRows.list(uid(jwt)).stream().map(ResumeView::of).toList();
    }

    @GetMapping("/resumes/{id}/file")
    public ResponseEntity<byte[]> file(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        ResumeRow row = resumeRows.find(uid(jwt), id).orElseThrow(ResumeService.NotFound::new);
        return ResponseEntity.ok()
                .contentType(MediaType.APPLICATION_PDF)
                .header(HttpHeaders.CONTENT_DISPOSITION,
                        ContentDisposition.attachment().filename(row.filename(), java.nio.charset.StandardCharsets.UTF_8)
                                .build().toString())
                .header(HttpHeaders.CACHE_CONTROL, "private, no-store")
                .body(resumes.download(uid(jwt), id));
    }

    @DeleteMapping("/resumes/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void delete(@AuthenticationPrincipal Jwt jwt, @PathVariable long id) {
        resumes.delete(uid(jwt), id);
    }

    @GetMapping("/me/skills")
    public List<UserSkill> mySkills(@AuthenticationPrincipal Jwt jwt) {
        return userSkills.list(uid(jwt));
    }

    @PutMapping("/me/skills/{skillId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void confirm(@AuthenticationPrincipal Jwt jwt, @PathVariable String skillId) {
        requireSkill(skillId);
        userSkills.confirm(uid(jwt), skillId);
    }

    @DeleteMapping("/me/skills/{skillId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void dismiss(@AuthenticationPrincipal Jwt jwt, @PathVariable String skillId) {
        requireSkill(skillId);
        userSkills.dismiss(uid(jwt), skillId);
    }

    @GetMapping("/skills")
    public List<SkillRef> search(@RequestParam("q") String q, @RequestParam(defaultValue = "12") int limit) {
        String query = q.strip();
        if (query.isEmpty() || query.length() > 60) {
            return List.of();
        }
        return userSkills.search(query, Math.clamp(limit, 1, 50));
    }

    private void requireSkill(String skillId) {
        if (userSkills.existing(List.of(skillId)).isEmpty()) {
            throw new UnknownSkill(skillId);
        }
    }

    static class UnknownSkill extends RuntimeException {
        UnknownSkill(String id) {
            super("unknown skill " + id);
        }
    }

    @ExceptionHandler(ResumeService.InvalidResume.class)
    ProblemDetail invalid(ResumeService.InvalidResume e) {
        ProblemDetail p = ProblemDetail.forStatusAndDetail(HttpStatus.UNPROCESSABLE_ENTITY, e.getMessage());
        p.setTitle("Résumé not accepted");
        return p;
    }

    @ExceptionHandler({ResumeService.NotFound.class, UnknownSkill.class})
    ProblemDetail notFound(RuntimeException e) {
        return ProblemDetail.forStatusAndDetail(HttpStatus.NOT_FOUND, e.getMessage());
    }

    @ExceptionHandler({SkillDetector.Unavailable.class, ObjectStore.Unavailable.class})
    ProblemDetail dependencyDown(RuntimeException e) {
        log.warn("{}: {}", e.getMessage(), e.getCause() == null ? "" : e.getCause().toString());
        ProblemDetail p = ProblemDetail.forStatusAndDetail(HttpStatus.SERVICE_UNAVAILABLE, e.getMessage());
        p.setTitle("Try again later");
        return p;
    }
}

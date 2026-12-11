package com.skillradar.core.resume;

import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.UUID;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

import com.skillradar.core.resume.ResumeRepository.ResumeRow;
import com.skillradar.core.resume.SkillDetector.Detected;
import com.skillradar.core.resume.UserSkillRepository.Outcome;

import tools.jackson.databind.json.JsonMapper;

/**
 * Résumé upload: validate → extract text → detect skills → store the PDF →
 * record the résumé and merge the skills into the user's profile. Nothing
 * leaves this deployment: detection runs on our own dictionary engine.
 */
@Service
public class ResumeService {

    private static final Logger log = LoggerFactory.getLogger(ResumeService.class);
    static final int MAX_BYTES = 5 * 1024 * 1024;
    private static final JsonMapper JSON = JsonMapper.builder().build();

    public record DetectedView(String id, String name, String category, List<String> terms, Outcome outcome) {}

    public record UploadResult(ResumeRow resume, List<DetectedView> detected) {}

    /** The upload cannot be used; the message is safe to show to the user. */
    public static class InvalidResume extends RuntimeException {
        public InvalidResume(String message) {
            super(message);
        }
    }

    public static class NotFound extends RuntimeException {
        public NotFound() {
            super("résumé not found");
        }
    }

    private final ObjectStore store;
    private final SkillDetector detector;
    private final ResumeRepository resumes;
    private final UserSkillRepository userSkills;
    private final TransactionTemplate tx;

    public ResumeService(
            ObjectStore store,
            SkillDetector detector,
            ResumeRepository resumes,
            UserSkillRepository userSkills,
            TransactionTemplate tx) {
        this.store = store;
        this.detector = detector;
        this.resumes = resumes;
        this.userSkills = userSkills;
        this.tx = tx;
    }

    public UploadResult upload(long userId, String filename, byte[] bytes) {
        if (bytes.length == 0) {
            throw new InvalidResume("the file is empty");
        }
        if (bytes.length > MAX_BYTES) {
            throw new InvalidResume("the file is larger than 5 MB");
        }
        String text;
        try {
            text = PdfText.extract(bytes);
        } catch (PdfText.Unusable e) {
            throw new InvalidResume(e.getMessage());
        }
        SkillDetector.Result found = detector.detect(text);
        Set<String> known = userSkills.existing(found.skills().stream().map(Detected::id).toList());
        List<Detected> skills = found.skills().stream().filter(d -> known.contains(d.id())).toList();

        String key = "resumes/" + userId + "/" + UUID.randomUUID() + ".pdf";
        store.put(key, bytes, "application/pdf");
        try {
            return tx.execute(status -> {
                ResumeRow row = resumes.insert(userId, key, cleanName(filename), bytes.length, sha256(bytes), text,
                        found.taxonomyVersion(), JSON.writeValueAsString(skills));
                List<DetectedView> views = new ArrayList<>();
                for (Detected d : skills) {
                    Outcome o = userSkills.applyDetected(userId, d.id(), row.id(), d.terms());
                    views.add(new DetectedView(d.id(), d.name(), d.category(), d.terms(), o));
                }
                return new UploadResult(row, views);
            });
        } catch (RuntimeException e) {
            deleteQuietly(key); // no orphan PDF when the database write fails
            throw e;
        }
    }

    public void delete(long userId, long resumeId) {
        ResumeRow row = resumes.find(userId, resumeId).orElseThrow(NotFound::new);
        resumes.delete(userId, resumeId); // skills stay; their resume_id becomes null
        deleteQuietly(row.objectKey());
    }

    public byte[] download(long userId, long resumeId) {
        return store.get(resumes.find(userId, resumeId).orElseThrow(NotFound::new).objectKey());
    }

    private void deleteQuietly(String key) {
        try {
            store.delete(key);
        } catch (RuntimeException e) {
            log.warn("could not delete object {}: {}", key, e.toString());
        }
    }

    static String cleanName(String filename) {
        if (filename == null || filename.isBlank()) {
            return "resume.pdf";
        }
        String base = filename.replace('\\', '/');
        base = base.substring(base.lastIndexOf('/') + 1).replaceAll("[\\p{Cntrl}]", "").strip();
        return base.isEmpty() ? "resume.pdf" : base.length() > 120 ? base.substring(0, 120) : base;
    }

    private static byte[] sha256(byte[] bytes) {
        try {
            return MessageDigest.getInstance("SHA-256").digest(bytes);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}

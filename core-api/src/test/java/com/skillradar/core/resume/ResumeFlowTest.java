package com.skillradar.core.resume;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.multipart;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.put;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.util.List;

import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.pdmodel.PDPage;
import org.apache.pdfbox.pdmodel.PDPageContentStream;
import org.apache.pdfbox.pdmodel.font.PDType1Font;
import org.apache.pdfbox.pdmodel.font.Standard14Fonts;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.mock.web.MockMultipartFile;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MvcResult;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;
import com.skillradar.core.resume.SkillDetector.Detected;

/** Résumé upload and skill profile, end to end (detection itself is mocked). */
class ResumeFlowTest extends IntegrationTest {

    @MockitoBean
    SkillDetector detector;

    @Autowired
    JdbcClient jdbc;

    @Autowired
    ObjectStore store;

    String token;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
        detect(List.of("python", "kubernetes", "cobol")); // cobol is not in the taxonomy
    }

    private void detect(List<String> ids) {
        List<Detected> found = ids.stream()
                .map(id -> new Detected(id, id, "language", 2, List.of(id + "-term")))
                .toList();
        given(detector.detect(anyString())).willReturn(new SkillDetector.Result("tax-v1", found));
    }

    static byte[] pdf(String... lines) throws IOException {
        try (PDDocument doc = new PDDocument(); var out = new ByteArrayOutputStream()) {
            PDPage page = new PDPage();
            doc.addPage(page);
            if (lines.length > 0) {
                try (var cs = new PDPageContentStream(doc, page)) {
                    cs.beginText();
                    cs.setFont(new PDType1Font(Standard14Fonts.FontName.HELVETICA), 10);
                    cs.setLeading(14);
                    cs.newLineAtOffset(50, 740);
                    for (String l : lines) {
                        cs.showText(l);
                        cs.newLine();
                    }
                    cs.endText();
                }
            }
            doc.save(out);
            return out.toByteArray();
        }
    }

    static byte[] resumePdf() throws IOException {
        return pdf(
                "Jane Doe - Software Engineer",
                "Experience: built data services in Python and deployed them on Kubernetes clusters.",
                "Projects: a job-market analytics platform with streaming ingestion and dashboards.",
                "Education: MEng, Northeastern University. Coursework in distributed systems and databases.");
    }

    private MvcResult upload(String auth, byte[] bytes, String name) throws Exception {
        return mvc.perform(multipart("/api/v1/resumes")
                        .file(new MockMultipartFile("file", name, "application/pdf", bytes))
                        .header("Authorization", "Bearer " + auth))
                .andReturn();
    }

    private String body(MvcResult r) throws Exception {
        return r.getResponse().getContentAsString();
    }

    @Test
    void uploadDetectsKnownSkillsAndStoresThePdf() throws Exception {
        byte[] bytes = resumePdf();
        MvcResult r = upload(token, bytes, "C:\\Users\\jane\\My Resume.pdf");
        assertThat(r.getResponse().getStatus()).isEqualTo(201);
        List<String> ids = JsonPath.read(body(r), "$.detected[*].id");
        assertThat(ids).containsExactlyInAnyOrder("python", "kubernetes");
        List<String> outcomes = JsonPath.read(body(r), "$.detected[*].outcome");
        assertThat(outcomes).containsOnly("ADDED");
        assertThat((String) JsonPath.read(body(r), "$.resume.filename")).isEqualTo("My Resume.pdf");
        int id = JsonPath.read(body(r), "$.resume.id");

        mvc.perform(get("/api/v1/me/skills").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.length()").value(2))
                .andExpect(jsonPath("$[?(@.skillId=='python')].source").value("resume"))
                .andExpect(jsonPath("$[?(@.skillId=='python')].evidence[0]").value("python-term"));

        MvcResult file = mvc.perform(get("/api/v1/resumes/" + id + "/file").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk())
                .andReturn();
        assertThat(file.getResponse().getContentAsByteArray()).isEqualTo(bytes);
    }

    @Test
    void userDecisionsSurviveANewResume() throws Exception {
        upload(token, resumePdf(), "v1.pdf");
        mvc.perform(delete("/api/v1/me/skills/python").header("Authorization", "Bearer " + token))
                .andExpect(status().isNoContent());
        mvc.perform(put("/api/v1/me/skills/rust").header("Authorization", "Bearer " + token))
                .andExpect(status().isNoContent());

        detect(List.of("python", "kubernetes", "rust"));
        MvcResult r = upload(token, resumePdf(), "v2.pdf");
        assertThat((List<String>) JsonPath.read(body(r), "$.detected[?(@.id=='python')].outcome"))
                .containsExactly("KEPT_DISMISSED");
        assertThat((List<String>) JsonPath.read(body(r), "$.detected[?(@.id=='rust')].outcome"))
                .containsExactly("KEPT_MANUAL");
        assertThat((List<String>) JsonPath.read(body(r), "$.detected[?(@.id=='kubernetes')].outcome"))
                .containsExactly("UPDATED");

        mvc.perform(get("/api/v1/me/skills").header("Authorization", "Bearer " + token))
                .andExpect(jsonPath("$[?(@.skillId=='python')].state").value("dismissed"))
                .andExpect(jsonPath("$[?(@.skillId=='rust')].source").value("manual"));
    }

    @Test
    void rejectsFilesThatAreNotUsableResumes() throws Exception {
        assertThat(upload(token, "hello".getBytes(), "a.pdf").getResponse().getStatus()).isEqualTo(422);
        MvcResult scanned = upload(token, pdf(), "scan.pdf"); // a page without a text layer
        assertThat(scanned.getResponse().getStatus()).isEqualTo(422);
        assertThat(body(scanned)).contains("scanned image");
        mvc.perform(put("/api/v1/me/skills/no-such-skill").header("Authorization", "Bearer " + token))
                .andExpect(status().isNotFound());
        assertThat(jdbc.sql("SELECT count(*) FROM core.resumes r JOIN core.users u ON u.id = r.user_id"
                        + " WHERE u.id = (SELECT max(id) FROM core.users)")
                .query(Integer.class).single()).isZero();
    }

    @Test
    void resumesArePrivateToTheirOwner() throws Exception {
        int id = JsonPath.read(body(upload(token, resumePdf(), "mine.pdf")), "$.resume.id");
        String other = signUp();
        mvc.perform(get("/api/v1/resumes/" + id + "/file").header("Authorization", "Bearer " + other))
                .andExpect(status().isNotFound());
        mvc.perform(delete("/api/v1/resumes/" + id).header("Authorization", "Bearer " + other))
                .andExpect(status().isNotFound());
        mvc.perform(get("/api/v1/resumes").header("Authorization", "Bearer " + other))
                .andExpect(jsonPath("$.length()").value(0));
        mvc.perform(get("/api/v1/resumes")).andExpect(status().isUnauthorized());
    }

    @Test
    void deletingAResumeKeepsTheSkillsAndRemovesTheFile() throws Exception {
        int id = JsonPath.read(body(upload(token, resumePdf(), "cv.pdf")), "$.resume.id");
        mvc.perform(delete("/api/v1/resumes/" + id).header("Authorization", "Bearer " + token))
                .andExpect(status().isNoContent());
        mvc.perform(get("/api/v1/resumes/" + id + "/file").header("Authorization", "Bearer " + token))
                .andExpect(status().isNotFound());
        mvc.perform(get("/api/v1/me/skills").header("Authorization", "Bearer " + token))
                .andExpect(jsonPath("$.length()").value(2))
                .andExpect(jsonPath("$[0].resumeId").doesNotExist());
    }

    @Test
    void detectorOutageLeavesNothingBehind() throws Exception {
        given(detector.detect(anyString())).willThrow(new SkillDetector.Unavailable(null));
        int before = jdbc.sql("SELECT count(*) FROM core.resumes").query(Integer.class).single();
        assertThat(upload(token, resumePdf(), "cv.pdf").getResponse().getStatus()).isEqualTo(503);
        assertThat(jdbc.sql("SELECT count(*) FROM core.resumes").query(Integer.class).single()).isEqualTo(before);
    }

    @Test
    void exportAndDeleteAccountRemoveEverything() throws Exception {
        int id = JsonPath.read(body(upload(token, resumePdf(), "cv.pdf")), "$.resume.id");
        String key = jdbc.sql("SELECT object_key FROM core.resumes WHERE id = ?").param(id).query(String.class).single();

        MvcResult export = mvc.perform(get("/api/v1/me/export").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk()).andReturn();
        assertThat(body(export)).contains("\"skills\"").contains("python").contains("Experience: built data services");

        mvc.perform(delete("/api/v1/me").header("Authorization", "Bearer " + token)
                        .contentType("application/json").content("{\"password\":\"wrong password!!\"}"))
                .andExpect(status().isUnauthorized());
        mvc.perform(delete("/api/v1/me").header("Authorization", "Bearer " + token)
                        .contentType("application/json").content("{\"password\":\"correct horse battery\"}"))
                .andExpect(status().isNoContent());

        assertThat(jdbc.sql("SELECT count(*) FROM core.resumes WHERE id = ?").param(id).query(Integer.class).single())
                .isZero();
        org.assertj.core.api.Assertions.assertThatThrownBy(() -> store.get(key))
                .isInstanceOf(ObjectStore.Unavailable.class); // the PDF is gone from storage too
        mvc.perform(get("/api/v1/me").header("Authorization", "Bearer " + token)).andExpect(status().isUnauthorized());
    }

    @Test
    void skillSearch() throws Exception {
        mvc.perform(get("/api/v1/skills").param("q", "pyth").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value("python"))
                .andExpect(jsonPath("$[0].categoryName").value("Programming languages"));
    }
}

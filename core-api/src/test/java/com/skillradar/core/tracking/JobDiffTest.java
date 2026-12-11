package com.skillradar.core.tracking;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.util.List;
import java.util.concurrent.ThreadLocalRandom;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.simple.JdbcClient;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** JD version diff: text hunks and skill changes. */
class JobDiffTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    private long jobWithTwoVersions() {
        long id = ThreadLocalRandom.current().nextLong(1_000, 1_000_000_000);
        jdbc.sql("INSERT INTO ingestion.jobs (id, company_id, title, current_version) VALUES (?, 3, 'Platform Engineer', 2)")
                .param(id).update();
        String common = String.join("\n", "About the team", "We build infrastructure.", "Line 3", "Line 4", "Line 5",
                "Line 6", "Line 7", "Line 8");
        jdbc.sql("INSERT INTO ingestion.job_versions (id, job_id, version_no, title, description_text) VALUES (?, ?, 1, 'Platform Engineer', ?)")
                .params(id * 10, id, common + "\nRequirements\nPython and Go\nNice to have: Kubernetes")
                .update();
        jdbc.sql("INSERT INTO ingestion.job_versions (id, job_id, version_no, title, description_text) VALUES (?, ?, 2, 'Platform Engineer', ?)")
                .params(id * 10 + 1, id, common + "\nRequirements\nPython and Rust\nKubernetes required\nExperience with Kafka")
                .update();
        for (String[] s : new String[][] {{"python", "required"}, {"go", "required"}, {"kubernetes", "preferred"}}) {
            jdbc.sql("INSERT INTO skills.job_skills VALUES (?, ?, ?)").params(id * 10, s[0], s[1]).update();
        }
        for (String[] s : new String[][] {{"python", "required"}, {"rust", "required"}, {"kubernetes", "required"}}) {
            jdbc.sql("INSERT INTO skills.job_skills VALUES (?, ?, ?)").params(id * 10 + 1, s[0], s[1]).update();
        }
        return id;
    }

    @Test
    void diffShowsTextAndSkillChanges() throws Exception {
        String token = signUp();
        long job = jobWithTwoVersions();
        String body = mvc.perform(get("/api/v1/jobs/" + job + "/diff").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.from.versionNo").value(1))
                .andExpect(jsonPath("$.to.versionNo").value(2))
                .andReturn().getResponse().getContentAsString();

        // 9 unchanged lines (8 + "Requirements") collapse to 2 + 2 with 5 skipped
        assertThat((String) JsonPath.read(body, "$.hunks[0].type")).isEqualTo("equal");
        assertThat((Integer) JsonPath.read(body, "$.hunks[0].skipped")).isEqualTo(5);
        List<String> newLines = JsonPath.read(body, "$.hunks[?(@.type!='equal')].newLines[*]");
        assertThat(newLines).contains("Python and Rust", "Experience with Kafka");

        assertThat((List<String>) JsonPath.read(body, "$.addedSkills[*].id")).containsExactly("rust");
        assertThat((List<String>) JsonPath.read(body, "$.removedSkills[*].id")).containsExactly("go");
        assertThat((List<String>) JsonPath.read(body, "$.changedLevel[*].id")).containsExactly("kubernetes");
        assertThat((String) JsonPath.read(body, "$.changedLevel[0].from")).isEqualTo("preferred");
    }

    @Test
    void versionsAndErrors() throws Exception {
        String token = signUp();
        long job = jobWithTwoVersions();
        mvc.perform(get("/api/v1/jobs/" + job + "/versions").header("Authorization", "Bearer " + token))
                .andExpect(jsonPath("$.length()").value(2));
        mvc.perform(get("/api/v1/jobs/" + job + "/diff").param("from", "9").header("Authorization", "Bearer " + token))
                .andExpect(status().isNotFound());
        mvc.perform(get("/api/v1/jobs/424242424242/versions").header("Authorization", "Bearer " + token))
                .andExpect(status().isNotFound());
        // a posting with a single version diffs against itself: no changes
        mvc.perform(get("/api/v1/jobs/10/diff").header("Authorization", "Bearer " + token))
                .andExpect(jsonPath("$.addedSkills.length()").value(0));
    }
}

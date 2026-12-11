package com.skillradar.core.profile;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.put;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.util.List;
import java.util.Map;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.http.MediaType;
import org.springframework.test.context.bean.override.mockito.MockitoBean;

import com.skillradar.core.IntegrationTest;
import com.skillradar.core.trends.AnalyticsHttp;

/** Target role preferences and learning priorities (analytics mocked). */
class ProfileFlowTest extends IntegrationTest {

    static final String ANSWER = """
            {"week": "2026-11-30", "family": "software", "level": "new_grad", "growth_weeks": 4, "known": 1,
             "items": [{"id": "kubernetes", "name": "Kubernetes", "category": "container", "score": 0.0862,
                        "demand": {"value": 0.101, "share": 0.13, "roles": 120, "required_share": 0.56},
                        "growth": {"factor": 0.98, "relative_change": -0.02},
                        "adjacency": {"factor": 0.87, "p": 0.74, "via": "Python"}}]}""";

    @MockitoBean
    AnalyticsHttp analytics;

    String token;

    @BeforeEach
    void user() throws Exception {
        token = signUp();
    }

    @Test
    void preferencesDefaultAndUpdate() throws Exception {
        mvc.perform(get("/api/v1/me/preferences").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.family").value("TECH"))
                .andExpect(jsonPath("$.level").value("ALL"));
        mvc.perform(put("/api/v1/me/preferences").header("Authorization", "Bearer " + token)
                        .contentType(MediaType.APPLICATION_JSON).content("{\"family\":\"ML_AI\",\"level\":\"INTERN\"}"))
                .andExpect(status().isOk());
        mvc.perform(get("/api/v1/me/preferences").header("Authorization", "Bearer " + token))
                .andExpect(jsonPath("$.family").value("ML_AI"))
                .andExpect(jsonPath("$.level").value("INTERN"));
        mvc.perform(put("/api/v1/me/preferences").header("Authorization", "Bearer " + token)
                        .contentType(MediaType.APPLICATION_JSON).content("{\"family\":\"ASTRONAUT\",\"level\":\"ALL\"}"))
                .andExpect(status().isBadRequest());
    }

    @Test
    @SuppressWarnings("unchecked")
    void prioritiesUseConfirmedSkillsAndSavedRole() throws Exception {
        mvc.perform(put("/api/v1/me/skills/python").header("Authorization", "Bearer " + token));
        mvc.perform(put("/api/v1/me/skills/go").header("Authorization", "Bearer " + token));
        mvc.perform(delete("/api/v1/me/skills/go").header("Authorization", "Bearer " + token));
        mvc.perform(put("/api/v1/me/preferences").header("Authorization", "Bearer " + token)
                .contentType(MediaType.APPLICATION_JSON).content("{\"family\":\"SOFTWARE\",\"level\":\"NEW_GRAD\"}"));
        given(analytics.post(eq("/v1/trends/priorities"), any())).willReturn(ANSWER);

        mvc.perform(get("/api/v1/me/priorities").header("Authorization", "Bearer " + token))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.growthWeeks").value(4))
                .andExpect(jsonPath("$.items[0].id").value("kubernetes"))
                .andExpect(jsonPath("$.items[0].demand.requiredShare").value(0.56))
                .andExpect(jsonPath("$.items[0].adjacency.via").value("Python"));

        ArgumentCaptor<Object> body = ArgumentCaptor.forClass(Object.class);
        verify(analytics).post(eq("/v1/trends/priorities"), body.capture());
        Map<String, Object> sent = (Map<String, Object>) body.getValue();
        assertThat((List<String>) sent.get("known")).containsExactly("python"); // dismissed go is not known
        assertThat(sent).containsEntry("family", "software").containsEntry("level", "new_grad");
    }

    @Test
    void queryParametersOverrideTheSavedRole() throws Exception {
        given(analytics.post(eq("/v1/trends/priorities"), any())).willReturn(ANSWER);
        mvc.perform(get("/api/v1/me/priorities").param("family", "DATA").param("limit", "500")
                        .header("Authorization", "Bearer " + token))
                .andExpect(status().isOk());
        ArgumentCaptor<Object> body = ArgumentCaptor.forClass(Object.class);
        verify(analytics).post(eq("/v1/trends/priorities"), body.capture());
        assertThat((Map<String, Object>) body.getValue()).containsEntry("family", "data").containsEntry("limit", 100);
    }

    @Test
    void analyticsOutageIs503() throws Exception {
        given(analytics.post(eq("/v1/trends/priorities"), any()))
                .willThrow(new AnalyticsHttp.Unavailable("down", null));
        mvc.perform(get("/api/v1/me/priorities").header("Authorization", "Bearer " + token))
                .andExpect(status().isServiceUnavailable());
        mvc.perform(get("/api/v1/me/priorities")).andExpect(status().isUnauthorized());
    }
}

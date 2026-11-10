package com.skillradar.core.system;

import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;

import org.junit.jupiter.api.Test;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class PingControllerTest {

    private final Clock fixed = Clock.fixed(Instant.parse("2026-11-09T12:00:00Z"), ZoneOffset.UTC);
    private final MockMvc mvc = MockMvcBuilders.standaloneSetup(new PingController("test", fixed)).build();

    @Test
    void pingReturnsServiceVersionAndTime() throws Exception {
        mvc.perform(get("/api/v1/ping"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.service").value("core-api"))
                .andExpect(jsonPath("$.version").value("test"))
                .andExpect(jsonPath("$.time").value("2026-11-09T12:00:00Z"));
    }
}

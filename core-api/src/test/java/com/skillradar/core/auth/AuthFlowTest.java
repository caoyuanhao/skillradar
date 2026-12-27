package com.skillradar.core.auth;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import jakarta.servlet.http.Cookie;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.IntegrationTest;

/** End-to-end auth flows against real Postgres (Flyway) and Redis containers. */
class AuthFlowTest extends IntegrationTest {

    @Autowired
    JdbcClient jdbc;

    /** Moves the token's first use out of the reuse grace window. */
    private void ageUse(String token) {
        jdbc.sql("UPDATE core.refresh_tokens SET used_at = now() - interval '1 minute' WHERE token_hash = ?")
                .param(TokenService.hash(token))
                .update();
    }

    private static String email() {
        return randomEmail();
    }

    private static String json(String email, String password) {
        return "{\"email\":\"" + email + "\",\"password\":\"" + password + "\",\"displayName\":\"Test\"}";
    }

    private static String refreshCookie(MvcResult r) {
        String set = r.getResponse().getHeader("Set-Cookie");
        assertThat(set).contains(AuthController.REFRESH_COOKIE + "=").contains("HttpOnly").contains("SameSite=Strict")
                .contains("Path=/api/v1/auth");
        return set.substring(set.indexOf('=') + 1, set.indexOf(';'));
    }

    private static String access(MvcResult r) throws Exception {
        return JsonPath.read(r.getResponse().getContentAsString(), "$.accessToken");
    }

    @Test
    void registerThenMe() throws Exception {
        String email = email();
        MvcResult r = register(email.toUpperCase(), "correct horse battery");
        assertThat(r.getResponse().getStatus()).isEqualTo(201);
        assertThat(r.getResponse().getHeader("Cache-Control")).isEqualTo("no-store");
        refreshCookie(r);

        mvc.perform(get("/api/v1/me").header("Authorization", "Bearer " + access(r)))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.email").value(email)) // stored lower-case
                .andExpect(jsonPath("$.displayName").value("Test"));
    }

    @Test
    void duplicateEmailIsConflict() throws Exception {
        String email = email();
        register(email, "correct horse battery");
        assertThat(register(email.toUpperCase(), "another long password").getResponse().getStatus()).isEqualTo(409);
    }

    @Test
    void shortOrTooLongPasswordIsRejected() throws Exception {
        assertThat(register(email(), "short").getResponse().getStatus()).isEqualTo(400);
        // 72 characters but more than 72 bytes in UTF-8
        assertThat(register(email(), "密".repeat(30)).getResponse().getStatus()).isEqualTo(400);
    }

    @Test
    void protectedEndpointsNeedAValidToken() throws Exception {
        mvc.perform(get("/api/v1/me")).andExpect(status().isUnauthorized());
        String token = access(register(email(), "correct horse battery"));
        String tampered = token.substring(0, token.length() - 2) + (token.endsWith("A") ? "BB" : "AA");
        mvc.perform(get("/api/v1/me").header("Authorization", "Bearer " + tampered)).andExpect(status().isUnauthorized());
        mvc.perform(get("/api/v1/ping")).andExpect(status().isOk());
    }

    @Test
    void loginChecksPassword() throws Exception {
        String email = email();
        register(email, "correct horse battery");
        mvc.perform(post("/api/v1/auth/login").contentType(MediaType.APPLICATION_JSON).content(json(email, "wrong password!!")))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.detail").value("invalid email or password"));
        mvc.perform(post("/api/v1/auth/login").contentType(MediaType.APPLICATION_JSON).content(json("nobody@example.com", "whatever12345")))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.detail").value("invalid email or password"));
        mvc.perform(post("/api/v1/auth/login").contentType(MediaType.APPLICATION_JSON).content(json(email, "correct horse battery")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.tokenType").value("Bearer"));
    }

    @Test
    void refreshRotatesAndReuseRevokesTheFamily() throws Exception {
        String first = refreshCookie(register(email(), "correct horse battery"));

        MvcResult r2 = mvc.perform(post("/api/v1/auth/refresh").cookie(new Cookie(AuthController.REFRESH_COOKIE, first)))
                .andExpect(status().isOk()).andReturn();
        String second = refreshCookie(r2);
        assertThat(second).isNotEqualTo(first);

        // replaying the used token after the grace window: theft, the whole family dies
        ageUse(first);
        mvc.perform(post("/api/v1/auth/refresh").cookie(new Cookie(AuthController.REFRESH_COOKIE, first)))
                .andExpect(status().isUnauthorized())
                .andExpect(header().string("Set-Cookie", org.hamcrest.Matchers.containsString("Max-Age=0")));
        mvc.perform(post("/api/v1/auth/refresh").cookie(new Cookie(AuthController.REFRESH_COOKIE, second)))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void tabsRefreshingTogetherBothKeepTheSession() throws Exception {
        String shared = refreshCookie(register(email(), "correct horse battery"));
        String tabA = refreshCookie(mvc.perform(post("/api/v1/auth/refresh")
                        .cookie(new Cookie(AuthController.REFRESH_COOKIE, shared)))
                .andExpect(status().isOk()).andReturn());
        // tab B sent the same cookie a moment later: still inside the grace window
        String tabB = refreshCookie(mvc.perform(post("/api/v1/auth/refresh")
                        .cookie(new Cookie(AuthController.REFRESH_COOKIE, shared)))
                .andExpect(status().isOk()).andReturn());
        assertThat(tabB).isNotEqualTo(tabA);
        mvc.perform(post("/api/v1/auth/refresh").cookie(new Cookie(AuthController.REFRESH_COOKIE, tabB)))
                .andExpect(status().isOk());
        mvc.perform(post("/api/v1/auth/refresh").cookie(new Cookie(AuthController.REFRESH_COOKIE, tabA)))
                .andExpect(status().isOk());
    }

    @Test
    void logoutEndsTheSession() throws Exception {
        String cookie = refreshCookie(register(email(), "correct horse battery"));
        mvc.perform(post("/api/v1/auth/logout").cookie(new Cookie(AuthController.REFRESH_COOKIE, cookie)))
                .andExpect(status().isNoContent());
        mvc.perform(post("/api/v1/auth/refresh").cookie(new Cookie(AuthController.REFRESH_COOKIE, cookie)))
                .andExpect(status().isUnauthorized());
        mvc.perform(post("/api/v1/auth/refresh")).andExpect(status().isUnauthorized());
    }

    @Test
    void failedSignInsAreRateLimited() throws Exception {
        String email = email();
        register(email, "correct horse battery");
        for (int i = 0; i < 3; i++) {
            mvc.perform(post("/api/v1/auth/login").contentType(MediaType.APPLICATION_JSON).content(json(email, "wrong password!!")))
                    .andExpect(status().isUnauthorized());
        }
        // even the right password is refused until the window passes
        mvc.perform(post("/api/v1/auth/login").contentType(MediaType.APPLICATION_JSON).content(json(email, "correct horse battery")))
                .andExpect(status().isTooManyRequests())
                .andExpect(header().string("Retry-After", "900"));
    }

    private static org.springframework.test.web.servlet.request.RequestPostProcessor from(String address) {
        return r -> {
            r.setRemoteAddr(address);
            return r;
        };
    }

    @Test
    void guessingFromOneAddressDoesNotLockTheOwnerOut() throws Exception {
        String email = email();
        register(email, "correct horse battery");
        for (int i = 0; i < 3; i++) {
            mvc.perform(post("/api/v1/auth/login").with(from("203.0.113.7")).contentType(MediaType.APPLICATION_JSON)
                    .content(json(email, "wrong password!!"))).andExpect(status().isUnauthorized());
        }
        mvc.perform(post("/api/v1/auth/login").with(from("203.0.113.7")).contentType(MediaType.APPLICATION_JSON)
                .content(json(email, "correct horse battery"))).andExpect(status().isTooManyRequests());
        // the owner, elsewhere, still gets in
        mvc.perform(post("/api/v1/auth/login").with(from("198.51.100.9")).contentType(MediaType.APPLICATION_JSON)
                .content(json(email, "correct horse battery"))).andExpect(status().isOk());
    }
}

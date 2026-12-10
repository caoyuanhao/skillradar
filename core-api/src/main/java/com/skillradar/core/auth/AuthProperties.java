package com.skillradar.core.auth;

import java.time.Duration;

import org.springframework.boot.context.properties.ConfigurationProperties;

/** skillradar.auth.* in application.yml. */
@ConfigurationProperties(prefix = "skillradar.auth")
public record AuthProperties(
        String jwtSecret,
        String issuer,
        Duration accessTtl,
        Duration refreshTtl,
        boolean cookieSecure,
        int loginAttempts,
        Duration loginWindow) {

    public AuthProperties {
        issuer = issuer == null || issuer.isBlank() ? "skillradar" : issuer;
        accessTtl = accessTtl == null ? Duration.ofMinutes(15) : accessTtl;
        refreshTtl = refreshTtl == null ? Duration.ofDays(30) : refreshTtl;
        loginAttempts = loginAttempts <= 0 ? 10 : loginAttempts;
        loginWindow = loginWindow == null ? Duration.ofMinutes(15) : loginWindow;
    }
}

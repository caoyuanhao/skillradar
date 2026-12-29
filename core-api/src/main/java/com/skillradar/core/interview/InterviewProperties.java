package com.skillradar.core.interview;

import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * Where the interview service is, and what its model may cost in USD: per
 * interview, per user in 24 hours, and for the whole site in a calendar month
 * (UTC, like the provider's invoice).
 */
@ConfigurationProperties("skillradar.interview")
public record InterviewProperties(
        String url, double maxUsdPerSession, double maxUsdPerUserDay, double maxUsdPerMonth) {}

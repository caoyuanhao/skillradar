package com.skillradar.core.auth;

import static org.assertj.core.api.Assertions.assertThat;

import java.time.Duration;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.data.redis.core.StringRedisTemplate;

import com.skillradar.core.IntegrationTest;

/** The limiter against the test Redis, with small limits. */
class LoginRateLimiterTest extends IntegrationTest {

    @Autowired
    StringRedisTemplate redis;

    LoginRateLimiter limiter;
    String client;

    @BeforeEach
    void limiter() {
        // 3 per account, 5 per address, 2 sign-ups per address
        var props = new AuthProperties("", "skillradar", null, null, false, 3, Duration.ofMinutes(15), null, 5, 2,
                Duration.ofHours(1));
        limiter = new LoginRateLimiter(redis, props);
        client = "192.0.2." + (UUID.randomUUID().hashCode() & 0xff) + "-" + UUID.randomUUID();
    }

    @Test
    void oneAddressTryingManyAccountsIsStopped() {
        for (int i = 0; i < 5; i++) {
            assertThat(limiter.blocked("user" + i + "@example.com", client)).isFalse();
            limiter.recordFailure("user" + i + "@example.com", client);
        }
        // a sixth account, never tried before, from the same address
        assertThat(limiter.blocked("fresh@example.com", client)).isTrue();
        assertThat(limiter.blocked("fresh@example.com", client + "-other")).isFalse();
    }

    @Test
    void successResetsTheAccountButNotTheAddress() {
        limiter.recordFailure("a@example.com", client);
        limiter.recordFailure("a@example.com", client);
        limiter.reset("a@example.com", client);
        limiter.recordFailure("a@example.com", client);
        limiter.recordFailure("a@example.com", client);
        assertThat(limiter.blocked("a@example.com", client)).isFalse(); // 2 since the reset
        limiter.recordFailure("b@example.com", client);
        assertThat(limiter.blocked("c@example.com", client)).isTrue(); // 5 on the address
    }

    @Test
    void signUpsPerAddressAreLimited() {
        assertThat(limiter.allowSignUp(client)).isTrue();
        assertThat(limiter.allowSignUp(client)).isTrue();
        assertThat(limiter.allowSignUp(client)).isFalse();
        assertThat(limiter.allowSignUp(client + "-other")).isTrue();
    }

    @Test
    void everyCounterExpires() {
        limiter.recordFailure("a@example.com", client);
        limiter.allowSignUp(client);
        for (String key : redis.keys("auth:*" + client + "*")) {
            assertThat(redis.getExpire(key)).as(key).isPositive();
        }
        assertThat(redis.keys("auth:*" + client + "*")).hasSize(3);
    }
}

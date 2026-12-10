package com.skillradar.core.auth;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

/**
 * Fixed-window limit on failed sign-ins per e-mail and client address, in
 * Redis. If Redis is unavailable the limiter fails open: sign-in keeps
 * working, unthrottled, and the failure is logged.
 */
@Component
public class LoginRateLimiter {

    private static final Logger log = LoggerFactory.getLogger(LoginRateLimiter.class);

    private final StringRedisTemplate redis;
    private final AuthProperties props;

    public LoginRateLimiter(StringRedisTemplate redis, AuthProperties props) {
        this.redis = redis;
        this.props = props;
    }

    private static String key(String email, String client) {
        return "auth:login-fail:" + email + ":" + client;
    }

    public boolean blocked(String email, String client) {
        try {
            String n = redis.opsForValue().get(key(email, client));
            return n != null && Integer.parseInt(n) >= props.loginAttempts();
        } catch (RuntimeException e) {
            log.warn("login rate limiter unavailable: {}", e.toString());
            return false;
        }
    }

    public void recordFailure(String email, String client) {
        try {
            String k = key(email, client);
            Long n = redis.opsForValue().increment(k);
            if (n != null && n == 1) {
                redis.expire(k, props.loginWindow());
            }
        } catch (RuntimeException e) {
            log.warn("login rate limiter unavailable: {}", e.toString());
        }
    }

    public void reset(String email, String client) {
        try {
            redis.delete(key(email, client));
        } catch (RuntimeException e) {
            log.warn("login rate limiter unavailable: {}", e.toString());
        }
    }
}

package com.skillradar.core.auth;

import java.time.Duration;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

/**
 * Fixed-window limits in Redis on sign-in and sign-up, keyed by client
 * address (the real one: see server.forward-headers-strategy):
 * <ul>
 *   <li>failed sign-ins per (e-mail, address): someone guessing one
 *       account's password; other addresses can still sign in to it, so
 *       nobody can lock a victim out;
 *   <li>failed sign-ins per address over all e-mails: one address trying
 *       a password list against many accounts;
 *   <li>accounts created per address.
 * </ul>
 * If Redis is unavailable the limiter fails open: auth keeps working,
 * unthrottled, and the failure is logged.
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

    private static String accountKey(String email, String client) {
        return "auth:login-fail:" + email + ":" + client;
    }

    private static String clientKey(String client) {
        return "auth:login-fail-ip:" + client;
    }

    private static String signUpKey(String client) {
        return "auth:register:" + client;
    }

    public boolean blocked(String email, String client) {
        try {
            return count(accountKey(email, client)) >= props.loginAttempts()
                    || count(clientKey(client)) >= props.ipLoginFailures();
        } catch (RuntimeException e) {
            log.warn("login rate limiter unavailable: {}", e.toString());
            return false;
        }
    }

    public void recordFailure(String email, String client) {
        try {
            increment(accountKey(email, client), props.loginWindow());
            increment(clientKey(client), props.loginWindow());
        } catch (RuntimeException e) {
            log.warn("login rate limiter unavailable: {}", e.toString());
        }
    }

    /** A successful sign-in clears that account's failures (not the address's). */
    public void reset(String email, String client) {
        try {
            redis.delete(accountKey(email, client));
        } catch (RuntimeException e) {
            log.warn("login rate limiter unavailable: {}", e.toString());
        }
    }

    /** Counts a sign-up attempt; false once the address used up its window. */
    public boolean allowSignUp(String client) {
        try {
            return increment(signUpKey(client), props.registrationWindow()) <= props.registrations();
        } catch (RuntimeException e) {
            log.warn("sign-up rate limiter unavailable: {}", e.toString());
            return true;
        }
    }

    private long count(String key) {
        String n = redis.opsForValue().get(key);
        return n == null ? 0 : Long.parseLong(n);
    }

    // The key is created with its expiry before it is incremented: INCR then
    // EXPIRE could leave a key without one (a failure in between) that
    // blocks forever.
    private long increment(String key, Duration window) {
        redis.opsForValue().setIfAbsent(key, "0", window);
        Long n = redis.opsForValue().increment(key);
        return n == null ? 0 : n;
    }
}

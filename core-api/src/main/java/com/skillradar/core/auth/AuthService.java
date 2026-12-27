package com.skillradar.core.auth;

import java.nio.charset.StandardCharsets;
import java.util.Locale;

import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;

import com.skillradar.core.auth.TokenService.Issued;
import com.skillradar.core.auth.UserRepository.User;

/** Registration and password sign-in. */
@Service
public class AuthService {

    /** Wrong e-mail or password (deliberately not saying which). */
    public static class BadCredentials extends RuntimeException {
        public BadCredentials() {
            super("invalid email or password");
        }
    }

    /** Too many failed sign-ins for this e-mail from this client. */
    public static class TooManySignUps extends RuntimeException {
        public TooManySignUps() {
            super("too many accounts created from this address; try again later");
        }
    }

    public static class TooManyAttempts extends RuntimeException {
        public TooManyAttempts() {
            super("too many failed sign-in attempts; try again later");
        }
    }

    /** A password the policy rejects (beyond the request's bean validation). */
    public static class WeakPassword extends RuntimeException {
        public WeakPassword(String message) {
            super(message);
        }
    }

    // bcrypt only reads the first 72 bytes; longer passwords are rejected
    // rather than silently truncated.
    static final int MAX_PASSWORD_BYTES = 72;

    private final UserRepository users;
    private final PasswordEncoder passwords;
    private final TokenService tokens;
    private final LoginRateLimiter limiter;
    // Compared against when the e-mail is unknown, so a miss costs as much
    // time as a wrong password and does not reveal which e-mails exist.
    private final String dummyHash;

    public AuthService(UserRepository users, PasswordEncoder passwords, TokenService tokens, LoginRateLimiter limiter) {
        this.users = users;
        this.passwords = passwords;
        this.tokens = tokens;
        this.limiter = limiter;
        this.dummyHash = passwords.encode("not-a-real-password-placeholder");
    }

    static String normalize(String email) {
        return email.strip().toLowerCase(Locale.ROOT);
    }

    public Issued register(String email, String password, String displayName, String client) {
        if (!limiter.allowSignUp(client)) {
            throw new TooManySignUps();
        }
        String e = normalize(email);
        if (password.getBytes(StandardCharsets.UTF_8).length > MAX_PASSWORD_BYTES) {
            throw new WeakPassword("password must be at most " + MAX_PASSWORD_BYTES + " bytes");
        }
        String local = e.substring(0, e.indexOf('@'));
        if (local.length() >= 4 && password.toLowerCase(Locale.ROOT).contains(local)) {
            throw new WeakPassword("password must not contain the e-mail name");
        }
        String name = displayName == null || displayName.isBlank() ? null : displayName.strip();
        User user = users.create(e, passwords.encode(password), name);
        return tokens.signIn(user);
    }

    public Issued login(String email, String password, String client) {
        String e = normalize(email);
        if (limiter.blocked(e, client)) {
            throw new TooManyAttempts();
        }
        var user = users.findByEmail(e);
        boolean ok = passwords.matches(password, user.map(User::passwordHash).orElse(dummyHash)) && user.isPresent();
        if (!ok) {
            limiter.recordFailure(e, client);
            throw new BadCredentials();
        }
        limiter.reset(e, client);
        return tokens.signIn(user.get());
    }
}

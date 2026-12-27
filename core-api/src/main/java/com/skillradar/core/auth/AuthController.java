package com.skillradar.core.auth;

import java.time.Duration;
import java.time.Instant;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.validation.Valid;
import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseCookie;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.CookieValue;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.auth.TokenService.Issued;

/**
 * Accounts and sessions. The access token (JWT, short-lived) is returned in
 * the body and kept in memory by the client; the refresh token travels only
 * in an httpOnly, SameSite=Strict cookie scoped to /api/v1/auth, so page
 * scripts never see it.
 */
@RestController
@RequestMapping("/api/v1")
public class AuthController {

    public static final String REFRESH_COOKIE = "sr_refresh";
    static final String COOKIE_PATH = "/api/v1/auth";

    public record RegisterRequest(
            @NotBlank @Email @Size(max = 254) String email,
            @NotBlank @Size(min = 10, max = 72) String password,
            @Size(max = 80) String displayName) {}

    public record LoginRequest(@NotBlank @Email String email, @NotBlank String password) {}

    public record UserView(long id, String email, String displayName, Instant createdAt) {
        static UserView of(UserRepository.User u) {
            return new UserView(u.id(), u.email(), u.displayName(), u.createdAt());
        }
    }

    public record TokenResponse(String accessToken, String tokenType, Instant expiresAt, UserView user) {}

    private final AuthService auth;
    private final TokenService tokens;
    private final UserRepository users;
    private final AuthProperties props;

    public AuthController(AuthService auth, TokenService tokens, UserRepository users, AuthProperties props) {
        this.auth = auth;
        this.tokens = tokens;
        this.users = users;
        this.props = props;
    }

    @PostMapping("/auth/register")
    public ResponseEntity<TokenResponse> register(@Valid @RequestBody RegisterRequest req, HttpServletRequest http) {
        return respond(HttpStatus.CREATED,
                auth.register(req.email(), req.password(), req.displayName(), http.getRemoteAddr()));
    }

    @PostMapping("/auth/login")
    public ResponseEntity<TokenResponse> login(@Valid @RequestBody LoginRequest req, HttpServletRequest http) {
        return respond(HttpStatus.OK, auth.login(req.email(), req.password(), http.getRemoteAddr()));
    }

    @PostMapping("/auth/refresh")
    public ResponseEntity<TokenResponse> refresh(@CookieValue(name = REFRESH_COOKIE, required = false) String cookie) {
        if (cookie == null || cookie.isBlank()) {
            throw new TokenService.InvalidRefreshToken("missing");
        }
        return respond(HttpStatus.OK, tokens.rotate(cookie));
    }

    @PostMapping("/auth/logout")
    public ResponseEntity<Void> logout(@CookieValue(name = REFRESH_COOKIE, required = false) String cookie) {
        if (cookie != null && !cookie.isBlank()) {
            tokens.revoke(cookie);
        }
        return ResponseEntity.noContent()
                .header(HttpHeaders.SET_COOKIE, cookie("", Duration.ZERO).toString())
                .build();
    }

    @GetMapping("/me")
    public UserView me(@AuthenticationPrincipal Jwt jwt) {
        return users.findById(Long.parseLong(jwt.getSubject()))
                .map(UserView::of)
                .orElseThrow(() -> new TokenService.InvalidRefreshToken("account no longer exists"));
    }

    private ResponseEntity<TokenResponse> respond(HttpStatus status, Issued issued) {
        var user = users.findById(issued.userId()).orElseThrow();
        var body = new TokenResponse(
                issued.access().value(), "Bearer", issued.access().expiresAt(), UserView.of(user));
        var maxAge = Duration.between(Instant.now(), issued.refreshExpiresAt());
        return ResponseEntity.status(status)
                .header(HttpHeaders.SET_COOKIE, cookie(issued.refreshToken(), maxAge).toString())
                .header(HttpHeaders.CACHE_CONTROL, "no-store")
                .body(body);
    }

    private ResponseCookie cookie(String value, Duration maxAge) {
        return ResponseCookie.from(REFRESH_COOKIE, value)
                .httpOnly(true)
                .secure(props.cookieSecure())
                .sameSite("Strict")
                .path(COOKIE_PATH)
                .maxAge(maxAge)
                .build();
    }
}

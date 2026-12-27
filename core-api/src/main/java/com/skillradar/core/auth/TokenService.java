package com.skillradar.core.auth;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.Clock;
import java.time.Instant;
import java.util.Base64;
import java.util.UUID;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.security.oauth2.jose.jws.MacAlgorithm;
import org.springframework.security.oauth2.jwt.JwsHeader;
import org.springframework.security.oauth2.jwt.JwtClaimsSet;
import org.springframework.security.oauth2.jwt.JwtEncoder;
import org.springframework.security.oauth2.jwt.JwtEncoderParameters;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.skillradar.core.auth.UserRepository.User;

/**
 * Issues short-lived JWT access tokens and rotating opaque refresh tokens.
 *
 * <p>A refresh token is used once: {@link #rotate} marks it used and issues a
 * successor in the same family. Presenting a token that was already used means
 * it leaked (the legitimate client already holds its successor), so the whole
 * family is revoked and both parties have to sign in again.
 *
 * <p>Except within {@code reuse-grace} of its first use: several tabs share
 * one cookie, and when they refresh at the same moment all but the first
 * present a token that was just used. Each of them gets its own successor in
 * the same family; the cookie ends up holding whichever came last.
 */
@Service
public class TokenService {

    private static final Logger log = LoggerFactory.getLogger(TokenService.class);

    public record AccessToken(String value, Instant expiresAt) {}

    public record Issued(AccessToken access, String refreshToken, Instant refreshExpiresAt, long userId) {}

    /** The refresh token is unknown, expired, revoked or was reused. */
    public static class InvalidRefreshToken extends RuntimeException {
        public InvalidRefreshToken(String reason) {
            super(reason);
        }
    }

    private final JwtEncoder encoder;
    private final RefreshTokenRepository refreshTokens;
    private final UserRepository users;
    private final AuthProperties props;
    private final Clock clock;
    private final SecureRandom random = new SecureRandom();

    @Autowired
    public TokenService(
            JwtEncoder encoder, RefreshTokenRepository refreshTokens, UserRepository users, AuthProperties props) {
        this(encoder, refreshTokens, users, props, Clock.systemUTC());
    }

    TokenService(
            JwtEncoder encoder,
            RefreshTokenRepository refreshTokens,
            UserRepository users,
            AuthProperties props,
            Clock clock) {
        this.encoder = encoder;
        this.refreshTokens = refreshTokens;
        this.users = users;
        this.props = props;
        this.clock = clock;
    }

    public AccessToken accessToken(User user) {
        Instant now = clock.instant();
        Instant exp = now.plus(props.accessTtl());
        JwtClaimsSet claims = JwtClaimsSet.builder()
                .issuer(props.issuer())
                .subject(Long.toString(user.id()))
                .issuedAt(now)
                .expiresAt(exp)
                .claim("email", user.email())
                .build();
        JwsHeader header = JwsHeader.with(MacAlgorithm.HS256).build();
        return new AccessToken(encoder.encode(JwtEncoderParameters.from(header, claims)).getTokenValue(), exp);
    }

    /** Starts a new refresh-token family (sign-in). */
    @Transactional
    public Issued signIn(User user) {
        return issue(user, UUID.randomUUID());
    }

    // The reuse branch revokes the family and then throws: that revocation
    // must commit, so this exception does not roll the transaction back.
    @Transactional(noRollbackFor = InvalidRefreshToken.class)
    public Issued rotate(String refreshToken) {
        var stored = refreshTokens
                .findForUpdate(hash(refreshToken))
                .orElseThrow(() -> new InvalidRefreshToken("unknown"));
        if (stored.revokedAt() != null) {
            throw new InvalidRefreshToken("revoked");
        }
        if (stored.usedAt() != null && withinGrace(stored.usedAt())) {
            if (!stored.expiresAt().isAfter(clock.instant())) {
                throw new InvalidRefreshToken("expired");
            }
            User user = users.findById(stored.userId()).orElseThrow(() -> new InvalidRefreshToken("no user"));
            return issue(user, stored.familyId());
        }
        if (stored.usedAt() != null) {
            int n = refreshTokens.revokeFamily(stored.familyId());
            log.warn("refresh token reuse for user {}: revoked {} tokens of family {}", stored.userId(), n,
                    stored.familyId());
            throw new InvalidRefreshToken("reused");
        }
        if (!stored.expiresAt().isAfter(clock.instant())) {
            throw new InvalidRefreshToken("expired");
        }
        refreshTokens.markUsed(stored.id());
        User user = users.findById(stored.userId()).orElseThrow(() -> new InvalidRefreshToken("no user"));
        return issue(user, stored.familyId());
    }

    private boolean withinGrace(Instant usedAt) {
        return !usedAt.plus(props.reuseGrace()).isBefore(clock.instant());
    }

    /** Signs out the session the token belongs to. Unknown tokens are ignored. */
    @Transactional
    public void revoke(String refreshToken) {
        refreshTokens.findForUpdate(hash(refreshToken)).ifPresent(t -> refreshTokens.revokeFamily(t.familyId()));
    }

    private Issued issue(User user, UUID family) {
        byte[] raw = new byte[32];
        random.nextBytes(raw);
        String token = Base64.getUrlEncoder().withoutPadding().encodeToString(raw);
        Instant exp = clock.instant().plus(props.refreshTtl());
        refreshTokens.insert(user.id(), hash(token), family, exp);
        return new Issued(accessToken(user), token, exp, user.id());
    }

    static byte[] hash(String token) {
        try {
            return MessageDigest.getInstance("SHA-256").digest(token.getBytes(StandardCharsets.UTF_8));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}

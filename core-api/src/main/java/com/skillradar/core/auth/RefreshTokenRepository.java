package com.skillradar.core.auth;

import java.time.Instant;
import java.util.Optional;
import java.util.UUID;

import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

/** core.refresh_tokens: only SHA-256 hashes of the tokens are stored. */
@Repository
public class RefreshTokenRepository {

    public record StoredToken(
            long id, long userId, UUID familyId, Instant expiresAt, Instant usedAt, Instant revokedAt) {}

    private final JdbcClient jdbc;

    public RefreshTokenRepository(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    public void insert(long userId, byte[] tokenHash, UUID familyId, Instant expiresAt) {
        jdbc.sql("INSERT INTO core.refresh_tokens (user_id, token_hash, family_id, expires_at) VALUES (?, ?, ?, ?)")
                .params(userId, tokenHash, familyId, java.sql.Timestamp.from(expiresAt))
                .update();
    }

    /** Locks the row, so two concurrent refreshes with one token cannot both rotate it. */
    public Optional<StoredToken> findForUpdate(byte[] tokenHash) {
        return jdbc.sql("SELECT id, user_id, family_id, expires_at, used_at, revoked_at"
                        + " FROM core.refresh_tokens WHERE token_hash = ? FOR UPDATE")
                .param(tokenHash)
                .query(StoredToken.class)
                .optional();
    }

    public void markUsed(long id) {
        jdbc.sql("UPDATE core.refresh_tokens SET used_at = now() WHERE id = ?").param(id).update();
    }

    public int revokeFamily(UUID familyId) {
        return jdbc.sql("UPDATE core.refresh_tokens SET revoked_at = now() WHERE family_id = ? AND revoked_at IS NULL")
                .param(familyId)
                .update();
    }
}

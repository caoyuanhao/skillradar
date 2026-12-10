package com.skillradar.core.auth;

import java.time.Instant;
import java.util.Optional;

import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

/** core.users. */
@Repository
public class UserRepository {

    public record User(long id, String email, String passwordHash, String displayName, Instant createdAt) {}

    /** The e-mail address is already registered. */
    public static class EmailTaken extends RuntimeException {
        public EmailTaken() {
            super("email already registered");
        }
    }

    private static final String COLUMNS = "id, email, password_hash, display_name, created_at";

    private final JdbcClient jdbc;

    public UserRepository(JdbcClient jdbc) {
        this.jdbc = jdbc;
    }

    /** @throws EmailTaken if the (lower-cased) e-mail exists */
    public User create(String email, String passwordHash, String displayName) {
        try {
            return jdbc.sql("INSERT INTO core.users (email, password_hash, display_name) VALUES (?, ?, ?)"
                            + " RETURNING " + COLUMNS)
                    .params(email, passwordHash, displayName)
                    .query(User.class)
                    .single();
        } catch (DuplicateKeyException e) {
            throw new EmailTaken();
        }
    }

    public Optional<User> findByEmail(String email) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM core.users WHERE email = ?")
                .param(email)
                .query(User.class)
                .optional();
    }

    public Optional<User> findById(long id) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM core.users WHERE id = ?")
                .param(id)
                .query(User.class)
                .optional();
    }
}

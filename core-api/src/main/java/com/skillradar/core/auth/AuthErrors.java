package com.skillradar.core.auth;

import java.time.Duration;

import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseCookie;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.servlet.mvc.method.annotation.ResponseEntityExceptionHandler;

/** RFC 9457 problem details for the auth endpoints (validation errors come from the base class). */
@RestControllerAdvice
public class AuthErrors extends ResponseEntityExceptionHandler {

    private static ProblemDetail problem(HttpStatus status, String title, String detail) {
        ProblemDetail p = ProblemDetail.forStatusAndDetail(status, detail);
        p.setTitle(title);
        return p;
    }

    @ExceptionHandler(UserRepository.EmailTaken.class)
    ProblemDetail emailTaken(UserRepository.EmailTaken e) {
        return problem(HttpStatus.CONFLICT, "Email already registered", "An account with this e-mail already exists.");
    }

    @ExceptionHandler(AuthService.WeakPassword.class)
    ProblemDetail weakPassword(AuthService.WeakPassword e) {
        return problem(HttpStatus.BAD_REQUEST, "Password rejected", e.getMessage());
    }

    @ExceptionHandler(AuthService.BadCredentials.class)
    ProblemDetail badCredentials(AuthService.BadCredentials e) {
        return problem(HttpStatus.UNAUTHORIZED, "Sign-in failed", e.getMessage());
    }

    @ExceptionHandler(AuthService.TooManyAttempts.class)
    ResponseEntity<ProblemDetail> tooMany(AuthService.TooManyAttempts e) {
        return ResponseEntity.status(HttpStatus.TOO_MANY_REQUESTS)
                .header(HttpHeaders.RETRY_AFTER, "900")
                .body(problem(HttpStatus.TOO_MANY_REQUESTS, "Too many attempts", e.getMessage()));
    }

    @ExceptionHandler(AuthService.TooManySignUps.class)
    ResponseEntity<ProblemDetail> tooManySignUps(AuthService.TooManySignUps e) {
        return ResponseEntity.status(HttpStatus.TOO_MANY_REQUESTS)
                .header(HttpHeaders.RETRY_AFTER, "3600")
                .body(problem(HttpStatus.TOO_MANY_REQUESTS, "Too many sign-ups", e.getMessage()));
    }

    @ExceptionHandler(TokenService.InvalidRefreshToken.class)
    ResponseEntity<ProblemDetail> invalidRefresh(TokenService.InvalidRefreshToken e) {
        // Clear the cookie so the client stops presenting a dead token.
        var clear = ResponseCookie.from(AuthController.REFRESH_COOKIE, "")
                .httpOnly(true)
                .sameSite("Strict")
                .path(AuthController.COOKIE_PATH)
                .maxAge(Duration.ZERO)
                .build();
        return ResponseEntity.status(HttpStatus.UNAUTHORIZED)
                .header(HttpHeaders.SET_COOKIE, clear.toString())
                .body(problem(HttpStatus.UNAUTHORIZED, "Session expired", "Please sign in again."));
    }
}

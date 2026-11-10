package com.skillradar.core.system;

import java.time.Clock;
import java.time.Instant;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Cheap endpoint the web app calls to confirm it can reach the API.
 * Dependency health lives in Actuator: /actuator/health (liveness / readiness groups).
 */
@RestController
@RequestMapping("/api/v1")
public class PingController {

    public record PingResponse(String service, String version, Instant time) {}

    private final String version;
    private final Clock clock;

    @Autowired
    public PingController(@Value("${skillradar.version:dev}") String version) {
        this(version, Clock.systemUTC());
    }

    PingController(String version, Clock clock) {
        this.version = version;
        this.clock = clock;
    }

    @GetMapping("/ping")
    public PingResponse ping() {
        return new PingResponse("core-api", version, Instant.now(clock));
    }
}

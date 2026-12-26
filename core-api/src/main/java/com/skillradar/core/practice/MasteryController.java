package com.skillradar.core.practice;

import java.time.Clock;
import java.time.LocalDate;
import java.util.List;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.skillradar.core.practice.MasteryService.Overview;
import com.skillradar.core.practice.MasteryService.Review;

/** The caller's topic mastery and review queue: /api/v1/me/mastery, /api/v1/me/reviews. Dates are UTC. */
@RestController
@RequestMapping("/api/v1/me")
public class MasteryController {

    private final MasteryService mastery;
    private final Clock clock;

    @Autowired
    public MasteryController(MasteryService mastery) {
        this(mastery, Clock.systemUTC());
    }

    MasteryController(MasteryService mastery, Clock clock) {
        this.mastery = mastery;
        this.clock = clock;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @GetMapping("/mastery")
    public Overview mastery(@AuthenticationPrincipal Jwt jwt) {
        return mastery.overview(uid(jwt), LocalDate.now(clock));
    }

    /** Reviews due today, or within the next {@code days} days. */
    @GetMapping("/reviews")
    public List<Review> reviews(
            @AuthenticationPrincipal Jwt jwt,
            @RequestParam(defaultValue = "0") int days,
            @RequestParam(defaultValue = "50") int limit) {
        return mastery.reviews(uid(jwt), LocalDate.now(clock).plusDays(Math.clamp(days, 0, 365)), limit);
    }
}

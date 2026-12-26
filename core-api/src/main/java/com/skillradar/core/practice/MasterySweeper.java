package com.skillradar.core.practice;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.EnableScheduling;
import org.springframework.scheduling.annotation.Scheduled;

/**
 * Rates judged submissions the judge.results listener missed (a lost message,
 * core-api down while the judge worked, or submissions made before mastery
 * tracking existed). Safe on several instances: each submission is claimed
 * once in practice.rated_submissions.
 */
@Configuration
@EnableScheduling
@ConditionalOnProperty(name = "skillradar.mastery.sweep-enabled", havingValue = "true", matchIfMissing = true)
public class MasterySweeper {

    private static final Logger log = LoggerFactory.getLogger(MasterySweeper.class);

    private final MasteryService mastery;

    public MasterySweeper(MasteryService mastery) {
        this.mastery = mastery;
    }

    @Scheduled(initialDelayString = "${skillradar.mastery.sweep-initial-ms:30000}",
            fixedDelayString = "${skillradar.mastery.sweep-ms:60000}")
    public void sweep() {
        try {
            int n = mastery.catchUp(500);
            if (n > 0) {
                log.info("rated {} submissions the listener missed", n);
            }
        } catch (RuntimeException e) {
            log.warn("mastery sweep failed: {}", e.toString());
        }
    }
}

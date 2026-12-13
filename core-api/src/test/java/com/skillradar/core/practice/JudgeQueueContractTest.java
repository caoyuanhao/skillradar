package com.skillradar.core.practice;

import static org.assertj.core.api.Assertions.assertThat;

import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.Iterator;
import java.util.TreeSet;

import org.junit.jupiter.api.Test;

import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** core-api's judge.requested matches docs/events, which the judge's worker tests also read. */
class JudgeQueueContractTest {

    private static final JsonMapper JSON = JsonMapper.builder().build();

    static JsonNode contract(String name) throws Exception {
        return JSON.readTree(Files.readString(Path.of("..", "docs", "events", name)));
    }

    private static TreeSet<String> keys(JsonNode n) {
        TreeSet<String> out = new TreeSet<>();
        for (Iterator<String> it = n.propertyNames().iterator(); it.hasNext(); ) {
            out.add(it.next());
        }
        return out;
    }

    @Test
    void requestMatchesContract() throws Exception {
        JsonNode want = contract("judge.requested.v1.json");
        JsonNode got = JSON.readTree(JudgeQueue.message(42));
        assertThat(keys(got)).isEqualTo(keys(want));
        assertThat(keys(got.get("payload"))).isEqualTo(keys(want.get("payload")));
        assertThat(got.get("type").asString()).isEqualTo("judge.requested");
        assertThat(got.get("version").asInt()).isEqualTo(1);
        assertThat(got.get("payload").get("submission_id").asLong()).isEqualTo(42);
        // a parseable UTC timestamp and a fresh id per message
        Instant.parse(got.get("occurred_at").asString());
        assertThat(JudgeQueue.message(42)).isNotEqualTo(JudgeQueue.message(42));
    }
}

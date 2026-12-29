package com.skillradar.core;

import static org.springframework.security.test.web.servlet.setup.SecurityMockMvcConfigurers.springSecurity;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

import java.time.Duration;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.testcontainers.service.connection.ServiceConnection;
import org.springframework.http.MediaType;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.WebApplicationContext;
import org.testcontainers.DockerClientFactory;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.containers.wait.strategy.Wait;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;
import org.testcontainers.utility.DockerImageName;

import com.jayway.jsonpath.JsonPath;
import com.skillradar.core.interview.InterviewStub;

/**
 * Base for end-to-end tests: real Postgres (Flyway, plus a stub of the
 * ingestion-owned skills tables), Redis and an S3-compatible store (SeaweedFS)
 * in containers, shared by every subclass. Skipped without Docker.
 */
@SpringBootTest(properties = {
    "spring.cache.type=none",
    "skillradar.auth.login-attempts=3",
    "skillradar.auth.registrations=1000000",
    "spring.flyway.locations=classpath:db/migration,classpath:db/testdata",
    "skillradar.notifications.kafka-enabled=false", // only KafkaNotificationTest consumes
    "skillradar.judge.kafka-enabled=false", // submissions stay queued; tests play the judge
    "skillradar.mastery.sweep-enabled=false", // MasteryFlowTest calls the sweep itself
})
@Testcontainers(disabledWithoutDocker = true)
public abstract class IntegrationTest {

    // Singletons: started once for all subclasses, so the cached Spring
    // context keeps pointing at live containers (Ryuk removes them at exit).
    @ServiceConnection
    static PostgreSQLContainer postgres = new PostgreSQLContainer(
            DockerImageName.parse("pgvector/pgvector:0.8.7-pg16-trixie").asCompatibleSubstituteFor("postgres"));

    @ServiceConnection(name = "redis")
    static GenericContainer<?> redis = new GenericContainer<>("redis:7.4.12-alpine").withExposedPorts(6379);

    // Same S3-compatible store as production (SeaweedFS), anonymous access.
    static GenericContainer<?> s3 = new GenericContainer<>("chrislusf/seaweedfs:4.52")
            .withCommand("server", "-dir=/data", "-s3", "-s3.port=8333", "-master.volumeSizeLimitMB=64", "-volume.max=8")
            .withExposedPorts(8333)
            // Wait on the log, not HTTP: on Docker Desktop "localhost" may resolve
            // to ::1, where the port proxy closes connections, so HTTP probes fail.
            .waitingFor(Wait.forLogMessage(".*Start Seaweed S3 API Server.*", 1)
                    .withStartupTimeout(Duration.ofMinutes(2)));

    static {
        if (DockerClientFactory.instance().isDockerAvailable()) {
            postgres.start();
            redis.start();
            s3.start();
            awaitWritableStore();
        }
    }

    /**
     * The S3 API logs "started" before a volume server has registered, and
     * writes fail until one has. Probe with a real write (anonymous access).
     */
    private static void awaitWritableStore() {
        var http = java.net.http.HttpClient.newHttpClient();
        // Same bucket the app uses: every bucket is a collection with its own volumes.
        String base = "http://127.0.0.1:" + s3.getMappedPort(8333) + "/skillradar-private";
        long deadline = System.nanoTime() + Duration.ofMinutes(1).toNanos();
        while (System.nanoTime() < deadline) {
            try {
                http.send(java.net.http.HttpRequest.newBuilder(java.net.URI.create(base))
                        .PUT(java.net.http.HttpRequest.BodyPublishers.noBody()).build(),
                        java.net.http.HttpResponse.BodyHandlers.discarding());
                int code = http.send(java.net.http.HttpRequest.newBuilder(java.net.URI.create(base + "/readiness-probe"))
                        .PUT(java.net.http.HttpRequest.BodyPublishers.ofString("ok")).build(),
                        java.net.http.HttpResponse.BodyHandlers.discarding()).statusCode();
                if (code / 100 == 2) {
                    return;
                }
            } catch (java.io.IOException e) {
                // not up yet
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return;
            }
            try {
                Thread.sleep(250);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return;
            }
        }
        throw new IllegalStateException("SeaweedFS did not accept writes within a minute");
    }

    @DynamicPropertySource
    static void storage(DynamicPropertyRegistry r) {
        r.add("skillradar.storage.endpoint", () -> "http://127.0.0.1:" + s3.getMappedPort(8333));
        r.add("skillradar.interview.url", InterviewStub::url);
    }

    @Autowired
    protected WebApplicationContext context;

    protected MockMvc mvc;

    @BeforeEach
    void setUpMvc() {
        mvc = MockMvcBuilders.webAppContextSetup(context).apply(springSecurity()).build();
    }

    protected static String randomEmail() {
        return "user-" + UUID.randomUUID().toString().substring(0, 8) + "@example.com";
    }

    protected MvcResult register(String email, String password) throws Exception {
        String body = "{\"email\":\"" + email + "\",\"password\":\"" + password + "\",\"displayName\":\"Test\"}";
        return mvc.perform(post("/api/v1/auth/register").contentType(MediaType.APPLICATION_JSON).content(body))
                .andReturn();
    }

    /** Registers a fresh user and returns an access token. */
    protected String signUp() throws Exception {
        return JsonPath.read(register(randomEmail(), "correct horse battery").getResponse().getContentAsString(),
                "$.accessToken");
    }
}

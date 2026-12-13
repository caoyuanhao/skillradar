package com.skillradar.core.notify;

import java.io.IOException;
import java.time.Duration;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;

import jakarta.annotation.PreDestroy;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.data.redis.connection.RedisConnectionFactory;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.listener.ChannelTopic;
import org.springframework.data.redis.listener.RedisMessageListenerContainer;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;

/**
 * Live delivery of notifications over Server-Sent Events.
 *
 * <p>New notifications are announced on a Redis channel after their
 * transaction commits; every core-api instance listens and pushes to the
 * SSE connections it holds, so a user is reached whichever instance their
 * browser is connected to. If Redis is unavailable the announcement is
 * delivered locally only. The database stays the source of truth: clients
 * that miss a push see the notification on their next fetch.
 *
 * <p>Other features push their own events over the same stream (see
 * {@link #register}): only the event name and a row id travel over Redis,
 * and each instance loads the row itself, scoped to the user.
 */
@Component
public class NotificationHub {

    private static final Logger log = LoggerFactory.getLogger(NotificationHub.class);
    static final String CHANNEL = "core-api:notifications";
    static final String EVENTS = "core-api:user-events";

    /** Loads what an event carries, for that user only; empty if it is not theirs (or gone). */
    @FunctionalInterface
    public interface Loader {
        Optional<?> load(long userId, long id);
    }

    private final Map<String, Loader> loaders = new ConcurrentHashMap<>();
    static final Duration HEARTBEAT = Duration.ofSeconds(25);

    private final Map<Long, Set<SseEmitter>> emitters = new ConcurrentHashMap<>();
    private final StringRedisTemplate redis;
    private final JdbcClient jdbc;
    private final ScheduledExecutorService heartbeat = Executors.newSingleThreadScheduledExecutor(r -> {
        Thread t = new Thread(r, "sse-heartbeat");
        t.setDaemon(true);
        return t;
    });

    public NotificationHub(StringRedisTemplate redis, JdbcClient jdbc) {
        this.redis = redis;
        this.jdbc = jdbc;
        heartbeat.scheduleAtFixedRate(this::beat, HEARTBEAT.toSeconds(), HEARTBEAT.toSeconds(), TimeUnit.SECONDS);
    }

    @Configuration
    static class RedisChannel {
        @Bean
        RedisMessageListenerContainer notificationListener(RedisConnectionFactory cf, NotificationHub hub) {
            var c = new RedisMessageListenerContainer();
            c.setConnectionFactory(cf);
            c.addMessageListener((message, pattern) -> hub.onAnnouncement(new String(message.getBody())),
                    new ChannelTopic(CHANNEL));
            c.addMessageListener((message, pattern) -> hub.onEvent(new String(message.getBody())),
                    new ChannelTopic(EVENTS));
            return c;
        }
    }

    /** A new SSE connection for the user; the first event carries the unread count. */
    public SseEmitter subscribe(long userId, int unread) {
        SseEmitter emitter = new SseEmitter(Duration.ofHours(1).toMillis()); // clients reconnect after this
        Set<SseEmitter> set = emitters.computeIfAbsent(userId, k -> new CopyOnWriteArraySet<>());
        set.add(emitter);
        Runnable remove = () -> {
            set.remove(emitter);
            emitters.computeIfPresent(userId, (k, v) -> v.isEmpty() ? null : v);
        };
        emitter.onCompletion(remove);
        emitter.onTimeout(remove);
        emitter.onError(e -> remove.run());
        send(userId, emitter, SseEmitter.event().name("ready").data(Map.of("unread", unread)));
        return emitter;
    }

    /** Announces a new notification once the surrounding transaction commits. */
    public void publishAfterCommit(long userId, long notificationId) {
        Runnable announce = () -> announce(userId, notificationId);
        if (TransactionSynchronizationManager.isSynchronizationActive()) {
            TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                @Override
                public void afterCommit() {
                    announce.run();
                }
            });
        } else {
            announce.run();
        }
    }

    private void announce(long userId, long id) {
        try {
            redis.convertAndSend(CHANNEL, userId + ":" + id);
        } catch (RuntimeException e) {
            log.warn("redis unavailable, delivering notification {} locally only: {}", id, e.toString());
            deliver(userId, id);
        }
    }

    /** Registers an SSE event type; {@code event} is its SSE event name (lower-case letters, digits, '-'). */
    public void register(String event, Loader loader) {
        if (!event.matches("[a-z0-9-]+")) {
            throw new IllegalArgumentException("bad event name " + event);
        }
        loaders.put(event, loader);
    }

    /** Pushes a registered event about row {@code id} to the user's connections on every instance. */
    public void publishEvent(String event, long userId, long id) {
        if (!loaders.containsKey(event)) {
            throw new IllegalArgumentException("unregistered event " + event);
        }
        try {
            redis.convertAndSend(EVENTS, event + ":" + userId + ":" + id);
        } catch (RuntimeException e) {
            log.warn("redis unavailable, delivering {} {} locally only: {}", event, id, e.toString());
            deliverEvent(event, userId, id);
        }
    }

    void onEvent(String message) {
        String[] parts = message.split(":");
        try {
            deliverEvent(parts[0], Long.parseLong(parts[1]), Long.parseLong(parts[2]));
        } catch (RuntimeException e) {
            log.warn("bad user event {}: {}", message, e.toString());
        }
    }

    void deliverEvent(String event, long userId, long id) {
        Set<SseEmitter> set = emitters.get(userId);
        Loader loader = loaders.get(event);
        if (set == null || set.isEmpty() || loader == null) {
            return;
        }
        loader.load(userId, id).ifPresent(data -> set.forEach(e -> send(userId, e,
                SseEmitter.event().name(event).data(data, MediaType.APPLICATION_JSON))));
    }

    void onAnnouncement(String message) {
        int colon = message.indexOf(':');
        try {
            deliver(Long.parseLong(message.substring(0, colon)), Long.parseLong(message.substring(colon + 1)));
        } catch (RuntimeException e) {
            log.warn("bad notification announcement {}: {}", message, e.toString());
        }
    }

    /** Pushes the notification to this instance's connections of that user, if any. */
    void deliver(long userId, long id) {
        Set<SseEmitter> set = emitters.get(userId);
        if (set == null || set.isEmpty()) {
            return;
        }
        var n = jdbc.sql("SELECT id, type, reason, job_id, company_id, company, title, version, created_at, read_at"
                        + " FROM core.notifications WHERE id = ? AND user_id = ?")
                .params(id, userId)
                .query(NotificationService.Notification.class)
                .optional();
        n.ifPresent(notification -> set.forEach(e -> send(userId, e,
                SseEmitter.event().name("notification").id(Long.toString(id))
                        .data(notification, MediaType.APPLICATION_JSON))));
    }

    int connections(long userId) {
        Set<SseEmitter> set = emitters.get(userId);
        return set == null ? 0 : set.size();
    }

    private void beat() {
        emitters.forEach((user, set) -> set.forEach(e -> send(user, e, SseEmitter.event().comment("keep-alive"))));
    }

    private void send(long userId, SseEmitter emitter, SseEmitter.SseEventBuilder event) {
        try {
            emitter.send(event);
        } catch (IOException | IllegalStateException e) {
            // client went away; the completion callback removes it
            emitter.completeWithError(e);
            Set<SseEmitter> set = emitters.get(userId);
            if (set != null) {
                set.remove(emitter);
            }
        }
    }

    @PreDestroy
    void shutdown() {
        heartbeat.shutdownNow();
        emitters.values().forEach(set -> set.forEach(SseEmitter::complete));
    }
}

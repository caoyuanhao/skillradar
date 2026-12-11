package com.skillradar.core.notify;

import java.util.List;
import java.util.Map;

import jakarta.servlet.http.HttpServletResponse;

import org.springframework.http.MediaType;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;

/**
 * In-app notifications. The stream uses the normal Bearer token, so clients
 * read it with fetch() rather than EventSource (which cannot send headers);
 * tokens never go into URLs or access logs.
 */
@RestController
@RequestMapping("/api/v1/notifications")
public class NotificationController {

    /** ids to mark read; omit (null) to mark all. */
    public record ReadRequest(List<Long> ids) {}

    private final NotificationService notifications;
    private final NotificationHub hub;

    public NotificationController(NotificationService notifications, NotificationHub hub) {
        this.notifications = notifications;
        this.hub = hub;
    }

    private static long uid(Jwt jwt) {
        return Long.parseLong(jwt.getSubject());
    }

    @GetMapping
    public List<NotificationService.Notification> list(
            @AuthenticationPrincipal Jwt jwt,
            @RequestParam(defaultValue = "false") boolean unread,
            @RequestParam(defaultValue = "50") int limit) {
        return notifications.list(uid(jwt), unread, Math.clamp(limit, 1, 200));
    }

    @GetMapping("/unread-count")
    public Map<String, Integer> unreadCount(@AuthenticationPrincipal Jwt jwt) {
        return Map.of("unread", notifications.unreadCount(uid(jwt)));
    }

    @PostMapping("/read")
    public Map<String, Integer> markRead(@AuthenticationPrincipal Jwt jwt, @RequestBody ReadRequest req) {
        long user = uid(jwt);
        int marked = notifications.markRead(user, req.ids());
        return Map.of("marked", marked, "unread", notifications.unreadCount(user));
    }

    @GetMapping(path = "/stream", produces = MediaType.TEXT_EVENT_STREAM_VALUE)
    public SseEmitter stream(@AuthenticationPrincipal Jwt jwt, HttpServletResponse response) {
        long user = uid(jwt);
        response.setHeader("Cache-Control", "no-cache");
        response.setHeader("X-Accel-Buffering", "no"); // nginx: do not buffer the stream
        return hub.subscribe(user, notifications.unreadCount(user));
    }
}

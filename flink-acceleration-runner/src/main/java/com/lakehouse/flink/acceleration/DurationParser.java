package com.lakehouse.flink.acceleration;

import java.time.Duration;
import java.util.Locale;

final class DurationParser {
    private DurationParser() {
    }

    static Duration parse(String value, Duration fallback) {
        String trimmed = value == null ? "" : value.trim().toLowerCase(Locale.ROOT);
        try {
            if (trimmed.endsWith("ms")) {
                return Duration.ofMillis(Long.parseLong(trimmed.substring(0, trimmed.length() - 2)));
            }
            if (trimmed.endsWith("s")) {
                return Duration.ofSeconds(Long.parseLong(trimmed.substring(0, trimmed.length() - 1)));
            }
            if (trimmed.endsWith("m")) {
                return Duration.ofMinutes(Long.parseLong(trimmed.substring(0, trimmed.length() - 1)));
            }
            if (trimmed.endsWith("h")) {
                return Duration.ofHours(Long.parseLong(trimmed.substring(0, trimmed.length() - 1)));
            }
        } catch (Exception ignored) {
            return fallback;
        }
        return fallback;
    }
}

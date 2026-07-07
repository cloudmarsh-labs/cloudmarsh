package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;

class SqlIdentifiersTest {
    @Test
    void quoteEscapesBackticks() {
        assertEquals("`lake``db`", SqlIdentifiers.quote("lake`db"));
    }
}

package com.oj.idgen;

import com.oj.config.AppProperties;
import org.springframework.stereotype.Component;

/** Snowflake：epoch 1704038400000、workerBits 10、sequence 12；时钟回拨直接报错。 */
@Component
public class Snowflake {

    private static final long EPOCH = 1704038400000L;
    private static final int WORKER_BITS = 10;
    private static final int SEQUENCE_BITS = 12;
    private static final long MAX_WORKER = (1L << WORKER_BITS) - 1;
    private static final long MAX_SEQUENCE = (1L << SEQUENCE_BITS) - 1;

    private final long workerId;
    private long lastMs;
    private long sequence;

    public Snowflake(AppProperties properties) {
        long configured = properties.snowflakeWorkerId;
        if (configured < 0 || configured > MAX_WORKER) {
            throw new IllegalStateException("snowflake worker id must be between 0 and 1023");
        }
        this.workerId = configured;
    }

    public synchronized long next() {
        long now = System.currentTimeMillis();
        if (now < lastMs) {
            throw new IllegalStateException("snowflake clock moved backwards");
        }
        if (now == lastMs) {
            sequence = (sequence + 1) & MAX_SEQUENCE;
            if (sequence == 0) {
                while (now <= lastMs) {
                    now = System.currentTimeMillis();
                }
            }
        } else {
            sequence = 0;
        }
        lastMs = now;
        return ((now - EPOCH) << (WORKER_BITS + SEQUENCE_BITS)) | (workerId << SEQUENCE_BITS) | sequence;
    }
}

package com.oj.queue;

/** 队列任务消息；字段与 Go queue.TaskMessage 完全一致。 */
public record TaskMessage(int schemaVersion, long submissionId, String publicId, long problemId, long userId,
                          String owner, String language, String code, long timeLimitMs, long memoryLimitMb,
                          long caseVersion, long caseCount, String traceId, String enqueuedAt) {
}

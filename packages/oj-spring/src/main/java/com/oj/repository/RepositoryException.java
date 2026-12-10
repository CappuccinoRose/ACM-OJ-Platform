package com.oj.repository;

/** 数据访问层异常，供上层映射为业务码。 */
public class RepositoryException extends RuntimeException {

    public enum Kind {
        NOT_FOUND,
        DUPLICATE,
        STALE
    }

    private final Kind kind;

    public RepositoryException(Kind kind) {
        super("repository: " + kind.name().toLowerCase());
        this.kind = kind;
    }

    public Kind getKind() {
        return kind;
    }

    public static RepositoryException notFound() {
        return new RepositoryException(Kind.NOT_FOUND);
    }

    public static RepositoryException duplicate() {
        return new RepositoryException(Kind.DUPLICATE);
    }

    public static RepositoryException stale() {
        return new RepositoryException(Kind.STALE);
    }
}

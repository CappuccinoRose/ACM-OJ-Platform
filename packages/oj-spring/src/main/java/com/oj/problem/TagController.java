package com.oj.problem;

import com.oj.dto.Dto;
import com.oj.dto.DtoMapper;
import com.oj.httpx.ApiException;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.JsonBodyReader;
import com.oj.httpx.Params;
import com.oj.httpx.Respond;
import com.oj.repository.Models;
import com.oj.repository.RepositoryException;
import com.oj.repository.TagStore;
import jakarta.servlet.http.HttpServletRequest;
import java.util.List;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 标签浏览与维护。 */
@RestController
@RequestMapping("/api/v1")
public class TagController {

    public static class TagRequest {
        public String name;
    }

    private final TagStore tags;
    private final JsonBodyReader reader;

    public TagController(TagStore tags, JsonBodyReader reader) {
        this.tags = tags;
        this.reader = reader;
    }

    @GetMapping("/tags")
    public ResponseEntity<Envelope> list() {
        List<Dto.Tag> items;
        try {
            items = DtoMapper.tags(tags.list());
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(items);
    }

    @PostMapping("/admin/tags")
    public ResponseEntity<Envelope> create(HttpServletRequest request) {
        String name = validName(reader.read(request, TagRequest.class).name);
        long id;
        try {
            id = tags.create(name);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.DUPLICATE) {
                throw new ApiException(ErrorCodes.NAME_EXISTS);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        Models.TagRow tag;
        try {
            tag = tags.get(id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(DtoMapper.tag(tag));
    }

    @PutMapping("/admin/tags/{id}")
    public ResponseEntity<Envelope> rename(@PathVariable("id") String rawId, HttpServletRequest request) {
        long id = Params.requireId(rawId);
        String name = validName(reader.read(request, TagRequest.class).name);
        try {
            tags.rename(id, name);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.DUPLICATE) {
                throw new ApiException(ErrorCodes.NAME_EXISTS);
            }
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        Models.TagRow tag;
        try {
            tag = tags.get(id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(DtoMapper.tag(tag));
    }

    @DeleteMapping("/admin/tags/{id}")
    public ResponseEntity<Envelope> delete(@PathVariable("id") String rawId) {
        long id = Params.requireId(rawId);
        try {
            tags.delete(id);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    private static String validName(String raw) {
        String name = raw == null ? "" : raw.trim();
        if (name.isEmpty() || name.codePointCount(0, name.length()) > 32) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        return name;
    }
}

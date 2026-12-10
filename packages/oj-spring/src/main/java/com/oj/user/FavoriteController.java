package com.oj.user;

import com.oj.auth.AuthContext;
import com.oj.config.AppProperties;
import com.oj.constants.Enums;
import com.oj.dto.Dto;
import com.oj.dto.DtoMapper;
import com.oj.httpx.ApiException;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.Params;
import com.oj.httpx.Respond;
import com.oj.repository.Models;
import com.oj.repository.RepositoryException;
import com.oj.repository.ProblemStore;
import com.oj.repository.TagStore;
import jakarta.servlet.http.HttpServletRequest;
import java.util.List;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 收藏与我的收藏。 */
@RestController
@RequestMapping("/api/v1")
public class FavoriteController {

    private final ProblemStore problems;
    private final TagStore tags;
    private final AppProperties properties;

    public FavoriteController(ProblemStore problems, TagStore tags, AppProperties properties) {
        this.problems = problems;
        this.tags = tags;
        this.properties = properties;
    }

    @PostMapping("/problems/{id}/favorite")
    public ResponseEntity<Envelope> favorite(@PathVariable("id") String rawId) {
        Models.UserRow user = AuthContext.currentUser();
        long id = Params.requireId(rawId);
        Models.ProblemRow problem;
        try {
            problem = problems.get(id);
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.NOT_FOUND);
        }
        if (problem.status != Enums.PROBLEM_PUBLISHED) {
            throw new ApiException(ErrorCodes.NOT_FOUND);
        }
        try {
            tags.addFavorite(user.id, id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    @DeleteMapping("/problems/{id}/favorite")
    public ResponseEntity<Envelope> unfavorite(@PathVariable("id") String rawId) {
        Models.UserRow user = AuthContext.currentUser();
        long id = Params.requireId(rawId);
        try {
            problems.get(id);
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.NOT_FOUND);
        }
        try {
            tags.removeFavorite(user.id, id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    @GetMapping("/users/me/favorites")
    public ResponseEntity<Envelope> favorites(HttpServletRequest request) {
        Models.UserRow user = AuthContext.currentUser();
        int page = Params.page(request.getParameter("page"), 1);
        int pageSize = Params.pageSize(request.getParameter("pageSize"),
                properties.pageSizeDefault, properties.pageSizeMax);
        Models.Page<Models.ProblemRow> result;
        try {
            result = problems.listFavorites(user.id, page, pageSize);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        List<Dto.ProblemSummary> items = result.items.stream().map(DtoMapper::summary).toList();
        return Respond.ok(UserController.pageBody(page, pageSize, result.total, items));
    }
}

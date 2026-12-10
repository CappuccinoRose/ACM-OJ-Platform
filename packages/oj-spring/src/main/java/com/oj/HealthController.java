package com.oj;

import com.oj.notify.WsHub;
import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/** 进程级健康探针；业务健康与积压查询见 API-31 /admin/health。 */
@RestController
public class HealthController {

    private final WsHub hub;

    public HealthController(WsHub hub) {
        this.hub = hub;
    }

    @GetMapping("/healthz")
    public Map<String, Object> health() {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("status", "ok");
        body.put("service", "oj-spring");
        body.put("wsConnections", hub.count());
        return body;
    }
}

package com.oj.notify;

import com.oj.auth.AuthContext;
import com.oj.constants.Enums;
import com.oj.dto.Dto;
import com.oj.httpx.ApiException;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.Respond;
import com.oj.repository.Models;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 换取一次性 WS 连接票据。 */
@RestController
@RequestMapping("/api/v1")
public class WsController {

    private final TicketStore tickets;

    public WsController(TicketStore tickets) {
        this.tickets = tickets;
    }

    @PostMapping("/ws/ticket")
    public ResponseEntity<Envelope> ticket() {
        Models.UserRow user = AuthContext.currentUser();
        String ticket;
        try {
            ticket = tickets.issue(user.id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(new Dto.Ticket(ticket, Enums.WS_TICKET_TTL_SECONDS));
    }
}

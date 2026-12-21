# Iris Design Document

## 1. System Overview and Philosophy

Iris operates as a single monolithic process running in user space with no external dependencies on persistent storage or complex distributed systems. This approach maximizes reliability and minimizes the complexity of failure points. The proxy acts strictly as a stateless transport bridge for active game sessions.

**Primary Objective:** To maintain persistent MUSH sessions across multiple client devices by multiplexing Telnet traffic (for legacy clients) and gRPC streams (for modern clients) onto a single upstream connection to the MUSH server.

**Core Philosophy:** Adheres to the UNIX philosophy of "doing one thing well." The proxy performs only its designated function: reliable connection multiplexing without tracking game state, character names, or implementing complex recovery logic. It preserves the connection path so users can reconnect seamlessly across multiple devices.

## 2. Component Architecture

### 2.1 Proxy (Main Process)
The core monolithic process that orchestrates all components. Responsibilities include:
- Accepting connection requests via TCP (Telnet) or gRPC streams
- Validating proxy credentials during handshake (via `LOGIN <token>`)
- Managing the upstream session map keyed by session identifiers
- Orchestrating data flow between Upstream and Downstream components

### 2.2 Upstream (Connection Manager)
Handles the single active TCP connection to each MUSH server instance. Responsibilities include:
- Maintaining the TCP socket with negotiated Telnet options (SGA, EOR, CHARSET)
- Injecting login scripts for new sessions (e.g., `CONNECT <char> <pass>`)
- Decoding incoming raw bytes from the game into internal UTF-8 format
- Broadcasting decoded output to all attached Downstream clients

### 2.3 Downstream (Client Handler)
Manages all client connections attached to an active Upstream session. Supports both:
- Legacy TCP Telnet clients expecting raw byte streams with optional encoding negotiation
- Modern gRPC clients expecting structured protobuf messages via streaming APIs

## 3. Data Flow and Serialization

### 3.1 Input Stream (Client → Game)
All client input messages are pushed through Go channels into a unified queue before being sent to the Upstream socket.

**Serialization Logic:**
- Downstream goroutines (one per client) write their input to a buffered channel
- The Upstream goroutine reads from this channel and forwards to the game connection
- Channel depth is set to prevent blocking during normal operation (high concurrency scenarios unlikely given low message rate: <1 msg/sec per session)
- When the upstream socket closes unexpectedly, the service drains the input channel to ensure all client goroutines are unblocked before closing their sockets

**Protocol Handling:**
- Telnet clients send raw text or UTF-8-encoded bytes via standard Telnet streams
- gRPC clients send structured protobuf messages that will be serialized into strings for game compatibility
- All incoming data is normalized internally as UTF-8 strings before reaching Upstream

### 3.2 Output Stream (Game → Client)
Game output follows a multi-step encoding pipeline:

**Normalization:**
1. Raw bytes from Upstream socket are decoded by the dedicated Upstream goroutine into internal UTF-8 representation
2. Decoded data is immediately broadcast via channels to all attached Downstream clients within the same session

**Client-Specific Encoding:**
- **gRPC Clients:** Receive raw UTF-8 strings wrapped in their protobuf schema (typically `LogMessage` type with string content)
- **Telnet Clients:** Receive encoded byte sequences based on negotiated charset options (e.g., EBCDIC, Latin-1, or UTF-8)
- **Encoding is applied per-client** upon receiving the broadcast stream to accommodate Telnet clients requiring specific character encodings

### 3.3 History Management
A fixed-size circular buffer is maintained for each upstream connection to support limited replay logic when clients reconnect.

**Buffer Behavior:**
- Contains the most recent logs (e.g., last 20KB or configurable limit)
- Implements LIFO eviction as new data arrives
- Is cleared and evicted when new login occurs
- New connections receive history from this buffer; existing users do not trigger full log dumps unless they reattach to a session

## 4. Session Lifecycle and State

### 4.1 Key Identification
Each Downstream client provides a unique identifier (key) that maps to an Upstream session in the Proxy's memory map.

**Key Behavior:**
- **New Session Creation:** If the key is new, the Proxy initiates TCP handshake with the MUSH server and sends provided credentials via login script
- **Session Reuse:** If the key exists and Upstream socket is active, the client attaches immediately without re-authenticating with the game server

### 4.2 State Transitions
| State | Condition | Action |
|-------|-----------|--------|
| Active | Upstream socket established, clients attached | Allow new clients to attach; maintain session |
| Idle | No active clients but upstream still open | Keep session alive (Proxy does not enforce idle timeout) |
| Closed | Upstream socket terminated by game server | Drain input channel, notify all Downstream clients, clean up resources immediately |

**Grace Period:** The Proxy implements no grace period. All state is cleaned up immediately upon upstream closure or explicit disconnect.

### 4.3 Credentials Management
- **Game Credentials:** Ephemeral only. Passed to Proxy during initial handshake and discarded once session established
- **Proxy Credentials:** Checked in-memory against static configuration at startup; validated during every connection attempt (telnet: `LOGIN <token>`, gRPC: HTTP Basic Auth)
- **No Persistent Storage:** The Proxy never stores game credentials beyond the scope of the current active connection

## 5. Security and Configuration

### 5.1 Authentication Strategy
- **Proxy Credentials:** Simple token-based check for Telnet clients or HTTP Basic Auth/gRPC metadata headers for API clients
- **Telnet Handshake:** `LOGIN <token>` message sent at connection initialization before any game communication occurs
- **Fail-Safe Behavior:** Failed authentication terminates TCP stream immediately to prevent brute force attempts

### 5.2 Telnet Protocol Handling
The Proxy handles standard Telnet options during initial handshake:

| Option | Purpose | Default |
|--------|---------|---------|
| SGA (Suppress Go-Ahead) | Prevents server from initiating data flow prematurely | Yes |
| EOR (End Of Record) | Marks end of record boundary for line-based protocols | Yes |
| CHARSET (Character Set) | Defines encoding for client-side communication | UTF-8 preferred |

### 5.3 Configuration Boundary
**Out of Scope (Initial MVP):**
- Per-session configuration management beyond connection creation time
- Dynamic configuration updates while session is active
- Configuration files for Telnet options or game logic

**In Scope:**
- Static configuration at startup (proxy auth tokens, bind addresses)
- Memory-based credential validation for proxy access only

## 6. Technology Stack

| Component | Language/Technology |
|-----------|--------------------|
| Core Runtime | Go (Golang) |
| Concurrency Model | Goroutines + Channels |
| Telnet Handling | Custom library (tested from previous prototypes) |
| Data Format | Protocol Buffers (protobuf) for gRPC clients |
| Networking | gRPC-Go for modern client streams; raw TCP for Telnet |
| TLS/Encryption | Supported at transport layer (Telnet encryption standard, HTTPS for API) |

## 7. Limitations (Initial MVP)

1. **Memory Constraints:** No persistent logs to disk; only in-memory history buffer (fixed-size circular per session)
2. **Session Scope:** Limited to a handful of concurrent sessions simultaneously (<10 expected); Redis available if memory pressure emerges
3. **Configuration:** Static configuration only at startup; no runtime config management for Telnet options or game logic
4. **Game Compatibility:** Assumes MUSH servers support UTF-8 for upstream negotiation (if not, conversion occurs)

## 8. Future Considerations

### 8.1 Log Archival Tooling
The log archival tool is out of scope for initial MVP but could consume gRPC streams via API client. Expected to:
- Subscribe to Downstream output stream
- Parse and archive internal UTF-8 logs to external storage
- Never send input (read-only consumer)

### 8.2 REST/WebSocket Translation Layer
If future requirements mandate generic web clients using REST/WS, a dedicated API Gateway can translate gRPC responses into JSON formats while maintaining core Proxy functionality unchanged.

## 9. Summary of "One Thing" Boundaries

This design ensures Iris performs strictly one function: reliable session multiplexing across protocols. By adopting this constraint-driven approach, we avoid:
- Character name management or identity tracking
- Game-specific state recovery logic
- Persistent logging to disk
- Complex distributed system dependencies
- Idle timeout enforcement (handled by game server)

The result is a focused, low-complexity service that maximizes reliability while remaining deployable and maintainable for a single-user persona across multiple devices.

---

*Document Version: 1.0*  
*Last Updated: 2026-12-21*  
*Maintained By: Samantha Tesla*

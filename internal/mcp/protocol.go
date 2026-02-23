package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
)

// JSON-RPC 2.0 types

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// MCP-specific types

type initializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    capabilities `json:"capabilities"`
	ServerInfo      serverInfo   `json:"serverInfo"`
}

type capabilities struct {
	Tools *toolsCapability `json:"tools,omitempty"`
}

type toolsCapability struct {
	ListChanged bool `json:"listChanged"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type toolsListResult struct {
	Tools []toolDefinition `json:"tools"`
}

type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolCallResult struct {
	Content []contentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// SSE session

type sseSession struct {
	id     string
	events chan []byte
	done   chan struct{}
}

// Transport handles the MCP SSE + HTTP POST transport.
type Transport struct {
	server   *Server
	logger   *slog.Logger
	sessions sync.Map
}

func NewTransport(server *Server, logger *slog.Logger) *Transport {
	return &Transport{
		server: server,
		logger: logger,
	}
}

// HandleSSE serves the SSE endpoint for server-to-client communication.
func (t *Transport) HandleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	session := &sseSession{
		id:     generateSessionID(),
		events: make(chan []byte, 64),
		done:   make(chan struct{}),
	}
	t.sessions.Store(session.id, session)
	defer func() {
		t.sessions.Delete(session.id)
		close(session.done)
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	// Send the endpoint event telling the client where to POST messages
	endpointURL := fmt.Sprintf("/message?sessionId=%s", session.id)
	fmt.Fprintf(w, "event: endpoint\ndata: %s\n\n", endpointURL)
	flusher.Flush()

	t.logger.Info("SSE session started", "session_id", session.id)

	// Stream events until client disconnects
	for {
		select {
		case event := <-session.events:
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", event)
			flusher.Flush()
		case <-r.Context().Done():
			t.logger.Info("SSE session ended", "session_id", session.id)
			return
		}
	}
}

// HandleMessage processes incoming JSON-RPC requests from the client.
func (t *Transport) HandleMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := r.URL.Query().Get("sessionId")
	if sessionID == "" {
		http.Error(w, "missing sessionId", http.StatusBadRequest)
		return
	}

	sessVal, ok := t.sessions.Load(sessionID)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	session := sessVal.(*sseSession)

	var req jsonRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		t.sendError(session, nil, -32700, "parse error", err.Error())
		w.WriteHeader(http.StatusAccepted)
		return
	}

	t.logger.Info("received MCP request", "method", req.Method, "session_id", sessionID)

	// Process the request
	go t.handleRequest(r.Context(), session, &req)

	w.WriteHeader(http.StatusAccepted)
}

func (t *Transport) handleRequest(ctx context.Context, session *sseSession, req *jsonRPCRequest) {
	result, rpcErr := t.dispatch(ctx, req)
	if rpcErr != nil {
		t.sendError(session, req.ID, rpcErr.Code, rpcErr.Message, rpcErr.Data.(string))
		return
	}
	if result == nil {
		return // notification, no response
	}
	t.sendResult(session, req.ID, result)
}

// dispatch routes a JSON-RPC request to the appropriate handler.
// Returns nil result for notifications. Returns *jsonRPCError for errors.
func (t *Transport) dispatch(ctx context.Context, req *jsonRPCRequest) (interface{}, *jsonRPCError) {
	switch req.Method {
	case "initialize":
		return t.handleInitialize(), nil
	case "notifications/initialized", "notifications/cancelled":
		return nil, nil // no response needed for notifications
	case "tools/list":
		return t.handleToolsList(), nil
	case "tools/call":
		result, err := t.handleToolCall(ctx, req.Params)
		if err != nil {
			return nil, &jsonRPCError{Code: -32000, Message: "tool error", Data: err.Error()}
		}
		return result, nil
	case "ping":
		return map[string]interface{}{}, nil
	default:
		return nil, &jsonRPCError{Code: -32601, Message: "method not found", Data: req.Method}
	}
}

// HandleStreamable serves the Streamable HTTP transport (POST /mcp).
// Each request gets a direct JSON response instead of going through SSE.
func (t *Transport) HandleStreamable(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		// GET /mcp opens an SSE stream for server-initiated messages.
		// For now we don't send server-initiated messages, so just hold the connection.
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		flusher.Flush()
		<-r.Context().Done()
		return
	}

	if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req jsonRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "parse error", Data: err.Error()},
		})
		return
	}

	t.logger.Info("received MCP request (streamable)", "method", req.Method)

	result, rpcErr := t.dispatch(r.Context(), &req)

	// Notifications get no response body
	if result == nil && rpcErr == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if rpcErr != nil {
		resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
		json.NewEncoder(w).Encode(resp)
		return
	}

	resultJSON, err := json.Marshal(result)
	if err != nil {
		t.logger.Error("failed to marshal result", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: resultJSON}
	json.NewEncoder(w).Encode(resp)
}

func (t *Transport) handleInitialize() *initializeResult {
	return &initializeResult{
		ProtocolVersion: "2024-11-05",
		Capabilities: capabilities{
			Tools: &toolsCapability{ListChanged: false},
		},
		ServerInfo: serverInfo{
			Name:    "shared-context-mcp",
			Version: "1.0.0",
		},
	}
}

func (t *Transport) handleToolsList() *toolsListResult {
	return &toolsListResult{
		Tools: []toolDefinition{
			{
				Name:        "store_work_context",
				Description: "Store structured engineering knowledge for team-wide retrieval. Use this to save debugging insights, architectural decisions, implementation patterns, and other institutional knowledge.",
				InputSchema: json.RawMessage(`{
					"type": "object",
					"properties": {
						"author": {
							"type": "string",
							"description": "Name or identifier of the author"
						},
						"summary": {
							"type": "string",
							"description": "Brief summary of the knowledge being stored"
						},
						"details": {
							"type": "string",
							"description": "Detailed description, including code snippets, steps, or explanations"
						},
						"tags": {
							"type": "array",
							"items": {"type": "string"},
							"description": "Categorization tags (e.g., 'debugging', 'postgres', 'auth')"
						},
						"files": {
							"type": "array",
							"items": {"type": "string"},
							"description": "Related file paths"
						},
						"timestamp": {
							"type": "string",
							"description": "Optional RFC3339 timestamp; defaults to now"
						}
					},
					"required": ["author", "summary", "details", "tags"]
				}`),
			},
			{
				Name:        "retrieve_work_context",
				Description: "Search for relevant past engineering context using semantic similarity. Returns results ranked by relevance and recency.",
				InputSchema: json.RawMessage(`{
					"type": "object",
					"properties": {
						"query": {
							"type": "string",
							"description": "Natural language search query describing what you're looking for"
						},
						"tags": {
							"type": "array",
							"items": {"type": "string"},
							"description": "Optional tag filters to narrow results"
						},
						"limit": {
							"type": "number",
							"description": "Maximum number of results (default 10, max 50)"
						}
					},
					"required": ["query"]
				}`),
			},
			{
				Name:        "recent_changes",
				Description: "Fetch recently stored engineering contexts within a time range.",
				InputSchema: json.RawMessage(`{
					"type": "object",
					"properties": {
						"time_range": {
							"type": "string",
							"enum": ["last_hour", "last_24_hours", "last_7_days", "last_30_days"],
							"description": "Time range for recent changes"
						}
					},
					"required": ["time_range"]
				}`),
			},
		},
	}
}

func (t *Transport) handleToolCall(ctx context.Context, params json.RawMessage) (interface{}, error) {
	var call toolCallParams
	if err := json.Unmarshal(params, &call); err != nil {
		return nil, fmt.Errorf("invalid tool call params: %w", err)
	}

	var result interface{}
	var err error

	switch call.Name {
	case "store_work_context":
		result, err = t.server.HandleStoreWorkContext(ctx, call.Arguments)
	case "retrieve_work_context":
		result, err = t.server.HandleRetrieveWorkContext(ctx, call.Arguments)
	case "recent_changes":
		result, err = t.server.HandleRecentChanges(ctx, call.Arguments)
	default:
		return nil, fmt.Errorf("unknown tool: %s", call.Name)
	}

	if err != nil {
		return &toolCallResult{
			Content: []contentBlock{{Type: "text", Text: fmt.Sprintf("Error: %s", err.Error())}},
			IsError: true,
		}, nil
	}

	resultJSON, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("marshaling result: %w", err)
	}

	return &toolCallResult{
		Content: []contentBlock{{Type: "text", Text: string(resultJSON)}},
	}, nil
}

func (t *Transport) sendResult(session *sseSession, id interface{}, result interface{}) {
	resultJSON, err := json.Marshal(result)
	if err != nil {
		t.logger.Error("failed to marshal result", "error", err)
		return
	}

	resp := jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  resultJSON,
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.logger.Error("failed to marshal response", "error", err)
		return
	}

	select {
	case session.events <- data:
	default:
		t.logger.Warn("session event buffer full, dropping message", "session_id", session.id)
	}
}

func (t *Transport) sendError(session *sseSession, id interface{}, code int, message, data string) {
	resp := jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &jsonRPCError{
			Code:    code,
			Message: message,
			Data:    data,
		},
	}

	respData, err := json.Marshal(resp)
	if err != nil {
		t.logger.Error("failed to marshal error response", "error", err)
		return
	}

	select {
	case session.events <- respData:
	default:
		t.logger.Warn("session event buffer full, dropping error", "session_id", session.id)
	}
}

func generateSessionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return "sess_" + hex.EncodeToString(b)
}

package admin

// RpcStatus is the live RPC session state exposed by the admin API.
type RpcStatus string

const (
	RpcStatusConnected    RpcStatus = "connected"
	RpcStatusConnecting   RpcStatus = "connecting"
	RpcStatusDisconnected RpcStatus = "disconnected"
	RpcStatusReconnecting RpcStatus = "reconnecting"
	RpcStatusAuthFailed   RpcStatus = "auth_failed"
	RpcStatusShutdown     RpcStatus = "shutdown"
)

// RuntimeStatus is the full daemon runtime snapshot served at GET /status.
type RuntimeStatus struct {
	RpcStatus        RpcStatus `json:"rpcStatus"`
	NodeID           string    `json:"nodeId,omitempty"`
	NodeName         string    `json:"nodeName,omitempty"`
	PanelURL         string    `json:"panelUrl,omitempty"`
	RpcURL           string    `json:"rpcUrl,omitempty"`
	ConnectedAt      string    `json:"connectedAt,omitempty"`
	LastDisconnectAt string    `json:"lastDisconnectAt,omitempty"`
	LastError        string    `json:"lastError,omitempty"`
	UptimeSec        int64     `json:"uptimeSec"`
	Version          string    `json:"version"`
	PID              int       `json:"pid"`
	StartedAt        string    `json:"startedAt"`
}

// HealthResponse is returned by GET /health.
type HealthResponse struct {
	OK  bool      `json:"ok"`
	RPC RpcStatus `json:"rpc"`
}

// ShutdownResponse is returned by POST /shutdown.
type ShutdownResponse struct {
	OK     bool   `json:"ok"`
	Status string `json:"status"`
}
